package portalserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func karmaThread(t *testing.T, store *Store, courseYearID, termID, studentPK int, kind string, teacher bool) int64 {
	t.Helper()
	result, err := store.db.Exec(`INSERT INTO discussion_threads
		(course_year_id, term_id, kind, title, body, student_pk, teacher, created_at, last_activity_at)
		VALUES (?, ?, ?, 'Private historical title', 'Private historical body', ?, ?, '2001-01-01T00:00:00Z', '2001-01-01T00:00:00Z')`,
		courseYearID, termID, kind, studentPK, discussionBoolInt(teacher))
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func karmaEntry(t *testing.T, store *Store, threadID int64, studentPK int, kind string, teacher bool) int64 {
	t.Helper()
	result, err := store.db.Exec(`INSERT INTO discussion_entries
		(thread_id, kind, student_pk, body, teacher, created_at)
		VALUES (?, ?, ?, 'Private answer body', ?, '2001-01-02T00:00:00Z')`,
		threadID, kind, studentPK, discussionBoolInt(teacher))
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func karmaReaction(t *testing.T, store *Store, threadID, entryID int64, kind string, studentPK int) {
	t.Helper()
	if _, err := store.db.Exec(`INSERT INTO discussion_reactions(thread_id, entry_id, kind, student_pk, created_at)
		VALUES (?, ?, ?, ?, '2001-01-03T00:00:00Z')`, threadID, entryID, kind, studentPK); err != nil {
		t.Fatal(err)
	}
}

func karmaThreadStudent(t *testing.T, store *Store, table string, threadID int64, studentPK int) {
	t.Helper()
	if table != "discussion_follows" && table != "discussion_bookmarks" {
		t.Fatalf("invalid karma fixture table %q", table)
	}
	if _, err := store.db.Exec(`INSERT INTO `+table+`(thread_id, student_pk, created_at)
		VALUES (?, ?, '2001-01-03T00:00:00Z')`, threadID, studentPK); err != nil {
		t.Fatal(err)
	}
}

func karmaPollVote(t *testing.T, store *Store, threadID int64, studentPK int, label string) {
	t.Helper()
	result, err := store.db.Exec(`INSERT INTO discussion_poll_options(thread_id, label, sort_order) VALUES (?, ?, 0)`, threadID, label)
	if err != nil {
		t.Fatal(err)
	}
	optionID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO discussion_poll_votes(thread_id, option_id, student_pk, created_at)
		VALUES (?, ?, ?, '2001-01-03T00:00:00Z')`, threadID, optionID, studentPK); err != nil {
		t.Fatal(err)
	}
}

func karmaRosterStudent(t *testing.T, store *Store, courseYearID, termID, studentPK int, firstName, lastName string) {
	t.Helper()
	snapshot := json.RawMessage(fmt.Sprintf(`{"firstName":%q,"lastName":%q}`, firstName, lastName))
	if err := upsertStudentSnapshot(store.db, studentPK, courseYearID, termID, snapshot, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
}

func karmaResult(t *testing.T, store *Store, courseYearID, termID int) *DiscussionKarmaResult {
	t.Helper()
	result, err := store.CalculateDiscussionKarma(courseYearID, termID)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func karmaStudent(t *testing.T, result *DiscussionKarmaResult, studentPK int) DiscussionKarmaStudent {
	t.Helper()
	for _, student := range result.Students {
		if student.StudentID == studentPK {
			return student
		}
	}
	t.Fatalf("student %d missing from karma result: %+v", studentPK, result.Students)
	return DiscussionKarmaStudent{}
}

func TestDiscussionKarmaHistoricalParticipationDefaults(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	questionID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, store, questionID, 2, discussionAnswer, false)
	karmaEntry(t, store, questionID, 1, discussionComment, false)
	karmaEntry(t, store, questionID, 0, discussionStaffNote, true)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, answerID, questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE discussion_entries SET endorsed = 1 WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	karmaReaction(t, store, questionID, answerID, "helpful", 1)
	karmaReaction(t, store, questionID, 0, "upvote", 2)
	karmaReaction(t, store, questionID, 0, "upvote", 0)
	karmaReaction(t, store, questionID, 0, "me_too", 2)
	karmaReaction(t, store, questionID, 0, "emoji:👍", 2)
	karmaReaction(t, store, questionID, 0, "emoji:🎉", 2)
	karmaThreadStudent(t, store, "discussion_follows", questionID, 1)
	karmaThreadStudent(t, store, "discussion_follows", questionID, 2)
	karmaThreadStudent(t, store, "discussion_bookmarks", questionID, 1)
	karmaThreadStudent(t, store, "discussion_bookmarks", questionID, 2)
	karmaThread(t, store, 1, 1, 2, discussionStatement, false)
	karmaThread(t, store, 1, 1, 0, discussionStatement, true)
	pollID := karmaThread(t, store, 1, 1, 0, discussionPoll, true)
	karmaPollVote(t, store, pollID, 2, "A")
	karmaPollVote(t, store, pollID, 2, "B")

	result := karmaResult(t, store, 1, 1)
	john := karmaStudent(t, result, 1)
	jane := karmaStudent(t, result, 2)
	if john.Earned != 27 || john.Lost != 0 || john.Net != 27 || john.Karma != 27 {
		t.Fatalf("John score = earned %d lost %d net %d karma %d, want 27/0/27/27; breakdown %+v", john.Earned, john.Lost, john.Net, john.Karma, john.EarnedByRule)
	}
	if jane.Earned != 37 || jane.Karma != 37 {
		t.Fatalf("Jane score = earned %d karma %d, want 37; breakdown %+v", jane.Earned, jane.Karma, jane.EarnedByRule)
	}
	for rule, want := range map[string]int{
		"questionPublished": 5, "commentPublished": 1, "acceptedAnswerAsker": 5,
		"helpfulVoter": 1, "questionUpvoteAuthor": 10, "meTooAuthor": 2,
		"emojiAuthor": 1, "followAuthor": 1, "bookmarkAuthor": 1,
	} {
		if got := john.EarnedByRule[rule]; got != want {
			t.Errorf("John %s = %d, want %d", rule, got, want)
		}
	}
	for rule, want := range map[string]int{
		"statementPublished": 3, "answerPublished": 5, "acceptedAnswerAuthor": 15,
		"endorsement": 5, "helpfulAuthor": 5, "questionUpvoteVoter": 1,
		"meTooVoter": 1, "emojiReactor": 1, "pollParticipation": 1,
	} {
		if got := jane.EarnedByRule[rule]; got != want {
			t.Errorf("Jane %s = %d, want %d", rule, got, want)
		}
	}
	if john.Counts.Questions != 1 || john.Counts.Comments != 1 || john.Counts.AcceptedOnQuestions != 1 ||
		john.Counts.QuestionUpvotesReceived != 2 || john.Counts.EmojiReactorsReceived != 1 ||
		john.Counts.FollowsReceived != 1 || john.Counts.BookmarksReceived != 1 {
		t.Fatalf("John counts are wrong: %+v", john.Counts)
	}
	if jane.Counts.Answers != 1 || jane.Counts.AcceptedAnswers != 1 || jane.Counts.Endorsements != 1 ||
		jane.Counts.HelpfulReceived != 1 || jane.Counts.PollParticipation != 1 || jane.Counts.EmojiThreadsReacted != 1 {
		t.Fatalf("Jane counts are wrong: %+v", jane.Counts)
	}
	if result.Students[0].StudentID != 2 || result.Students[0].Rank != 1 || result.Students[1].Rank != 2 {
		t.Fatalf("leaderboard is not score ordered with positions: %+v", result.Students)
	}
	if john.Level != 2 || john.Title != "Participant" || john.NextLevelThreshold != 75 || john.PointsToNextLevel != 48 {
		t.Fatalf("John level progress is wrong: %+v", john.DiscussionKarmaLeaderboardEntry)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND kind = 'emoji:👍'`, questionID); err != nil {
		t.Fatal(err)
	}
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 1).Karma; got != 27 {
		t.Fatalf("removing only one of two emojis changed karma: %d", got)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND kind LIKE 'emoji:%'`, questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_follows WHERE thread_id = ? AND student_pk = 2`, questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_bookmarks WHERE thread_id = ? AND student_pk = 2`, questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND kind = 'me_too'`, questionID); err != nil {
		t.Fatal(err)
	}
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 1).Karma; got != 22 {
		t.Fatalf("last emoji/follow/bookmark/Me too removals were not reversed: %d", got)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_poll_votes WHERE thread_id = ? AND rowid IN (SELECT rowid FROM discussion_poll_votes WHERE thread_id = ? LIMIT 1)`, pollID, pollID); err != nil {
		t.Fatal(err)
	}
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 2).Karma; got != 35 {
		t.Fatalf("changing a poll vote duplicated or removed participation: %d", got)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_poll_votes WHERE thread_id = ?`, pollID); err != nil {
		t.Fatal(err)
	}
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 2).Karma; got != 34 {
		t.Fatalf("removing the last poll vote did not reverse participation: %d", got)
	}
}

func TestDiscussionKarmaThreadPublicationKinds(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	for _, kind := range []string{discussionQuestion, discussionStatement, "discussion", discussionPoll, discussionAnnouncement} {
		karmaThread(t, server.store, 1, 1, 1, kind, false)
	}
	john := karmaStudent(t, karmaResult(t, server.store, 1, 1), 1)
	if john.Karma != 14 || john.Counts.Questions != 1 || john.Counts.Statements != 1 || john.Counts.Discussions != 1 || john.Counts.Polls != 1 {
		t.Fatalf("thread publication rules are wrong: %+v", john)
	}
}

func TestDiscussionKarmaSelfAcceptanceAndCurrentRecordReversals(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	selfQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	selfAnswer := karmaEntry(t, store, selfQuestion, 1, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, selfAnswer, selfQuestion); err != nil {
		t.Fatal(err)
	}
	result := karmaResult(t, store, 1, 1)
	john := karmaStudent(t, result, 1)
	if john.Karma != 10 || john.Counts.AcceptedAnswers != 1 || john.Counts.AcceptedOnQuestions != 1 {
		t.Fatalf("self-acceptance must retain counts without bonuses: %+v", john)
	}

	questionID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, store, questionID, 2, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, answerID, questionID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE discussion_entries SET endorsed = 1 WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	karmaReaction(t, store, questionID, 0, "upvote", 2)
	karmaReaction(t, store, questionID, answerID, "helpful", 1)
	assertScore := func(studentPK, want int) DiscussionKarmaStudent {
		t.Helper()
		student := karmaStudent(t, karmaResult(t, store, 1, 1), studentPK)
		if student.Karma != want {
			t.Fatalf("student %d karma = %d, want %d (earned %d lost %d)", studentPK, student.Karma, want, student.Earned, student.Lost)
		}
		return student
	}
	assertScore(1, 26)
	assertScore(2, 31)
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND kind = 'upvote'`, questionID); err != nil {
		t.Fatal(err)
	}
	assertScore(1, 21)
	assertScore(2, 30)
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND kind = 'helpful'`, questionID); err != nil {
		t.Fatal(err)
	}
	assertScore(1, 20)
	assertScore(2, 25)
	if _, err := store.db.Exec(`UPDATE discussion_entries SET endorsed = 0 WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	assertScore(2, 20)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = NULL WHERE id = ?`, questionID); err != nil {
		t.Fatal(err)
	}
	assertScore(1, 15)
	assertScore(2, 5)
	if _, err := store.db.Exec(`UPDATE discussion_entries SET deleted_at = '2026-01-01T00:00:00Z' WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	assertScore(2, 0)
	if _, err := store.db.Exec(`UPDATE discussion_entries SET deleted_at = NULL, endorsed = 1 WHERE id = ?`, answerID); err != nil {
		t.Fatal(err)
	}
	assertScore(2, 10)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET hidden = 1 WHERE id = ?`, questionID); err != nil {
		t.Fatal(err)
	}
	assertScore(1, 10)
	assertScore(2, 0)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET hidden = 0, accepted_entry_id = ? WHERE id = ?`, answerID, questionID); err != nil {
		t.Fatal(err)
	}
	assertScore(1, 20)
	assertScore(2, 25)
}

func TestDiscussionKarmaDownvoteThresholdFloorAndReversal(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	questionID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	for id := 3; id <= 7; id++ {
		karmaRosterStudent(t, store, 1, 1, id, "Student", fmt.Sprintf("%d", id))
	}
	karmaReaction(t, store, questionID, 0, "downvote", 1)
	for id := 2; id <= 5; id++ {
		karmaReaction(t, store, questionID, 0, "downvote", id)
	}
	assertLoss := func(wantLost, wantNet, wantStudents, wantTeachers, wantPenalties int) DiscussionKarmaStudent {
		t.Helper()
		john := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
		if john.Earned != 5 || john.Lost != wantLost || john.Net != wantNet || john.Karma != 0 ||
			john.Counts.StudentDownvotesReceived != wantStudents || john.Counts.TeacherDownvotesReceived != wantTeachers ||
			john.Counts.DownvoteThresholdPenalties != wantPenalties {
			t.Fatalf("loss = %+v, want lost/net/students/teachers/penalties %d/%d/%d/%d/%d", john, wantLost, wantNet, wantStudents, wantTeachers, wantPenalties)
		}
		return john
	}
	assertLoss(8, -3, 4, 0, 0)
	karmaReaction(t, store, questionID, 0, "downvote", 6)
	assertLoss(20, -15, 5, 0, 1)
	karmaReaction(t, store, questionID, 0, "downvote", 7)
	assertLoss(22, -17, 6, 0, 1)
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND kind = 'downvote' AND student_pk IN (6, 7)`, questionID); err != nil {
		t.Fatal(err)
	}
	assertLoss(8, -3, 4, 0, 0)
	karmaReaction(t, store, questionID, 0, "downvote", 0)
	assertLoss(18, -13, 4, 1, 0)
	karmaReaction(t, store, questionID, 0, "downvote", 6)
	assertLoss(30, -25, 5, 1, 1)
	for id := 2; id <= 6; id++ {
		if got := karmaStudent(t, karmaResult(t, store, 1, 1), id).Karma; got != 0 {
			t.Fatalf("downvoter %d was charged or awarded karma: %d", id, got)
		}
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND kind = 'downvote'`, questionID); err != nil {
		t.Fatal(err)
	}
	john := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.Karma != 5 || john.Lost != 0 || john.DownvotesReceived != 0 {
		t.Fatalf("removing votes did not reverse all losses: %+v", john)
	}
}

func TestDiscussionKarmaAnswerDownvotesAndReversal(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	questionID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, store, questionID, 2, discussionAnswer, false)
	karmaReaction(t, store, questionID, answerID, "downvote", 1)
	karmaReaction(t, store, questionID, answerID, "downvote", 2)
	jane := karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if jane.Earned != 5 || jane.Lost != 2 || jane.Net != 3 || jane.Karma != 3 || jane.DownvotesReceived != 1 {
		t.Fatalf("student answer downvote or self exclusion is wrong: %+v", jane)
	}
	karmaReaction(t, store, questionID, answerID, "downvote", 0)
	jane = karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if jane.Lost != 12 || jane.Net != -7 || jane.Karma != 0 || jane.Counts.TeacherDownvotesReceived != 1 || jane.Counts.DownvoteThresholdPenalties != 0 {
		t.Fatalf("teacher answer downvote is wrong: %+v", jane)
	}
	if _, err := store.db.Exec(`DELETE FROM discussion_reactions WHERE thread_id = ? AND entry_id = ? AND kind = 'downvote'`, questionID, answerID); err != nil {
		t.Fatal(err)
	}
	jane = karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if jane.Karma != 5 || jane.Lost != 0 || jane.DownvotesReceived != 0 {
		t.Fatalf("answer downvote removal did not restore karma: %+v", jane)
	}
}

func TestDiscussionKarmaVisibilitySelfExclusionAndRosterIsolation(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	questionID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	answerID := karmaEntry(t, store, questionID, 1, discussionAnswer, false)
	karmaReaction(t, store, questionID, 0, "upvote", 1)
	karmaReaction(t, store, questionID, 0, "me_too", 1)
	karmaReaction(t, store, questionID, 0, "emoji:👍", 1)
	karmaReaction(t, store, questionID, answerID, "helpful", 1)
	karmaReaction(t, store, questionID, 0, "downvote", 1)
	karmaThreadStudent(t, store, "discussion_follows", questionID, 1)
	karmaThreadStudent(t, store, "discussion_bookmarks", questionID, 1)
	pollID := karmaThread(t, store, 1, 1, 1, discussionPoll, false)
	karmaPollVote(t, store, pollID, 1, "self")
	result := karmaResult(t, store, 1, 1)
	john := karmaStudent(t, result, 1)
	if john.Karma != 13 || john.Lost != 0 || john.Counts.QuestionUpvotesReceived != 0 || john.Counts.HelpfulReceived != 0 || john.Counts.PollParticipation != 0 {
		t.Fatalf("self interactions affected karma: %+v", john)
	}

	withdrawn := []int64{}
	for _, kind := range []string{discussionQuestion, discussionStatement, discussionPoll} {
		withdrawn = append(withdrawn, karmaThread(t, store, 1, 1, 1, kind, false))
	}
	for i, id := range withdrawn {
		karmaReaction(t, store, id, 0, "upvote", 2)
		karmaThreadStudent(t, store, "discussion_follows", id, 2)
		switch i {
		case 0:
			_, _ = store.db.Exec(`UPDATE discussion_threads SET pending = 1 WHERE id = ?`, id)
		case 1:
			_, _ = store.db.Exec(`UPDATE discussion_threads SET scheduled_at = '2999-01-01T00:00:00Z' WHERE id = ?`, id)
		case 2:
			_, _ = store.db.Exec(`UPDATE discussion_threads SET deleted_at = '2026-01-01T00:00:00Z' WHERE id = ?`, id)
		}
	}
	before := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	janeBefore := karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if before.Karma != 13 || janeBefore.Karma != 0 {
		t.Fatalf("withdrawn content counted: John %+v Jane %+v", before, janeBefore)
	}
	if _, err := store.db.Exec(`UPDATE discussion_threads SET pending = 0, scheduled_at = NULL, deleted_at = NULL WHERE id IN (?, ?, ?)`, withdrawn[0], withdrawn[1], withdrawn[2]); err != nil {
		t.Fatal(err)
	}
	after := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	janeAfter := karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if after.Karma != 32 || janeAfter.Karma != 1 {
		t.Fatalf("restoration did not recalculate current awards: John %d Jane %d", after.Karma, janeAfter.Karma)
	}

	karmaReaction(t, store, questionID, 0, "upvote", 99)
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 1).Karma; got != 32 {
		t.Fatalf("off-roster voter affected author: %d", got)
	}
	karmaRosterStudent(t, store, 1, 1, 99, "New", "Student")
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 1).Karma; got != 37 {
		t.Fatalf("current roster voter was excluded: %d", got)
	}
	if _, err := store.db.Exec(`DELETE FROM published_students WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 99`); err != nil {
		t.Fatal(err)
	}
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 1).Karma; got != 32 {
		t.Fatalf("removed roster voter still counts: %d", got)
	}

	if err := upsertCourse(store.db, 2, 1, "Other", "Other", "Term", discussionNow()); err != nil {
		t.Fatal(err)
	}
	karmaRosterStudent(t, store, 2, 1, 1, "John", "Doe")
	karmaRosterStudent(t, store, 2, 1, 2, "Jane", "Doe")
	otherQuestion := karmaThread(t, store, 2, 1, 2, discussionQuestion, false)
	karmaReaction(t, store, otherQuestion, 0, "upvote", 1)
	other := karmaResult(t, store, 2, 1)
	if got := karmaStudent(t, other, 2).Karma; got != 10 {
		t.Fatalf("other course question score = %d, want 10", got)
	}
	if got := karmaStudent(t, other, 1).Karma; got != 1 {
		t.Fatalf("other course voter score = %d, want 1", got)
	}
	if got := karmaStudent(t, karmaResult(t, store, 1, 1), 1).Karma; got != 32 {
		t.Fatalf("course 2 leaked into course 1: %d", got)
	}
	if _, err := store.db.Exec(`DELETE FROM published_students WHERE course_year_id = 1 AND term_id = 1 AND student_pk = 1`); err != nil {
		t.Fatal(err)
	}
	remaining := karmaResult(t, store, 1, 1)
	for _, student := range remaining.Students {
		if student.StudentID == 1 || student.Karma != 0 {
			t.Fatalf("removed author or interactions on their content remain: %+v", remaining.Students)
		}
	}
	if got := karmaStudent(t, karmaResult(t, store, 2, 1), 2).Karma; got != 10 {
		t.Fatalf("course 1 roster removal affected course 2: %d", got)
	}
}

func TestDiscussionKarmaAcceptedTeacherOrRemovedAnswerStillAwardsAsker(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	teacherQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	teacherAnswer := karmaEntry(t, store, teacherQuestion, 0, discussionAnswer, true)
	removedQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	removedAnswer := karmaEntry(t, store, removedQuestion, 99, discussionAnswer, false)
	teacherOwnedQuestion := karmaThread(t, store, 1, 1, 0, discussionQuestion, true)
	studentAnswer := karmaEntry(t, store, teacherOwnedQuestion, 2, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = CASE id WHEN ? THEN ? WHEN ? THEN ? END WHERE id IN (?, ?)`,
		teacherQuestion, teacherAnswer, removedQuestion, removedAnswer, teacherQuestion, removedQuestion); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, studentAnswer, teacherOwnedQuestion); err != nil {
		t.Fatal(err)
	}
	john := karmaStudent(t, karmaResult(t, store, 1, 1), 1)
	if john.Karma != 20 || john.Counts.AcceptedOnQuestions != 2 || john.Counts.AcceptedAnswers != 0 {
		t.Fatalf("accepted teacher/off-roster answers did not award only the asker: %+v", john)
	}
	jane := karmaStudent(t, karmaResult(t, store, 1, 1), 2)
	if jane.Karma != 20 || jane.Counts.AcceptedAnswers != 1 {
		t.Fatalf("student answer to teacher question did not earn answer and acceptance points: %+v", jane)
	}
}

func TestDiscussionKarmaTieBreakersAndZeroPointRoster(t *testing.T) {
	server, _, _, _ := newDiscussionTestServer(t)
	store := server.store
	karmaRosterStudent(t, store, 1, 1, 1, "Zulu", "Author")
	karmaRosterStudent(t, store, 1, 1, 2, "Accepted", "Student")
	karmaRosterStudent(t, store, 1, 1, 3, "Helpful", "Student")
	karmaRosterStudent(t, store, 1, 1, 4, "Aaron", "Zero")
	karmaRosterStudent(t, store, 1, 1, 5, "Adam", "Zero")
	settings := defaultDiscussionKarmaSettings()
	settings.QuestionPublished = 0
	settings.AnswerPublished = 0
	settings.AcceptedAnswerAuthor = 0
	settings.AcceptedAnswerAsker = 0
	settings.HelpfulAuthor = 0
	settings.HelpfulVoter = 0
	if err := store.SaveDiscussionKarmaSettings(1, 1, settings); err != nil {
		t.Fatal(err)
	}
	firstQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	firstAnswer := karmaEntry(t, store, firstQuestion, 2, discussionAnswer, false)
	secondQuestion := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	secondAnswer := karmaEntry(t, store, secondQuestion, 3, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, firstAnswer, firstQuestion); err != nil {
		t.Fatal(err)
	}
	karmaReaction(t, store, firstQuestion, firstAnswer, "helpful", 1)
	karmaReaction(t, store, secondQuestion, secondAnswer, "helpful", 1)
	result := karmaResult(t, store, 1, 1)
	wantOrder := []int{2, 3, 4, 5, 1}
	if len(result.Students) != len(wantOrder) {
		t.Fatalf("full roster missing: %+v", result.Students)
	}
	for i, student := range result.Students {
		if student.StudentID != wantOrder[i] || student.Rank != i+1 || student.Karma != 0 {
			t.Fatalf("tie order at %d = %+v, want student %d", i, student, wantOrder[i])
		}
	}
}

func TestDiscussionKarmaOpenEndedLevels(t *testing.T) {
	settings := defaultDiscussionKarmaSettings()
	for _, test := range []struct {
		karma, level, threshold, next int
		title                         string
	}{
		{0, 1, 0, 25, "Newcomer"},
		{24, 1, 0, 25, "Newcomer"},
		{25, 2, 25, 75, "Participant"},
		{1499, 7, 1000, 1500, "Master"},
		{1500, 8, 1500, 2000, "Grandmaster"},
		{1999, 8, 1500, 2000, "Grandmaster"},
		{2000, 9, 2000, 2500, "Grandmaster II"},
		{2500, 10, 2500, 3000, "Grandmaster III"},
		{10000, 25, 10000, 10500, "Grandmaster XVIII"},
	} {
		level, next, needed := discussionKarmaLevelForScore(settings, test.karma)
		if level.Level != test.level || level.Threshold != test.threshold || level.Title != test.title || next != test.next || needed != test.next-test.karma {
			t.Errorf("karma %d: level %+v next %d needed %d, want level %d threshold %d next %d title %q",
				test.karma, level, next, needed, test.level, test.threshold, test.next, test.title)
		}
	}
	settings.Levels = []DiscussionKarmaLevel{{Level: 1, Threshold: 0, Title: "Starter"}, {Level: 2, Threshold: 10, Title: "Achiever"}}
	settings.LaterLevelInterval = 6
	level, next, needed := discussionKarmaLevelForScore(settings, 22)
	if level.Level != 4 || level.Threshold != 22 || level.Title != "Achiever III" || next != 28 || needed != 6 {
		t.Fatalf("custom interval level = %+v next %d needed %d", level, next, needed)
	}
}

func TestDiscussionKarmaAPIAccessSortingAndPrivacy(t *testing.T) {
	server, handler, john, _ := newDiscussionTestServer(t)
	store := server.store
	questionID := karmaThread(t, store, 1, 1, 1, discussionQuestion, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET private = 1, anonymous = 1, title = 'Never expose this title', body = 'Never expose this body' WHERE id = ?`, questionID); err != nil {
		t.Fatal(err)
	}
	answerID := karmaEntry(t, store, questionID, 2, discussionAnswer, false)
	if _, err := store.db.Exec(`UPDATE discussion_threads SET accepted_entry_id = ? WHERE id = ?`, answerID, questionID); err != nil {
		t.Fatal(err)
	}
	karmaReaction(t, store, questionID, answerID, "helpful", 1)
	karmaReaction(t, store, questionID, 0, "upvote", 2)

	rec := discussionStudentRequest(t, handler, john, http.MethodGet, "/api/discussion-karma?courseYearId=1&termId=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("student karma: %d %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	for _, forbidden := range []string{"Never expose", "anonymous", "alias", "threadId", "entryId", "voterIdentities"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("student karma leaked %q: %s", forbidden, raw)
		}
	}
	var studentResponse struct {
		Rules       DiscussionKarmaRules         `json:"rules"`
		Levels      []DiscussionKarmaLevel       `json:"levels"`
		Leaderboard []map[string]json.RawMessage `json:"leaderboard"`
		Self        *DiscussionKarmaStudent      `json:"self"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &studentResponse); err != nil {
		t.Fatal(err)
	}
	if studentResponse.Self == nil || studentResponse.Self.StudentID != 1 || studentResponse.Self.Earned != 16 {
		t.Fatalf("student self detail = %+v", studentResponse.Self)
	}
	if len(studentResponse.Leaderboard) != 2 || len(studentResponse.Levels) != 8 || studentResponse.Rules.QuestionPublished != 5 {
		t.Fatalf("student common data is incomplete: %s", raw)
	}
	for _, entry := range studentResponse.Leaderboard {
		for _, field := range []string{"earned", "lost", "net", "counts", "earnedByRule", "lostByRule", "downvotesReceived", "studentDownvotesReceived", "teacherDownvotesReceived", "downvoteThresholdPenalties"} {
			if _, ok := entry[field]; ok {
				t.Fatalf("classmate detail %q exposed in student leaderboard: %s", field, raw)
			}
		}
	}
	adminRec := adminRequest(t, handler, http.MethodGet, "/api/admin/discussion-karma?courseYearId=1&termId=1", nil)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin karma: %d %s", adminRec.Code, adminRec.Body.String())
	}
	var adminResponse struct {
		Leaderboard []DiscussionKarmaStudent `json:"leaderboard"`
		Self        *DiscussionKarmaStudent  `json:"self"`
	}
	if err := json.Unmarshal(adminRec.Body.Bytes(), &adminResponse); err != nil {
		t.Fatal(err)
	}
	if adminResponse.Self != nil || len(adminResponse.Leaderboard) != 2 || adminResponse.Leaderboard[0].StudentID != 2 ||
		adminResponse.Leaderboard[0].Rank != 1 || adminResponse.Leaderboard[0].AcceptedAnswers != 1 ||
		adminResponse.Leaderboard[0].EarnedByRule["acceptedAnswerAuthor"] != 15 || adminResponse.Leaderboard[1].Earned == 0 {
		t.Fatalf("admin details or deterministic ordering missing: %s", adminRec.Body.String())
	}

	if rec := discussionStudentRequest(t, handler, nil, http.MethodGet, "/api/discussion-karma?courseYearId=1&termId=1", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous karma status = %d", rec.Code)
	}
	outsider := discussionOutsiderCookies(t, server)
	if rec := discussionStudentRequest(t, handler, outsider, http.MethodGet, "/api/discussion-karma?courseYearId=1&termId=1", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider karma status = %d", rec.Code)
	}
	if rec := discussionStudentRequest(t, handler, john, http.MethodPost, "/api/discussion-karma?courseYearId=1&termId=1", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("karma POST status = %d", rec.Code)
	}
}
