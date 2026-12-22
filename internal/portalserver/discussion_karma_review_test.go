package portalserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type discussionKarmaStudentResponse struct {
	Leaderboard []DiscussionKarmaLeaderboardEntry `json:"leaderboard"`
	Self        *DiscussionKarmaStudent           `json:"self"`
	PublicSelf  *DiscussionKarmaLeaderboardEntry  `json:"publicSelf"`
}

func decodeKarmaStudentResponse(t *testing.T, raw []byte) discussionKarmaStudentResponse {
	t.Helper()
	var response discussionKarmaStudentResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	return response
}

func publicKarmaStudent(t *testing.T, students []DiscussionKarmaLeaderboardEntry, studentID int) DiscussionKarmaLeaderboardEntry {
	t.Helper()
	for _, student := range students {
		if student.StudentID == studentID {
			return student
		}
	}
	t.Fatalf("student %d missing from public leaderboard: %+v", studentID, students)
	return DiscussionKarmaLeaderboardEntry{}
}

func TestDiscussionKarmaLeaderboardUsesFullTotalsWithoutPrivateDetails(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	store := server.store
	karmaRosterStudent(t, store, 1, 1, 3, "Observer", "Student")
	observer := studentCookies(t, server, 3, "observer")

	firstPublicQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	secondPublicQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	karmaReaction(t, store, firstPublicQuestion, 0, "upvote", 2)
	anonymousAnswer := karmaEntry(t, store, secondPublicQuestion, 2, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_entries SET anonymous = 1 WHERE id = ?`, anonymousAnswer); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, anonymousAnswer, secondPublicQuestion); err != nil {
		t.Fatal(err)
	}
	karmaReaction(t, store, secondPublicQuestion, anonymousAnswer, "helpful", 1)
	privateQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET private = 1, anonymous = 1, title = 'Never expose this title', body = 'Never expose this body' WHERE id = ?`, privateQuestion); err != nil {
		t.Fatal(err)
	}
	privateAnswer := karmaEntry(t, store, privateQuestion, 2, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, privateAnswer, privateQuestion); err != nil {
		t.Fatal(err)
	}
	karmaReaction(t, store, privateQuestion, 0, "upvote", 2)

	path := "/api/discussion-karma?courseYearId=1&termId=1"
	observerRec := discussionStudentRequest(t, handler, observer, http.MethodGet, path, nil)
	if observerRec.Code != http.StatusOK {
		t.Fatalf("observer karma: %d %s", observerRec.Code, observerRec.Body.String())
	}
	observerResponse := decodeKarmaStudentResponse(t, observerRec.Body.Bytes())
	johnPublic := publicKarmaStudent(t, observerResponse.Leaderboard, 1)
	janePublic := publicKarmaStudent(t, observerResponse.Leaderboard, 2)
	if johnPublic.Karma != 36 || johnPublic.Rank != 2 || johnPublic.Questions != 3 ||
		janePublic.Karma != 47 || janePublic.Rank != 1 || janePublic.Answers != 2 || janePublic.AcceptedAnswers != 2 || janePublic.HelpfulReceived != 1 {
		t.Fatalf("leaderboard does not use full totals: John %+v Jane %+v", johnPublic, janePublic)
	}
	for _, forbidden := range []string{"Never expose", "anonymous", "threadId", "entryId"} {
		if strings.Contains(observerRec.Body.String(), forbidden) {
			t.Fatalf("student leaderboard exposed %q: %s", forbidden, observerRec.Body.String())
		}
	}
	var classmateRows struct {
		Leaderboard []map[string]json.RawMessage `json:"leaderboard"`
	}
	if err := json.Unmarshal(observerRec.Body.Bytes(), &classmateRows); err != nil {
		t.Fatal(err)
	}
	for _, row := range classmateRows.Leaderboard {
		for _, field := range []string{"earned", "lost", "net", "counts", "earnedByRule", "lostByRule", "restrictionPenalties"} {
			if _, ok := row[field]; ok {
				t.Fatalf("classmate detail %q exposed in leaderboard: %s", field, observerRec.Body.String())
			}
		}
	}

	johnResponse := discussionStudentRequest(t, handler, john, http.MethodGet, path, nil)
	if johnResponse.Code != http.StatusOK {
		t.Fatalf("John karma: %d %s", johnResponse.Code, johnResponse.Body.String())
	}
	student := decodeKarmaStudentResponse(t, johnResponse.Body.Bytes())
	if student.Self == nil || student.PublicSelf == nil {
		t.Fatalf("student response lacks full or summary self: %s", johnResponse.Body.String())
	}
	if student.Self.Karma != 36 || student.Self.Rank != 2 || student.Self.Counts.Questions != 3 ||
		student.Self.Counts.AcceptedOnQuestions != 2 || student.Self.Counts.HelpfulVotesCast != 1 {
		t.Fatalf("full self totals are wrong: %+v", student.Self)
	}
	if student.PublicSelf.Karma != student.Self.Karma || student.PublicSelf.Rank != student.Self.Rank || student.PublicSelf.Level != student.Self.Level {
		t.Fatalf("self and leaderboard summary differ: self %+v summary %+v", student.Self, student.PublicSelf)
	}
	janeForJohn := publicKarmaStudent(t, student.Leaderboard, 2)
	if janeForJohn != janePublic {
		t.Fatalf("leaderboard totals depend on the viewer: observer %+v John %+v", janePublic, janeForJohn)
	}

	adminRec := adminRequest(t, handler, http.MethodGet, "/api/admin/discussion-karma?courseYearId=1&termId=1", nil)
	var adminResponse struct {
		Leaderboard []DiscussionKarmaStudent `json:"leaderboard"`
	}
	if err := json.Unmarshal(adminRec.Body.Bytes(), &adminResponse); err != nil {
		t.Fatal(err)
	}
	if adminRec.Code != http.StatusOK || len(adminResponse.Leaderboard) != 3 || adminResponse.Leaderboard[0].StudentID != 2 ||
		adminResponse.Leaderboard[0].Karma != janePublic.Karma || adminResponse.Leaderboard[0].Rank != janePublic.Rank {
		t.Fatalf("teacher and student totals differ: %d %s", adminRec.Code, adminRec.Body.String())
	}
}

func TestDiscussionKarmaContextCancellation(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := server.store.CalculateDiscussionKarmaContext(ctx, 1, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled calculation error = %v, want context.Canceled", err)
	}
}

func TestDiscussionKarmaUnicodeNameTieIsDeterministic(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	karmaRosterStudent(t, server.store, 1, 1, 1, "İpek", "Student")
	karmaRosterStudent(t, server.store, 1, 1, 2, "ipek", "Student")
	if strings.ToLower("İpek Student") != strings.ToLower("ipek Student") {
		t.Fatal("fixture does not exercise a normalized-name tie")
	}
	for attempt := 0; attempt < 20; attempt++ {
		result := karmaResult(t, server.store, 1, 1)
		if result.Students[0].StudentID != 2 || result.Students[1].StudentID != 1 ||
			result.PublicStudents[0].StudentID != 2 || result.PublicStudents[1].StudentID != 1 {
			t.Fatalf("Unicode tie was not resolved by original name and ID: full %+v public %+v", result.Students, result.PublicStudents)
		}
	}
}

func TestDiscussionStatsQuestionUpvoteOnlyStudentIsActive(t *testing.T) {
	server, handler, _, _ := newDiscussionTestServer(t)
	questionID := karmaThread(t, server.store, 1, 1, 1, discussionQuestion, false)
	karmaReaction(t, server.store, questionID, 0, "upvote", 2)
	rec := adminRequest(t, handler, http.MethodGet, "/api/admin/discussion-stats?courseYearId=1&termId=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats: %d %s", rec.Code, rec.Body.String())
	}
	var report discussionStatsReport
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Nonparticipants) != 0 || report.Summary["activeStudents"] != float64(2) {
		t.Fatalf("upvote-only student is a nonparticipant: %+v", report)
	}
	for _, student := range report.Students {
		if student.StudentID == 2 && student.QuestionUpvotesCast != 1 {
			t.Fatalf("questionUpvotesCast missing from stats: %+v", student)
		}
	}
}

func TestDiscussionLegacySelfHelpfulCleanupAndDelete(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	questionID := karmaThread(t, server.store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, server.store, questionID, 1, discussionAnswer, false)
	karmaReaction(t, server.store, questionID, answerID, "helpful", 1)
	_, raw := discussionDetail(t, handler, john, questionID)
	if !strings.Contains(raw, `"helpfulCount":1`) {
		t.Fatalf("legacy fixture did not affect helpfulCount: %s", raw)
	}
	if err := server.store.migrateDiscussions(); err != nil {
		t.Fatal(err)
	}
	_, raw = discussionDetail(t, handler, john, questionID)
	if strings.Contains(raw, `"helpfulCount":1`) {
		t.Fatalf("migration left self-helpful in public counts: %s", raw)
	}

	karmaReaction(t, server.store, questionID, answerID, "helpful", 1)
	path := fmt.Sprintf("/api/discussion-entries/%d/reactions", answerID)
	if rec := discussionStudentRequest(t, handler, john, http.MethodPost, path, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("self-helpful POST = %d, want 403", rec.Code)
	}
	if rec := discussionStudentRequest(t, handler, john, http.MethodDelete, path, nil); rec.Code != http.StatusOK {
		t.Fatalf("legacy self-helpful DELETE = %d %s", rec.Code, rec.Body.String())
	}
	_, raw = discussionDetail(t, handler, john, questionID)
	if strings.Contains(raw, `"helpfulCount":1`) {
		t.Fatalf("self-helpful DELETE did not remove public count: %s", raw)
	}
}

func TestDiscussionKarmaSettingsCannotRecreateDeletedCourse(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	if err := server.store.DeleteCourse(1, 1); err != nil {
		t.Fatal(err)
	}
	err := server.store.SaveDiscussionKarmaSettings(1, 1, defaultDiscussionKarmaSettings())
	if !errors.Is(err, errDiscussionKarmaCourseNotFound) {
		t.Fatalf("save after course deletion error = %v", err)
	}
	var count int
	if err := server.store.db.QueryRow(`SELECT COUNT(*) FROM discussion_karma_settings WHERE course_year_id = 1 AND term_id = 1`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("settings save resurrected a deleted course")
	}
}
