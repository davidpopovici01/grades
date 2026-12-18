package portalserver

func (s *Store) migrateDiscussionRestrictionPenalty() error {
	return s.addColumnIfMissing("discussion_restrictions", "karma_penalty", "INTEGER NOT NULL DEFAULT 0")
}
