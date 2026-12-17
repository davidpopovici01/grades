package portalserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxDiscussionKarmaPoints     = 1_000_000
	maxDiscussionKarmaThreshold  = 1_000_000_000
	maxDiscussionKarmaLevelCount = 64
	maxDiscussionKarmaTitleRunes = 80
)

// DiscussionKarmaRules contains every configurable scoring value. Losses are
// stored as positive magnitudes and subtracted by the calculator.
type DiscussionKarmaRules struct {
	QuestionPublished        int `json:"questionPublished"`
	StatementPublished       int `json:"statementPublished"`
	PollPublished            int `json:"pollPublished"`
	AnswerPublished          int `json:"answerPublished"`
	CommentPublished         int `json:"commentPublished"`
	PollParticipation        int `json:"pollParticipation"`
	QuestionUpvoteVoter      int `json:"questionUpvoteVoter"`
	QuestionUpvoteAuthor     int `json:"questionUpvoteAuthor"`
	HelpfulVoter             int `json:"helpfulVoter"`
	HelpfulAuthor            int `json:"helpfulAuthor"`
	AcceptedAnswerAuthor     int `json:"acceptedAnswerAuthor"`
	AcceptedAnswerAsker      int `json:"acceptedAnswerAsker"`
	Endorsement              int `json:"endorsement"`
	MeTooVoter               int `json:"meTooVoter"`
	MeTooAuthor              int `json:"meTooAuthor"`
	EmojiReactor             int `json:"emojiReactor"`
	EmojiAuthor              int `json:"emojiAuthor"`
	FollowAuthor             int `json:"followAuthor"`
	BookmarkAuthor           int `json:"bookmarkAuthor"`
	StudentDownvote          int `json:"studentDownvote"`
	TeacherDownvote          int `json:"teacherDownvote"`
	DownvoteThreshold        int `json:"downvoteThreshold"`
	DownvoteThresholdPenalty int `json:"downvoteThresholdPenalty"`
	MinimumDisplayedKarma    int `json:"minimumDisplayedKarma"`
	LaterLevelInterval       int `json:"laterLevelInterval"`
}

// DiscussionKarmaLevel is one named rung in the open-ended title ladder.
type DiscussionKarmaLevel struct {
	Level     int    `json:"level"`
	Threshold int    `json:"threshold"`
	Title     string `json:"title"`
}

// DiscussionKarmaSettings is the complete per-course karma configuration.
type DiscussionKarmaSettings struct {
	DiscussionKarmaRules
	Levels []DiscussionKarmaLevel `json:"levels"`
}

func defaultDiscussionKarmaSettings() DiscussionKarmaSettings {
	return DiscussionKarmaSettings{
		DiscussionKarmaRules: DiscussionKarmaRules{
			QuestionPublished:        5,
			StatementPublished:       3,
			PollPublished:            3,
			AnswerPublished:          5,
			CommentPublished:         1,
			PollParticipation:        1,
			QuestionUpvoteVoter:      1,
			QuestionUpvoteAuthor:     5,
			HelpfulVoter:             1,
			HelpfulAuthor:            5,
			AcceptedAnswerAuthor:     15,
			AcceptedAnswerAsker:      5,
			Endorsement:              5,
			MeTooVoter:               1,
			MeTooAuthor:              2,
			EmojiReactor:             1,
			EmojiAuthor:              1,
			FollowAuthor:             1,
			BookmarkAuthor:           1,
			StudentDownvote:          2,
			TeacherDownvote:          10,
			DownvoteThreshold:        5,
			DownvoteThresholdPenalty: 10,
			MinimumDisplayedKarma:    0,
			LaterLevelInterval:       500,
		},
		Levels: []DiscussionKarmaLevel{
			{Level: 1, Threshold: 0, Title: "Newcomer"},
			{Level: 2, Threshold: 25, Title: "Participant"},
			{Level: 3, Threshold: 75, Title: "Contributor"},
			{Level: 4, Threshold: 150, Title: "Helper"},
			{Level: 5, Threshold: 300, Title: "Expert"},
			{Level: 6, Threshold: 600, Title: "Mentor"},
			{Level: 7, Threshold: 1000, Title: "Master"},
			{Level: 8, Threshold: 1500, Title: "Grandmaster"},
		},
	}
}

func (settings *DiscussionKarmaSettings) validate() error {
	pointValues := []struct {
		name  string
		value int
	}{
		{"questionPublished", settings.QuestionPublished},
		{"statementPublished", settings.StatementPublished},
		{"pollPublished", settings.PollPublished},
		{"answerPublished", settings.AnswerPublished},
		{"commentPublished", settings.CommentPublished},
		{"pollParticipation", settings.PollParticipation},
		{"questionUpvoteVoter", settings.QuestionUpvoteVoter},
		{"questionUpvoteAuthor", settings.QuestionUpvoteAuthor},
		{"helpfulVoter", settings.HelpfulVoter},
		{"helpfulAuthor", settings.HelpfulAuthor},
		{"acceptedAnswerAuthor", settings.AcceptedAnswerAuthor},
		{"acceptedAnswerAsker", settings.AcceptedAnswerAsker},
		{"endorsement", settings.Endorsement},
		{"meTooVoter", settings.MeTooVoter},
		{"meTooAuthor", settings.MeTooAuthor},
		{"emojiReactor", settings.EmojiReactor},
		{"emojiAuthor", settings.EmojiAuthor},
		{"followAuthor", settings.FollowAuthor},
		{"bookmarkAuthor", settings.BookmarkAuthor},
		{"studentDownvote", settings.StudentDownvote},
		{"teacherDownvote", settings.TeacherDownvote},
		{"downvoteThresholdPenalty", settings.DownvoteThresholdPenalty},
	}
	for _, item := range pointValues {
		if item.value < 0 || item.value > maxDiscussionKarmaPoints {
			return fmt.Errorf("%s must be between 0 and %d", item.name, maxDiscussionKarmaPoints)
		}
	}
	if settings.DownvoteThreshold < 1 || settings.DownvoteThreshold > maxDiscussionKarmaPoints {
		return fmt.Errorf("downvoteThreshold must be between 1 and %d", maxDiscussionKarmaPoints)
	}
	if settings.MinimumDisplayedKarma < 0 || settings.MinimumDisplayedKarma > maxDiscussionKarmaThreshold {
		return fmt.Errorf("minimumDisplayedKarma must be between 0 and %d", maxDiscussionKarmaThreshold)
	}
	if settings.LaterLevelInterval < 1 || settings.LaterLevelInterval > maxDiscussionKarmaPoints {
		return fmt.Errorf("laterLevelInterval must be between 1 and %d", maxDiscussionKarmaPoints)
	}
	if len(settings.Levels) == 0 || len(settings.Levels) > maxDiscussionKarmaLevelCount {
		return fmt.Errorf("levels must contain between 1 and %d entries", maxDiscussionKarmaLevelCount)
	}
	previousThreshold := -1
	for i := range settings.Levels {
		level := &settings.Levels[i]
		if level.Level != i+1 {
			return fmt.Errorf("level numbers must be consecutive starting at 1")
		}
		if level.Threshold < 0 || level.Threshold > maxDiscussionKarmaThreshold {
			return fmt.Errorf("level %d threshold is out of range", i+1)
		}
		if i == 0 && level.Threshold != 0 {
			return fmt.Errorf("level 1 threshold must be 0")
		}
		if level.Threshold <= previousThreshold {
			return fmt.Errorf("level thresholds must be strictly increasing")
		}
		previousThreshold = level.Threshold
		level.Title = strings.TrimSpace(level.Title)
		if level.Title == "" || !utf8.ValidString(level.Title) || utf8.RuneCountInString(level.Title) > maxDiscussionKarmaTitleRunes {
			return fmt.Errorf("level %d title must contain 1 to %d characters", i+1, maxDiscussionKarmaTitleRunes)
		}
		for _, r := range level.Title {
			if unicode.IsControl(r) {
				return fmt.Errorf("level %d title contains control characters", i+1)
			}
		}
	}
	return nil
}

func (s *Store) migrateDiscussionKarma() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS discussion_karma_settings (
		course_year_id INTEGER NOT NULL,
		term_id INTEGER NOT NULL,
		settings_json TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		PRIMARY KEY (course_year_id, term_id)
	);`)
	if err != nil {
		return fmt.Errorf("migrate discussion karma: %w", err)
	}
	return nil
}

// DiscussionKarmaSettingsForCourse returns defaults when no override is stored.
func (s *Store) DiscussionKarmaSettingsForCourse(courseYearID, termID int) (DiscussionKarmaSettings, error) {
	settings := defaultDiscussionKarmaSettings()
	var raw string
	err := s.db.QueryRow(`SELECT settings_json FROM discussion_karma_settings
		WHERE course_year_id = ? AND term_id = ?`, courseYearID, termID).Scan(&raw)
	if err == sql.ErrNoRows {
		return settings, nil
	}
	if err != nil {
		return DiscussionKarmaSettings{}, err
	}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return DiscussionKarmaSettings{}, fmt.Errorf("invalid stored karma settings: %w", err)
	}
	if err := settings.validate(); err != nil {
		return DiscussionKarmaSettings{}, fmt.Errorf("invalid stored karma settings: %w", err)
	}
	return settings, nil
}

func discussionKarmaSettingsForCourse(ctx context.Context, db *sql.Tx, courseYearID, termID int) (DiscussionKarmaSettings, error) {
	settings := defaultDiscussionKarmaSettings()
	var raw string
	err := db.QueryRowContext(ctx, `SELECT settings_json FROM discussion_karma_settings
		WHERE course_year_id = ? AND term_id = ?`, courseYearID, termID).Scan(&raw)
	if err == sql.ErrNoRows {
		return settings, nil
	}
	if err != nil {
		return DiscussionKarmaSettings{}, err
	}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return DiscussionKarmaSettings{}, fmt.Errorf("invalid stored karma settings: %w", err)
	}
	if err := settings.validate(); err != nil {
		return DiscussionKarmaSettings{}, fmt.Errorf("invalid stored karma settings: %w", err)
	}
	return settings, nil
}

var errDiscussionKarmaCourseNotFound = errors.New("course not found")

// SaveDiscussionKarmaSettings validates and replaces one existing course's overrides.
func (s *Store) SaveDiscussionKarmaSettings(courseYearID, termID int, settings DiscussionKarmaSettings) error {
	if err := settings.validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM published_courses WHERE course_year_id = ? AND term_id = ?)`,
		courseYearID, termID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return errDiscussionKarmaCourseNotFound
	}
	if _, err := tx.Exec(`INSERT INTO discussion_karma_settings(course_year_id, term_id, settings_json, updated_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(course_year_id, term_id) DO UPDATE SET
		settings_json = excluded.settings_json, updated_at = excluded.updated_at`,
		courseYearID, termID, raw, discussionNow()); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetDiscussionKarmaSettings removes overrides, restoring default rules.
func (s *Store) ResetDiscussionKarmaSettings(courseYearID, termID int) error {
	_, err := s.db.Exec(`DELETE FROM discussion_karma_settings WHERE course_year_id = ? AND term_id = ?`, courseYearID, termID)
	return err
}
