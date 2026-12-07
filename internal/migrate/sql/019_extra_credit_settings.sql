CREATE TABLE extra_credit_settings (
  course_year_id INTEGER NOT NULL,
  term_id        INTEGER NOT NULL,
  enabled        INTEGER NOT NULL CHECK (enabled IN (0, 1)),
  updated_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (course_year_id, term_id),
  FOREIGN KEY (course_year_id) REFERENCES course_years(course_year_id) ON DELETE CASCADE,
  FOREIGN KEY (term_id) REFERENCES terms(term_id) ON DELETE CASCADE
);
