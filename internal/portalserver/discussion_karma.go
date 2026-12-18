package portalserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// DiscussionKarmaCounts contains aggregate activity only; it never identifies
// voters or the threads that produced the activity.
type DiscussionKarmaCounts struct {
	Questions                  int `json:"questions"`
	Statements                 int `json:"statements"`
	Discussions                int `json:"discussions"`
	Polls                      int `json:"polls"`
	Answers                    int `json:"answers"`
	Comments                   int `json:"comments"`
	PollParticipation          int `json:"pollParticipation"`
	QuestionUpvotesCast        int `json:"questionUpvotesCast"`
	QuestionUpvotesReceived    int `json:"questionUpvotesReceived"`
	HelpfulVotesCast           int `json:"helpfulVotesCast"`
	HelpfulReceived            int `json:"helpfulReceived"`
	AcceptedAnswers            int `json:"acceptedAnswers"`
	AcceptedOnQuestions        int `json:"acceptedOnQuestions"`
	Endorsements               int `json:"endorsements"`
	MeTooCast                  int `json:"meTooCast"`
	MeTooReceived              int `json:"meTooReceived"`
	EmojiThreadsReacted        int `json:"emojiThreadsReacted"`
	EmojiReactorsReceived      int `json:"emojiReactorsReceived"`
	FollowsReceived            int `json:"followsReceived"`
	BookmarksReceived          int `json:"bookmarksReceived"`
	StudentDownvotesCast       int `json:"studentDownvotesCast"`
	StudentDownvotesReceived   int `json:"studentDownvotesReceived"`
	TeacherDownvotesReceived   int `json:"teacherDownvotesReceived"`
	DownvoteThresholdPenalties int `json:"downvoteThresholdPenalties"`
	RestrictionPenalties       int `json:"restrictionPenalties"`
}

// DiscussionKarmaLeaderboardEntry is safe for every student in the course.
type DiscussionKarmaLeaderboardEntry struct {
	StudentID          int    `json:"studentId"`
	Name               string `json:"name"`
	Rank               int    `json:"rank"`
	Karma              int    `json:"karma"`
	Level              int    `json:"level"`
	Title              string `json:"title"`
	LevelThreshold     int    `json:"levelThreshold"`
	NextLevelThreshold int    `json:"nextLevelThreshold"`
	PointsToNextLevel  int    `json:"pointsToNextLevel"`
	Questions          int    `json:"questions"`
	Answers            int    `json:"answers"`
	AcceptedAnswers    int    `json:"acceptedAnswers"`
	HelpfulReceived    int    `json:"helpfulReceived"`
}

// DiscussionKarmaStudent adds the gross point breakdown visible to the student
// for their own row and to the teacher for every row.
type DiscussionKarmaStudent struct {
	DiscussionKarmaLeaderboardEntry
	Earned                     int                   `json:"earned"`
	Lost                       int                   `json:"lost"`
	Net                        int                   `json:"net"`
	DownvotesReceived          int                   `json:"downvotesReceived"`
	StudentDownvotesReceived   int                   `json:"studentDownvotesReceived"`
	TeacherDownvotesReceived   int                   `json:"teacherDownvotesReceived"`
	DownvoteThresholdPenalties int                   `json:"downvoteThresholdPenalties"`
	Counts                     DiscussionKarmaCounts `json:"counts"`
	EarnedByRule               map[string]int        `json:"earnedByRule"`
	LostByRule                 map[string]int        `json:"lostByRule"`
}

// DiscussionKarmaResult contains full totals for reports and a separately
// ranked public projection that excludes private and anonymous activity.
type DiscussionKarmaResult struct {
	Settings       DiscussionKarmaSettings           `json:"settings"`
	Students       []DiscussionKarmaStudent          `json:"students"`
	PublicStudents []DiscussionKarmaLeaderboardEntry `json:"publicStudents"`
}

type discussionKarmaResponse struct {
	CourseYearID int                              `json:"courseYearId"`
	TermID       int                              `json:"termId"`
	Rules        DiscussionKarmaRules             `json:"rules"`
	Levels       []DiscussionKarmaLevel           `json:"levels"`
	Leaderboard  any                              `json:"leaderboard"`
	Self         *DiscussionKarmaStudent          `json:"self,omitempty"`
	PublicSelf   *DiscussionKarmaLeaderboardEntry `json:"publicSelf,omitempty"`
}

type discussionKarmaThread struct {
	ID              int64
	Kind            string
	StudentPK       int
	Teacher         bool
	Anonymous       bool
	Private         bool
	AcceptedEntryID *int64
}

type discussionKarmaEntry struct {
	ID        int64
	ThreadID  int64
	ParentID  *int64
	AnswerID  *int64
	Kind      string
	StudentPK int
	Teacher   bool
	Anonymous bool
	Endorsed  bool
	DeletedAt *string
}

type discussionKarmaReaction struct {
	ThreadID  int64
	EntryID   int64
	Kind      string
	StudentPK int
}

type discussionKarmaThreadStudent struct {
	ThreadID  int64
	StudentPK int
}

type discussionKarmaRestriction struct {
	StudentPK int
	Penalty   int
}

type discussionKarmaCalculator struct {
	ctx          context.Context
	db           *sql.Tx
	settings     DiscussionKarmaSettings
	roster       map[int]*DiscussionKarmaStudent
	threads      map[int64]discussionKarmaThread
	entries      map[int64]discussionKarmaEntry
	reactions    []discussionKarmaReaction
	polls        []discussionKarmaThreadStudent
	follows      []discussionKarmaThreadStudent
	bookmarks    []discussionKarmaThreadStudent
	restrictions []discussionKarmaRestriction
	now          string
}

const discussionKarmaVisibleThread = `t.course_year_id = ? AND t.term_id = ?
	AND t.deleted_at IS NULL AND t.hidden = 0 AND t.pending = 0
	AND (t.scheduled_at IS NULL OR t.scheduled_at <= ?)`

// CalculateDiscussionKarma retains the store API used by non-request callers.
func (s *Store) CalculateDiscussionKarma(courseYearID, termID int) (*DiscussionKarmaResult, error) {
	return s.CalculateDiscussionKarmaContext(context.Background(), courseYearID, termID)
}

// CalculateDiscussionKarmaContext loads one consistent snapshot, then releases
// its read transaction before doing in-memory calculation and sorting.
func (s *Store) CalculateDiscussionKarmaContext(ctx context.Context, courseYearID, termID int) (*DiscussionKarmaResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	settings, err := discussionKarmaSettingsForCourse(ctx, tx, courseYearID, termID)
	if err != nil {
		return nil, err
	}
	calculator := &discussionKarmaCalculator{
		ctx: ctx, db: tx, settings: settings, roster: map[int]*DiscussionKarmaStudent{},
		threads: map[int64]discussionKarmaThread{}, entries: map[int64]discussionKarmaEntry{}, now: discussionNow(),
	}
	if err := calculator.load(courseYearID, termID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	students := calculator.clone().calculate(false)
	publicCalculation := calculator.clone().calculate(true)
	publicStudents := make([]DiscussionKarmaLeaderboardEntry, 0, len(publicCalculation))
	for _, student := range publicCalculation {
		publicStudents = append(publicStudents, student.DiscussionKarmaLeaderboardEntry)
	}
	return &DiscussionKarmaResult{Settings: settings, Students: students, PublicStudents: publicStudents}, nil
}

func (c *discussionKarmaCalculator) load(courseYearID, termID int) error {
	if err := c.loadRoster(courseYearID, termID); err != nil {
		return err
	}
	if err := c.loadThreads(courseYearID, termID); err != nil {
		return err
	}
	if err := c.loadEntries(courseYearID, termID); err != nil {
		return err
	}
	rows, err := c.db.QueryContext(c.ctx, `SELECT r.thread_id, r.entry_id, r.kind, r.student_pk
		FROM discussion_reactions r JOIN discussion_threads t ON t.id = r.thread_id
		WHERE `+discussionKarmaVisibleThread, courseYearID, termID, c.now)
	if err != nil {
		return err
	}
	for rows.Next() {
		var reaction discussionKarmaReaction
		if err := rows.Scan(&reaction.ThreadID, &reaction.EntryID, &reaction.Kind, &reaction.StudentPK); err != nil {
			rows.Close()
			return err
		}
		c.reactions = append(c.reactions, reaction)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	queries := []struct {
		destination *[]discussionKarmaThreadStudent
		sql         string
	}{
		{&c.polls, `SELECT DISTINCT v.thread_id, v.student_pk FROM discussion_poll_votes v
			JOIN discussion_threads t ON t.id = v.thread_id WHERE ` + discussionKarmaVisibleThread + ` AND t.kind = 'poll'`},
		{&c.follows, `SELECT f.thread_id, f.student_pk FROM discussion_follows f
			JOIN discussion_threads t ON t.id = f.thread_id WHERE ` + discussionKarmaVisibleThread},
		{&c.bookmarks, `SELECT b.thread_id, b.student_pk FROM discussion_bookmarks b
			JOIN discussion_threads t ON t.id = b.thread_id WHERE ` + discussionKarmaVisibleThread},
	}
	for _, item := range queries {
		values, err := c.loadThreadStudents(item.sql, courseYearID, termID)
		if err != nil {
			return err
		}
		*item.destination = values
	}
	restrictionRows, err := c.db.QueryContext(c.ctx, `SELECT student_pk, karma_penalty FROM discussion_restrictions
		WHERE course_year_id = ? AND term_id = ? AND (expires_at IS NULL OR julianday(expires_at) > julianday(?))`, courseYearID, termID, c.now)
	if err != nil {
		return err
	}
	defer restrictionRows.Close()
	for restrictionRows.Next() {
		var restriction discussionKarmaRestriction
		if err := restrictionRows.Scan(&restriction.StudentPK, &restriction.Penalty); err != nil {
			return err
		}
		c.restrictions = append(c.restrictions, restriction)
	}
	return restrictionRows.Err()
}

func (c *discussionKarmaCalculator) loadThreadStudents(query string, courseYearID, termID int) ([]discussionKarmaThreadStudent, error) {
	rows, err := c.db.QueryContext(c.ctx, query, courseYearID, termID, c.now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []discussionKarmaThreadStudent{}
	for rows.Next() {
		var value discussionKarmaThreadStudent
		if err := rows.Scan(&value.ThreadID, &value.StudentPK); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (c *discussionKarmaCalculator) loadRoster(courseYearID, termID int) error {
	rows, err := c.db.QueryContext(c.ctx, `SELECT ps.student_pk, ps.snapshot_json, COALESCE(pa.username, '')
		FROM published_students ps LEFT JOIN published_accounts pa ON pa.student_pk = ps.student_pk
		WHERE ps.course_year_id = ? AND ps.term_id = ? ORDER BY ps.student_pk`, courseYearID, termID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var studentPK int
		var raw []byte
		var username string
		if err := rows.Scan(&studentPK, &raw, &username); err != nil {
			return err
		}
		var snapshot map[string]any
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			return err
		}
		firstName, _ := snapshot["firstName"].(string)
		lastName, _ := snapshot["lastName"].(string)
		name := strings.TrimSpace(firstName + " " + lastName)
		if name == "" {
			name = username
		}
		c.roster[studentPK] = &DiscussionKarmaStudent{
			DiscussionKarmaLeaderboardEntry: DiscussionKarmaLeaderboardEntry{StudentID: studentPK, Name: name},
			EarnedByRule:                    map[string]int{}, LostByRule: map[string]int{},
		}
	}
	return rows.Err()
}

func (c *discussionKarmaCalculator) loadThreads(courseYearID, termID int) error {
	rows, err := c.db.QueryContext(c.ctx, `SELECT t.id, t.kind, t.student_pk, t.teacher, t.anonymous, t.private, t.accepted_entry_id
		FROM discussion_threads t WHERE `+discussionKarmaVisibleThread, courseYearID, termID, c.now)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var thread discussionKarmaThread
		var teacher, anonymous, private int
		if err := rows.Scan(&thread.ID, &thread.Kind, &thread.StudentPK, &teacher, &anonymous, &private, &thread.AcceptedEntryID); err != nil {
			return err
		}
		thread.Teacher = teacher != 0
		thread.Anonymous = anonymous != 0
		thread.Private = private != 0
		c.threads[thread.ID] = thread
	}
	return rows.Err()
}

func (c *discussionKarmaCalculator) loadEntries(courseYearID, termID int) error {
	rows, err := c.db.QueryContext(c.ctx, `SELECT e.id, e.thread_id, e.parent_id, e.answer_id, e.kind, e.student_pk, e.teacher, e.anonymous, e.endorsed, e.deleted_at
		FROM discussion_entries e JOIN discussion_threads t ON t.id = e.thread_id
		WHERE `+discussionKarmaVisibleThread+` AND e.kind IN ('answer', 'comment')`, courseYearID, termID, c.now)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var entry discussionKarmaEntry
		var teacher, anonymous, endorsed int
		if err := rows.Scan(&entry.ID, &entry.ThreadID, &entry.ParentID, &entry.AnswerID, &entry.Kind, &entry.StudentPK, &teacher, &anonymous, &endorsed, &entry.DeletedAt); err != nil {
			return err
		}
		entry.Teacher = teacher != 0
		entry.Anonymous = anonymous != 0
		entry.Endorsed = endorsed != 0
		c.entries[entry.ID] = entry
	}
	return rows.Err()
}

func (c *discussionKarmaCalculator) entryActive(entry discussionKarmaEntry) bool {
	if entry.DeletedAt != nil {
		return false
	}
	if entry.AnswerID != nil {
		answer, ok := c.entries[*entry.AnswerID]
		if !ok || answer.DeletedAt != nil {
			return false
		}
	}
	current := entry
	seen := map[int64]bool{}
	for current.ParentID != nil {
		if seen[current.ID] {
			return false
		}
		seen[current.ID] = true
		parent, ok := c.entries[*current.ParentID]
		if !ok || parent.DeletedAt != nil {
			return false
		}
		if entry.AnswerID != nil && parent.AnswerID != nil && *entry.AnswerID != *parent.AnswerID {
			return false
		}
		current = parent
	}
	return true
}

func (c *discussionKarmaCalculator) clone() *discussionKarmaCalculator {
	clone := *c
	clone.roster = make(map[int]*DiscussionKarmaStudent, len(c.roster))
	for studentPK, student := range c.roster {
		clone.roster[studentPK] = &DiscussionKarmaStudent{
			DiscussionKarmaLeaderboardEntry: DiscussionKarmaLeaderboardEntry{StudentID: studentPK, Name: student.Name},
			EarnedByRule:                    map[string]int{}, LostByRule: map[string]int{},
		}
	}
	return &clone
}

func discussionKarmaPublicThread(thread discussionKarmaThread, publicOnly bool) bool {
	return !publicOnly || (!thread.Anonymous && !thread.Private)
}

func discussionKarmaPublicEntry(entry discussionKarmaEntry, publicOnly bool) bool {
	return !publicOnly || !entry.Anonymous
}

func (c *discussionKarmaCalculator) student(studentPK int) *DiscussionKarmaStudent {
	return c.roster[studentPK]
}

func (c *discussionKarmaCalculator) studentThread(thread discussionKarmaThread) *DiscussionKarmaStudent {
	if thread.Teacher {
		return nil
	}
	return c.student(thread.StudentPK)
}

func (c *discussionKarmaCalculator) studentEntry(entry discussionKarmaEntry) *DiscussionKarmaStudent {
	if entry.Teacher {
		return nil
	}
	return c.student(entry.StudentPK)
}

func (c *discussionKarmaCalculator) eligibleClassmate(studentPK, authorPK int) *DiscussionKarmaStudent {
	if studentPK <= 0 || studentPK == authorPK {
		return nil
	}
	return c.student(studentPK)
}

func (c *discussionKarmaCalculator) award(studentPK int, rule string, points int) {
	student := c.student(studentPK)
	if student == nil || points <= 0 {
		return
	}
	student.Earned += points
	student.EarnedByRule[rule] += points
}

func (c *discussionKarmaCalculator) lose(studentPK int, rule string, points int) {
	student := c.student(studentPK)
	if student == nil || points <= 0 {
		return
	}
	student.Lost += points
	student.LostByRule[rule] += points
}

func (c *discussionKarmaCalculator) calculate(publicOnly bool) []DiscussionKarmaStudent {
	rules := c.settings.DiscussionKarmaRules
	for _, thread := range c.threads {
		if !discussionKarmaPublicThread(thread, publicOnly) {
			continue
		}
		author := c.studentThread(thread)
		if author == nil {
			continue
		}
		switch thread.Kind {
		case discussionQuestion:
			author.Counts.Questions++
			c.award(author.StudentID, "questionPublished", rules.QuestionPublished)
		case discussionStatement:
			author.Counts.Statements++
			c.award(author.StudentID, "statementPublished", rules.StatementPublished)
		case "discussion":
			author.Counts.Discussions++
			c.award(author.StudentID, "statementPublished", rules.StatementPublished)
		case discussionPoll:
			author.Counts.Polls++
			c.award(author.StudentID, "pollPublished", rules.PollPublished)
		}
	}
	for _, entry := range c.entries {
		thread := c.threads[entry.ThreadID]
		if !discussionKarmaPublicThread(thread, publicOnly) || !discussionKarmaPublicEntry(entry, publicOnly) || !c.entryActive(entry) {
			continue
		}
		author := c.studentEntry(entry)
		if author == nil {
			continue
		}
		switch entry.Kind {
		case discussionAnswer:
			author.Counts.Answers++
			c.award(author.StudentID, "answerPublished", rules.AnswerPublished)
		case discussionComment:
			author.Counts.Comments++
			c.award(author.StudentID, "commentPublished", rules.CommentPublished)
		}
		if entry.Kind == discussionAnswer && entry.Endorsed {
			author.Counts.Endorsements++
			c.award(author.StudentID, "endorsement", rules.Endorsement)
		}
	}

	for _, thread := range c.threads {
		if thread.Kind != discussionQuestion || thread.AcceptedEntryID == nil || !discussionKarmaPublicThread(thread, publicOnly) {
			continue
		}
		answer, ok := c.entries[*thread.AcceptedEntryID]
		if !ok || answer.ThreadID != thread.ID || answer.Kind != discussionAnswer || !discussionKarmaPublicEntry(answer, publicOnly) || !c.entryActive(answer) {
			continue
		}
		answerAuthor := c.studentEntry(answer)
		asker := c.studentThread(thread)
		if asker != nil && !answer.Teacher && answer.StudentPK == asker.StudentID {
			asker.Counts.AcceptedOnQuestions++
			asker.Counts.AcceptedAnswers++
			continue
		}
		if asker != nil {
			asker.Counts.AcceptedOnQuestions++
			c.award(asker.StudentID, "acceptedAnswerAsker", rules.AcceptedAnswerAsker)
		}
		if answerAuthor != nil {
			answerAuthor.Counts.AcceptedAnswers++
			c.award(answerAuthor.StudentID, "acceptedAnswerAuthor", rules.AcceptedAnswerAuthor)
		}
	}

	for _, vote := range c.polls {
		thread, ok := c.threads[vote.ThreadID]
		voter := c.student(vote.StudentPK)
		if !ok || !discussionKarmaPublicThread(thread, publicOnly) || voter == nil || (!thread.Teacher && thread.StudentPK == vote.StudentPK) {
			continue
		}
		voter.Counts.PollParticipation++
		c.award(voter.StudentID, "pollParticipation", rules.PollParticipation)
	}

	questionDownvotes := map[int64]int{}
	emojiSeen := map[[2]int64]bool{}
	for _, reaction := range c.reactions {
		thread, ok := c.threads[reaction.ThreadID]
		if !ok || !discussionKarmaPublicThread(thread, publicOnly) {
			continue
		}
		switch reaction.Kind {
		case "upvote":
			if reaction.EntryID != 0 || thread.Kind != discussionQuestion {
				continue
			}
			author := c.studentThread(thread)
			if author == nil {
				continue
			}
			if reaction.StudentPK != 0 && c.eligibleClassmate(reaction.StudentPK, thread.StudentPK) == nil {
				continue
			}
			author.Counts.QuestionUpvotesReceived++
			c.award(author.StudentID, "questionUpvoteAuthor", rules.QuestionUpvoteAuthor)
			if voter := c.eligibleClassmate(reaction.StudentPK, thread.StudentPK); voter != nil {
				voter.Counts.QuestionUpvotesCast++
				c.award(voter.StudentID, "questionUpvoteVoter", rules.QuestionUpvoteVoter)
			}
		case "helpful":
			entry, ok := c.entries[reaction.EntryID]
			if reaction.EntryID == 0 || !ok || entry.ThreadID != thread.ID || entry.Kind != discussionAnswer || !discussionKarmaPublicEntry(entry, publicOnly) || !c.entryActive(entry) {
				continue
			}
			author := c.studentEntry(entry)
			voter := c.eligibleClassmate(reaction.StudentPK, entry.StudentPK)
			if author == nil || voter == nil {
				continue
			}
			author.Counts.HelpfulReceived++
			voter.Counts.HelpfulVotesCast++
			c.award(author.StudentID, "helpfulAuthor", rules.HelpfulAuthor)
			c.award(voter.StudentID, "helpfulVoter", rules.HelpfulVoter)
		case "downvote":
			var author *DiscussionKarmaStudent
			if reaction.EntryID == 0 {
				if thread.Kind == discussionQuestion {
					author = c.studentThread(thread)
				}
			} else if entry, ok := c.entries[reaction.EntryID]; ok && entry.ThreadID == thread.ID && entry.Kind == discussionAnswer && discussionKarmaPublicEntry(entry, publicOnly) && c.entryActive(entry) {
				author = c.studentEntry(entry)
			}
			if author == nil {
				continue
			}
			author.DownvotesReceived++
			if reaction.StudentPK == 0 {
				author.Counts.TeacherDownvotesReceived++
				c.lose(author.StudentID, "teacherDownvote", rules.TeacherDownvote)
				continue
			}
			authorPK := thread.StudentPK
			if reaction.EntryID != 0 {
				authorPK = c.entries[reaction.EntryID].StudentPK
			}
			voter := c.eligibleClassmate(reaction.StudentPK, authorPK)
			if voter == nil {
				author.DownvotesReceived--
				continue
			}
			author.Counts.StudentDownvotesReceived++
			voter.Counts.StudentDownvotesCast++
			c.lose(author.StudentID, "studentDownvote", rules.StudentDownvote)
			if reaction.EntryID == 0 {
				questionDownvotes[thread.ID]++
			}
		case "me_too":
			if reaction.EntryID != 0 || thread.Kind != discussionQuestion {
				continue
			}
			author := c.studentThread(thread)
			voter := c.eligibleClassmate(reaction.StudentPK, thread.StudentPK)
			if author == nil || voter == nil {
				continue
			}
			author.Counts.MeTooReceived++
			voter.Counts.MeTooCast++
			c.award(author.StudentID, "meTooAuthor", rules.MeTooAuthor)
			c.award(voter.StudentID, "meTooVoter", rules.MeTooVoter)
		default:
			if reaction.EntryID != 0 || !strings.HasPrefix(reaction.Kind, "emoji:") {
				continue
			}
			author := c.studentThread(thread)
			voter := c.eligibleClassmate(reaction.StudentPK, thread.StudentPK)
			key := [2]int64{thread.ID, int64(reaction.StudentPK)}
			if author == nil || voter == nil || emojiSeen[key] {
				continue
			}
			emojiSeen[key] = true
			author.Counts.EmojiReactorsReceived++
			voter.Counts.EmojiThreadsReacted++
			c.award(author.StudentID, "emojiAuthor", rules.EmojiAuthor)
			c.award(voter.StudentID, "emojiReactor", rules.EmojiReactor)
		}
	}

	for threadID, count := range questionDownvotes {
		if count < rules.DownvoteThreshold {
			continue
		}
		thread := c.threads[threadID]
		author := c.studentThread(thread)
		author.Counts.DownvoteThresholdPenalties++
		c.lose(author.StudentID, "downvoteThresholdPenalty", rules.DownvoteThresholdPenalty)
	}
	for _, follow := range c.follows {
		thread := c.threads[follow.ThreadID]
		author := c.studentThread(thread)
		if !discussionKarmaPublicThread(thread, publicOnly) || author == nil || c.eligibleClassmate(follow.StudentPK, thread.StudentPK) == nil {
			continue
		}
		author.Counts.FollowsReceived++
		c.award(author.StudentID, "followAuthor", rules.FollowAuthor)
	}
	for _, bookmark := range c.bookmarks {
		thread := c.threads[bookmark.ThreadID]
		author := c.studentThread(thread)
		if !discussionKarmaPublicThread(thread, publicOnly) || author == nil || c.eligibleClassmate(bookmark.StudentPK, thread.StudentPK) == nil {
			continue
		}
		author.Counts.BookmarksReceived++
		c.award(author.StudentID, "bookmarkAuthor", rules.BookmarkAuthor)
	}
	for _, restriction := range c.restrictions {
		if publicOnly {
			continue
		}
		student := c.student(restriction.StudentPK)
		if student == nil {
			continue
		}
		student.Counts.RestrictionPenalties++
		c.lose(restriction.StudentPK, "restrictionPenalty", restriction.Penalty)
	}

	students := make([]DiscussionKarmaStudent, 0, len(c.roster))
	for _, student := range c.roster {
		student.Questions = student.Counts.Questions
		student.Answers = student.Counts.Answers
		student.AcceptedAnswers = student.Counts.AcceptedAnswers
		student.HelpfulReceived = student.Counts.HelpfulReceived
		student.StudentDownvotesReceived = student.Counts.StudentDownvotesReceived
		student.TeacherDownvotesReceived = student.Counts.TeacherDownvotesReceived
		student.DownvoteThresholdPenalties = student.Counts.DownvoteThresholdPenalties
		student.Net = student.Earned - student.Lost
		student.Karma = student.Net
		if student.Karma < rules.MinimumDisplayedKarma {
			student.Karma = rules.MinimumDisplayedKarma
		}
		level, next, needed := discussionKarmaLevelForScore(c.settings, student.Karma)
		student.Level = level.Level
		student.Title = level.Title
		student.LevelThreshold = level.Threshold
		student.NextLevelThreshold = next
		student.PointsToNextLevel = needed
		students = append(students, *student)
	}
	sort.Slice(students, func(i, j int) bool {
		a, b := students[i], students[j]
		if a.Karma != b.Karma {
			return a.Karma > b.Karma
		}
		if a.AcceptedAnswers != b.AcceptedAnswers {
			return a.AcceptedAnswers > b.AcceptedAnswers
		}
		if a.HelpfulReceived != b.HelpfulReceived {
			return a.HelpfulReceived > b.HelpfulReceived
		}
		aName, bName := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if aName != bName {
			return aName < bName
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.StudentID < b.StudentID
	})
	for i := range students {
		students[i].Rank = i + 1
	}
	return students
}

func discussionKarmaRoman(number int) string {
	if number <= 0 {
		return ""
	}
	if number > 3999 {
		return strconv.Itoa(number)
	}
	values := []struct {
		value  int
		symbol string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"},
		{50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
	var out strings.Builder
	for _, item := range values {
		for number >= item.value {
			out.WriteString(item.symbol)
			number -= item.value
		}
	}
	return out.String()
}

func discussionKarmaLevelForScore(settings DiscussionKarmaSettings, karma int) (DiscussionKarmaLevel, int, int) {
	levels := settings.Levels
	index := 0
	for i := 1; i < len(levels) && karma >= levels[i].Threshold; i++ {
		index = i
	}
	current := levels[index]
	next := 0
	if index+1 < len(levels) {
		next = levels[index+1].Threshold
	} else {
		last := levels[len(levels)-1]
		extra := 0
		if karma >= last.Threshold {
			extra = (karma - last.Threshold) / settings.LaterLevelInterval
		}
		current.Level = len(levels) + extra
		current.Threshold = last.Threshold + extra*settings.LaterLevelInterval
		if extra > 0 {
			current.Title = last.Title + " " + discussionKarmaRoman(extra+1)
		}
		next = last.Threshold + (extra+1)*settings.LaterLevelInterval
	}
	return current, next, next - karma
}

func (s *Server) handleDiscussionKarma(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		discussionMethodNotAllowed(w)
		return
	}
	actor := s.discussionActor(w, r, false)
	if actor == nil {
		return
	}
	courseYearID, termID, err := discussionCourseQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.discussionCourse(w, actor, courseYearID, termID) == nil {
		return
	}
	result, err := s.store.CalculateDiscussionKarmaContext(r.Context(), courseYearID, termID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to calculate karma"})
		return
	}
	response := discussionKarmaResponse{CourseYearID: courseYearID, TermID: termID,
		Rules: result.Settings.DiscussionKarmaRules, Levels: result.Settings.Levels}
	if actor.Teacher {
		response.Leaderboard = result.Students
	} else {
		response.Leaderboard = result.PublicStudents
		for i := range result.Students {
			if result.Students[i].StudentID == actor.StudentPK {
				copy := result.Students[i]
				response.Self = &copy
				break
			}
		}
		for i := range result.PublicStudents {
			if result.PublicStudents[i].StudentID == actor.StudentPK {
				copy := result.PublicStudents[i]
				response.PublicSelf = &copy
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func decodeDiscussionKarmaSettings(body []byte) (DiscussionKarmaSettings, error) {
	var envelope map[string]json.RawMessage
	if err := decodeDiscussionKarmaJSON(body, &envelope); err != nil {
		return DiscussionKarmaSettings{}, err
	}
	raw := body
	if settingsRaw, ok := envelope["settings"]; ok {
		if len(envelope) != 1 {
			return DiscussionKarmaSettings{}, fmt.Errorf("settings must be the only envelope field")
		}
		raw = settingsRaw
	}
	var fields map[string]json.RawMessage
	if err := decodeDiscussionKarmaJSON(raw, &fields); err != nil {
		return DiscussionKarmaSettings{}, err
	}
	required := []string{"questionPublished", "statementPublished", "pollPublished",
		"answerPublished", "commentPublished", "pollParticipation", "questionUpvoteVoter", "questionUpvoteAuthor",
		"helpfulVoter", "helpfulAuthor", "acceptedAnswerAuthor", "acceptedAnswerAsker", "endorsement",
		"meTooVoter", "meTooAuthor", "emojiReactor", "emojiAuthor", "followAuthor", "bookmarkAuthor",
		"studentDownvote", "teacherDownvote", "downvoteThreshold", "downvoteThresholdPenalty",
		"minimumDisplayedKarma", "laterLevelInterval", "levels"}
	for _, name := range required {
		value, ok := fields[name]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return DiscussionKarmaSettings{}, fmt.Errorf("%s is required and cannot be null", name)
		}
	}
	var settings DiscussionKarmaSettings
	if err := decodeDiscussionKarmaJSON(raw, &settings); err != nil {
		return DiscussionKarmaSettings{}, err
	}
	if err := settings.validate(); err != nil {
		return DiscussionKarmaSettings{}, err
	}
	return settings, nil
}

func decodeDiscussionKarmaJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid settings JSON: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("settings body must contain one JSON value")
	}
	return nil
}

func (s *Server) handleDiscussionKarmaSettings(w http.ResponseWriter, r *http.Request) {
	actor := s.discussionActor(w, r, r.Method != http.MethodGet)
	if actor == nil || !actor.Teacher {
		return
	}
	courseYearID, termID, err := discussionCourseQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.discussionCourse(w, actor, courseYearID, termID) == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		settings, err := s.store.DiscussionKarmaSettingsForCourse(courseYearID, termID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load karma settings"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
	case http.MethodPut:
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		settings, err := decodeDiscussionKarmaSettings(body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := s.store.SaveDiscussionKarmaSettings(courseYearID, termID, settings); err != nil {
			if errors.Is(err, errDiscussionKarmaCourseNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "course not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save karma settings"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
	case http.MethodDelete:
		if err := s.store.ResetDiscussionKarmaSettings(courseYearID, termID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to reset karma settings"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"settings": defaultDiscussionKarmaSettings()})
	default:
		discussionMethodNotAllowed(w)
	}
}
