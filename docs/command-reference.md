# Command Reference

This is a concise reference for the current command structure.

## Top-Level

```text
grades
grades --class <course>
grades setup
grades context ...
grades students ...
grades categories ...
grades assignments ...
grades enter
grades rubric ...
grades show
grades pass
grades fill ...
grades mark-late
grades mark-zero-redo
grades mark-zero-late
grades clear-late
grades clear-redo
grades clear-cheat
grades extra-credit ...
grades gradebook
grades overview
grades stats ...
grades reports ...
grades excel-report
grades system ...
grades import ...
grades export
grades publish
grades web ...
grades version
```

Use `grades --class <course>` (or the `GRADES_CONTEXT` environment variable) to run any command with a specific course's saved context. This is useful for shell aliases such as `ga='grades --class APCSA'`.

Example:

```powershell
grades --class APCSA enter
$env:GRADES_CONTEXT = "APCSA"; grades enter
```

## Dashboard

```powershell
grades
```

Shows the current context and suggested next steps.

## Context

```powershell
grades context use year <name-or-id>
grades context use term <name>
grades context use course <name-or-id>
grades context use section <name-or-id>
grades context use assignment <title-or-id>
```

Switching courses automatically saves the previous course's context and restores the new course's last-used context. Profiles are stored under `~/.grades/contexts/<Course>.yaml`.

```powershell
grades context profiles
grades context forget <course>
```

```powershell
grades context clear year
grades context clear term
grades context clear course-year
grades context clear section
grades context clear assignment
```

```powershell
grades context list years
grades context list terms
grades context list courses
grades context list sections
grades context list assignments
grades context list students
```

## Students

```powershell
grades students add
grades students remove [student]
grades students list
grades students show <student>
grades students edit [student]
grades students edit id
grades students import-powerschool <file>
grades students deactivate [student]
grades students activate [student]
grades students sort
```

## Categories

```powershell
grades categories list
grades categories set-weight <category> <percent>
grades categories weight <category> <percent>
grades categories schemes
grades categories set-scheme <category> <scheme>
grades categories pass-rate <category> <percent|raw>
grades categories show <category>
grades categories hide <category>
grades categories set-visibility <category> <true|false>
grades categories drop-lowest <category> <n>
grades categories import [file]
grades categories copy-year [course-year]
grades categories setup-csv [file]
grades categories scores
grades categories totals
grades categories export
```

`show`, `hide`, and `set-visibility` control whether a category appears in the overview.

`drop-lowest` drops each student's N lowest assignment scores in the category (0 disables it). Missing work counts as 0%, so it is dropped first; at least one assignment always remains.

`copy-year` copies the whole category setup (schemes, pass rates, overview visibility, drop-lowest rules, weights, and the source's extra-credit enabled/disabled state) from another course-year into the current course-year and term. With no argument it picks the most recent other year of the same course — i.e. last year. Typical start-of-year flow:

```powershell
grades use year "2026-27"      # keeps your course and section when they exist in the new year
grades use term "Semester 1"
grades categories copy-year    # copies last year's setup
grades categories list         # review
```

For `import`, the CSV columns are `category`, `weight`, `scheme`, `pass_rate`, `show_in_overview`, `drop_lowest`. Schemes are `completion` (needs a `pass_rate` like `80`) and `average` or `total-points` (use `pass_rate` = `raw`). `weight` is a plain number of percent (e.g. `40`); `show_in_overview` is `TRUE`/`FALSE` (blank keeps the default); `drop_lowest` is a non-negative integer (blank or `0` keeps everything). Rows whose first cell starts with `#` are ignored.

Extra credit is managed by `extra-credit enable`, not by manually creating or importing a category. Overall bonuses are stored separately per student and added directly to the regular weighted total; they do not come from assignments. See [Grading Rules](grading-rules.md#overall-extra-credit).

## Overall Extra Credit

```powershell
grades extra-credit enable
grades extra-credit disable
grades extra-credit status
grades extra-credit set <student> <points>
grades extra-credit enter [student]
grades extra-credit fill enter [score]
grades extra-credit list
```

`set` changes the points added directly to the student's regular total in the current course and term. For example, a regular total of 89 with a 1-point bonus becomes 90. Set 0 to clear the bonus. `list` shows bonuses for the current section or course.

`enter` searches students like `grades enter`, shows each matched student's current bonus, and prompts for a new score. Blank input keeps the current value. Interactive entry supports `done`/`quit`/`q`/`exit` and `undo`/`u`. With a student argument, it goes directly to that student's current-value prompt.

`fill enter` applies one score only to students without an existing bonus row, preserving bonuses already entered. If score is omitted, it prompts for one.

`enable` automatically prepares the internal `Extra Credit` category with a default 1% PowerSchool weight; no manual category or assignment setup is needed in the CLI. `disable` pauses totals and export without deleting stored bonuses. `status` shows the current setting. Website changes appear after the next `grades publish` or export.

PowerSchool needs one matching Extra Credit category with one generated assignment at the same fixed weight. When enabled, `grades categories export` includes it automatically and calculates the score needed to reproduce the direct bonus. Student category tables omit this internal category; a green/grey bonus label appears under the final score instead. What-If shows the meaningful bonus points, not the synthetic compatibility score.

## Assignments

The `assignments` command can also be run as `grades a`.

```powershell
grades assignments add
grades assignments list
grades assignments show [assignment-id]
grades assignments edit
grades assignments delete [assignment-id]
grades assignments max <points>
grades assignments pass-rate <percent|raw|default>
grades assignments export [file]
grades assignments export -all
```

Curve tools:

```powershell
grades assignments curve show
grades assignments curve set <lift>
grades assignments curve target <desired-average>
```

## Grade Entry And Flags

```powershell
grades enter
grades enter -lastname
grades show
grades pass [student]
grades fill pass
grades fill enter [score]
grades mark-late
grades mark-late -undo
grades mark-zero-redo
grades mark-zero-late
grades clear-late [student]
grades clear-redo [student]
grades clear-cheat [student]
```

## Rubric Grading

```powershell
grades rubric link <file.docx>
grades rubric          # same as: grades rubric enter
grades rubric enter
grades rubric list
```

`rubric link` parses a rubric DOCX (criteria rows are detected by the `____/N` blanks in the `Points` column), shows the parsed criteria, and links it to the active assignment. The template is stored in the database, so the original file is no longer needed afterwards.

`rubric enter` grades students by name (same roster search as `grades enter`):

- Students who already have a rubric are flagged, and their scores pre-fill for editing.
- On a terminal, an interactive sheet opens: `↑`/`↓` move between criteria, `0`-`9` set the highlighted score, `l`/`r` toggle late/redo flags, `s` saves, `q`/`Esc` cancels. In a pipe, plain per-criterion prompts are used instead (Enter keeps the existing score).
- The rubric total is recorded as the student's grade for the assignment (with the usual audit trail), and a filled, printable DOCX is written to `~/.grades/rubrics/<assignment-id>_<Assignment_Title>/<student-id>_<Last>_<First>.docx` (the IDs keep paths unique when assignments or students share names).
- A linked rubric cannot be replaced once students have recorded rubric scores for that assignment.

`rubric list` shows which roster students already have a rubric for the active assignment.

## Outstanding Work (Without Switching Assignments)

```powershell
grades make-up list <student>
grades make-up enter <student>
grades make-up pass <student>
grades redo list <student>
grades redo pass <student>
```

`make-up` now includes any active redo work as well as late/missing assignments, so `make-up pass` can clear a zero-score redo in one step.

## Reporting

```powershell
grades gradebook
grades overview
grades overview --after <assignment-id>
grades overview --set-after <assignment-id>
grades overview --clear-after
grades stats assignment
grades stats section
grades stats student <student-id>
grades reports suggest
grades reports create <student> [file]
grades excel-report [workbook]
```

`excel-report` fills the Senior 2 APCSA Excel report. Before prompting for C scores, it opens the workbook read-only and validates the Excel/LibreOffice backend, worksheet, teacher header, and every student's name. Any validation failure stops the command before C-score entry or workbook backup. Flags: `--workbook`, `--sheet` (default `Senior2`), `--teacher`, `--exam-category` (default `Midterm`), `--printable`, `--skip-c-scores`.

Overview cutoff:

- `grades overview --after <id>` — one-time override, only checks assignments with ID greater than `<id>`
- `grades overview --set-after <id>` — persist the cutoff for the current course and term
- `grades overview --clear-after` — remove the persisted cutoff

## Import

```powershell
grades import
grades import students <file>
grades import roster <file>
grades import setup-csv [file]
```

## Export

```powershell
grades export
grades export grades [file]
grades categories export
```

`grades export` exports every assignment in the current course and term that still needs export confirmation. `grades categories export` does the same for per-student category totals, writing one CSV per new or modified category and displaying each category's weight of the total grade. When `portal.url` is set in `~/.grades/config.yaml`, export also pushes the course snapshot to the student portal afterwards (same as `grades publish`).

## Student Portal

```powershell
grades publish
grades web serve [addr]
grades web token
grades web accounts init [default-password] [-m]
grades web accounts list
grades web accounts reset <student> [-p <password>] [-m]
```

- `grades publish` pushes the current course and term to the portal over HTTP when `portal.url` is configured; with no `portal.url` it skips with a notice.
- `grades web serve` runs a local preview of the student portal (default `127.0.0.1:8080`), serving the built React app from `portal-web/dist` when available and reading grade data straight from the database.
- `grades web token` prints the admin (teacher) token from your config, for pasting into the portal's `/admin` login page.
- `grades web accounts` manages the local student accounts that are included in each publish.

See [`portal-deployment.md`](portal-deployment.md) for server setup and configuration.

## System

```powershell
grades system db reset
grades system db backup [file]
grades system db backup-remote
grades system migrate up
grades system migrate down
grades system repair audit
grades system repair apply
```

`grades system db backup-remote` copies the database to the portal server over SSH; it needs `portal.server` (and optionally `portal.key` / `portal.remote_dir`) in `~/.grades/config.yaml`.

## Version

```powershell
grades version
```

Shows the CLI version (injected at build time; `dev` for `go run`).

## Legacy Aliases

Some older command locations still work for compatibility, but the commands above are the current documented structure.
