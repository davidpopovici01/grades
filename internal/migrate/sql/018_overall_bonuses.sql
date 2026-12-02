CREATE TABLE student_overall_bonuses (
  course_year_id INTEGER NOT NULL,
  term_id        INTEGER NOT NULL,
  student_pk     INTEGER NOT NULL,
  bonus_points   REAL NOT NULL,
  updated_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (course_year_id, term_id, student_pk),
  FOREIGN KEY (course_year_id) REFERENCES course_years(course_year_id) ON DELETE CASCADE,
  FOREIGN KEY (term_id) REFERENCES terms(term_id) ON DELETE CASCADE,
  FOREIGN KEY (student_pk) REFERENCES students(student_pk) ON DELETE CASCADE
);

CREATE INDEX idx_overall_bonuses_student ON student_overall_bonuses(student_pk);

CREATE TABLE legacy_extra_credit_backfills (
  course_year_id INTEGER NOT NULL,
  term_id        INTEGER NOT NULL,
  applied_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (course_year_id, term_id),
  FOREIGN KEY (course_year_id) REFERENCES course_years(course_year_id) ON DELETE CASCADE,
  FOREIGN KEY (term_id) REFERENCES terms(term_id) ON DELETE CASCADE
);
