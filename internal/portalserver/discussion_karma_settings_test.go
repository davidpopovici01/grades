package portalserver

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const karmaSettingsPath = "/api/admin/discussion-karma/settings?courseYearId=1&termId=1"

func karmaSettingsObject(t *testing.T, settings DiscussionKarmaSettings) map[string]any {
	t.Helper()
	raw, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	return object
}

func decodeKarmaSettingsResponse(t *testing.T, body []byte) DiscussionKarmaSettings {
	t.Helper()
	var response struct {
		Settings DiscussionKarmaSettings `json:"settings"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	return response.Settings
}

func TestDiscussionKarmaSettingsAuthorizationDefaultsAndValidation(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	defaults := defaultDiscussionKarmaSettings()
	if rec := discussionStudentRequest(t, handler, john, http.MethodGet, karmaSettingsPath, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("student settings GET = %d, want 401", rec.Code)
	}
	if rec := discussionStudentRequest(t, handler, nil, http.MethodGet, karmaSettingsPath, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous settings GET = %d, want 401", rec.Code)
	}
	rec := adminRequest(t, handler, http.MethodGet, karmaSettingsPath, nil)
	if rec.Code != http.StatusOK || !reflect.DeepEqual(decodeKarmaSettingsResponse(t, rec.Body.Bytes()), defaults) {
		t.Fatalf("default settings = %d %s", rec.Code, rec.Body.String())
	}
	if rec := adminRequest(t, handler, http.MethodPost, karmaSettingsPath, nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("settings POST = %d, want 405", rec.Code)
	}

	levels := func() []any {
		raw, _ := json.Marshal(defaults.Levels)
		var value []any
		_ = json.Unmarshal(raw, &value)
		return value
	}
	for _, test := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"unknown field", func(value map[string]any) { value["unknown"] = 1 }},
		{"missing point", func(value map[string]any) { delete(value, "questionPublished") }},
		{"null point", func(value map[string]any) { value["questionPublished"] = nil }},
		{"fractional point", func(value map[string]any) { value["questionPublished"] = 1.5 }},
		{"negative award", func(value map[string]any) { value["answerPublished"] = -1 }},
		{"unsafe large award", func(value map[string]any) { value["answerPublished"] = maxDiscussionKarmaPoints + 1 }},
		{"zero threshold", func(value map[string]any) { value["downvoteThreshold"] = 0 }},
		{"negative threshold penalty", func(value map[string]any) { value["downvoteThresholdPenalty"] = -1 }},
		{"negative floor", func(value map[string]any) { value["minimumDisplayedKarma"] = -1 }},
		{"zero interval", func(value map[string]any) { value["laterLevelInterval"] = 0 }},
		{"missing levels", func(value map[string]any) { delete(value, "levels") }},
		{"empty levels", func(value map[string]any) { value["levels"] = []any{} }},
		{"level one not zero", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[0].(map[string]any)["threshold"] = 1
		}},
		{"duplicate thresholds", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[1].(map[string]any)["threshold"] = 0
		}},
		{"decreasing thresholds", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[2].(map[string]any)["threshold"] = 20
		}},
		{"fractional threshold", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[1].(map[string]any)["threshold"] = 1.5
		}},
		{"nonconsecutive levels", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[1].(map[string]any)["level"] = 3
		}},
		{"unknown level field", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[0].(map[string]any)["extra"] = true
		}},
		{"empty title", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[0].(map[string]any)["title"] = " "
		}},
		{"control title", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[0].(map[string]any)["title"] = "Bad\nTitle"
		}},
		{"long title", func(value map[string]any) {
			value["levels"] = levels()
			value["levels"].([]any)[0].(map[string]any)["title"] = strings.Repeat("x", maxDiscussionKarmaTitleRunes+1)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			value := karmaSettingsObject(t, defaults)
			test.mutate(value)
			if rec := adminRequest(t, handler, http.MethodPut, karmaSettingsPath, value); rec.Code != http.StatusBadRequest {
				t.Fatalf("invalid settings status = %d body %s", rec.Code, rec.Body.String())
			}
			stored, err := server.store.DiscussionKarmaSettingsForCourse(1, 1)
			if err != nil || !reflect.DeepEqual(stored, defaults) {
				t.Fatalf("invalid PUT changed stored settings: %+v, %v", stored, err)
			}
		})
	}
	valid := karmaSettingsObject(t, defaults)
	raw, _ := json.Marshal(valid)
	for name, body := range map[string]string{
		"trailing JSON":        string(raw) + `{}`,
		"extra envelope field": `{"settings":` + string(raw) + `,"extra":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			if rec := adminRawRequest(t, handler, http.MethodPut, karmaSettingsPath, body); rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestDiscussionKarmaSettingsRecalculateHistoryCustomLevelsAndReset(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	store := server.store
	questionID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, store, questionID, 2, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, answerID, questionID); err != nil {
		t.Fatal(err)
	}
	karmaReaction(t, store, questionID, 0, "downvote", 2)
	karmaRosterStudent(t, store, 1, 1, 3, "Third", "Student")
	karmaReaction(t, store, questionID, 0, "downvote", 3)
	if err := upsertCourse(store.db, 2, 1, "Other", "Other", "Term", discussionNow()); err != nil {
		t.Fatal(err)
	}
	karmaRosterStudent(t, store, 2, 1, 1, "John", "Doe")
	otherQuestion := karmaThread(t, store, 2, 1, 1, discussionQuestion, false)
	_ = otherQuestion

	custom := defaultDiscussionKarmaSettings()
	custom.QuestionPublished = 12
	custom.AcceptedAnswerAuthor = 20
	custom.AcceptedAnswerAsker = 8
	custom.StudentDownvote = 3
	custom.DownvoteThreshold = 1
	custom.DownvoteThresholdPenalty = 9
	rec := adminRequest(t, handler, http.MethodPut, karmaSettingsPath, map[string]any{"settings": custom})
	if rec.Code != http.StatusOK {
		t.Fatalf("save custom settings: %d %s", rec.Code, rec.Body.String())
	}
	result := karmaResult(t, store, 1, 1)
	johnScore := karmaStudent(t, result, 1)
	janeScore := karmaStudent(t, result, 2)
	if johnScore.Earned != 20 || johnScore.Lost != 15 || johnScore.Net != 5 || johnScore.Karma != 5 ||
		johnScore.Counts.DownvoteThresholdPenalties != 1 || janeScore.Karma != 25 {
		t.Fatalf("rule changes did not recalculate history: John %+v Jane %+v", johnScore, janeScore)
	}
	other := karmaStudent(t, karmaResult(t, store, 2, 1), 1)
	if other.Karma != 5 {
		t.Fatalf("course-specific settings leaked: %+v", other)
	}

	custom.MinimumDisplayedKarma = 22
	custom.Levels = []DiscussionKarmaLevel{{Level: 1, Threshold: 0, Title: "Starter"}, {Level: 2, Threshold: 10, Title: "Achiever"}}
	custom.LaterLevelInterval = 6
	rec = adminRequest(t, handler, http.MethodPut, karmaSettingsPath, custom)
	if rec.Code != http.StatusOK {
		t.Fatalf("save floor and levels: %d %s", rec.Code, rec.Body.String())
	}
	result = karmaResult(t, store, 1, 1)
	for _, student := range result.Students {
		wantKarma, wantNeeded := 22, 6
		if student.StudentID == 2 {
			wantKarma, wantNeeded = 25, 3
		}
		if student.Karma != wantKarma || student.Level != 4 || student.Title != "Achiever III" ||
			student.LevelThreshold != 22 || student.NextLevelThreshold != 28 || student.PointsToNextLevel != wantNeeded {
			t.Fatalf("custom floor/ladder not applied immediately: %+v", student)
		}
	}

	rec = adminRequest(t, handler, http.MethodDelete, karmaSettingsPath, nil)
	if rec.Code != http.StatusOK || !reflect.DeepEqual(decodeKarmaSettingsResponse(t, rec.Body.Bytes()), defaultDiscussionKarmaSettings()) {
		t.Fatalf("reset settings: %d %s", rec.Code, rec.Body.String())
	}
	johnScore = karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	janeScore = karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if johnScore.Earned != 10 || johnScore.Lost != 4 || johnScore.Net != 6 || johnScore.Karma != 6 || janeScore.Karma != 20 {
		t.Fatalf("reset did not restore historical defaults: John %+v Jane %+v", johnScore, janeScore)
	}
	stored, err := store.DiscussionKarmaSettingsForCourse(1, 1)
	if err != nil || !reflect.DeepEqual(stored, defaultDiscussionKarmaSettings()) {
		t.Fatalf("stored reset settings = %+v, %v", stored, err)
	}

	rec = discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussion-karma?courseYearId=1&termId=1", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"questionPublished":5`) || !strings.Contains(rec.Body.String(), `"title":"Newcomer"`) {
		t.Fatalf("student did not receive reset rules: %d %s", rec.Code, rec.Body.String())
	}
}
