# Grading Rules

This document describes how grades, flags, and category totals behave.

## Category Scoring Modes

Each category can use a grading scheme.

Available schemes:

- `average`
- `completion`
- `total-points`
- `extra-credit`

## Overall Extra Credit

Overall extra credit is a per-student value added directly after the regular weighted calculation. It is independent of assignments and category averages:

```text
regular total G = sum(active regular category percent × weight) / sum(active regular weights)
final total F = G + overall extra-credit points B
```

For example, `89 + 1 = 90`. The default bonus is zero, and the final total is not capped at 100.

Set a student's bonus with:

```powershell
grades extra-credit set Alice 1
grades extra-credit set Alice 0   # clear the bonus
grades extra-credit list
```

For interactive entry, use:

```powershell
grades extra-credit enter         # search students, with undo
grades extra-credit enter Alice   # show Alice's current bonus and prompt for a score
grades extra-credit fill enter 1  # fill only students with no existing bonus row
```

Interactive entry displays the current bonus before each score prompt. Blank input keeps the current value. `undo`/`u` restores the previous value, and `done`/`quit`/`q`/`exit` finishes. Fill preserves every existing bonus and applies its score only to students without a bonus row.

The CLI, student website, teacher/admin website, and What-If calculators show regular total, bonus points, and final total without treating the bonus as an assignment.

### Upgrading From Assignment-Based Extra Credit

On the first startup after upgrading, the app backfills any previous assignment-based extra-credit contribution into each student's overall bonus using the old normalized-weight formula. This preserves the previous final total. The backfill runs once per course and term, prints how many students were migrated, and never overwrites an existing overall bonus. The old assignments remain stored for audit purposes but no longer affect grades.

An existing manually configured extra-credit setup automatically migrates to enabled. Its student entries, category/export history, and existing PowerSchool weight are preserved. A later disabled choice is never overwritten by startup migration.

### Built-In Enable/Disable and PowerSchool Compatibility

New course-terms start disabled. Enable the feature with:

```powershell
grades extra-credit enable
grades extra-credit status
```

The app automatically prepares an internal category named `Extra Credit` with a default PowerSchool weight of 1%. There is no manual category setup and no CLI assignment. `extra-credit disable` pauses bonus addition and export without deleting any stored student bonuses; re-enabling restores them. Website changes appear after the next `grades publish` or export, not immediately in an already-published snapshot.

PowerSchool still needs one matching Extra Credit category containing one generated assignment. Its fixed weight should match the CLI value, normally 1%. This weight is only a compatibility parameter, not the bonus amount, and does not change when bonuses change.

On the student website, Extra Credit never appears in the category table. The final score has a green `Extra credit +N pts` label for a positive bonus and a grey zero-bonus label. Synthetic PowerSchool scores and compatibility weights are never shown as the student's bonus.

When exporting, the app calculates the assignment score that makes PowerSchool produce `G+B`. With active regular weight `R` and Extra Credit weight `w`:

```text
exported score E = G + B(R + w) / w
```

PowerSchool then computes `(RG + wE)/(R+w) = G+B`. For `R=100`, `w=1`, `G=89`, and `B=1`, the generated assignment score is `190`, producing a final total of `90`. A zero bonus exports `E=G`, leaving the regular total unchanged.

The generated score is only a PowerSchool transport value and is not shown as the student's bonus on the website. See the export guide for Extra Points and first-import verification.

## Raw Score Categories

Raw-score categories use the recorded numeric grade directly.

Examples:

- Tests
- Projects
- Major assessments
- Classwork

These categories normally use:

```text
pass_rate = raw
```

Scored raw grades also receive the standard penalties:

- `late` subtracts `10%`
- `redo` subtracts `10%`

For example, a `100%` raw score marked late counts as `90%` in averages, category totals, the portal, and exports.

## Completion / Pass-Rate Categories

Completion categories use a threshold-based model.

Examples:

- Homework
- Practice
- Quick checks

Each assignment or category can define a pass rate. If no assignment-level pass rate is set, the category default is used.

If neither is defined, the app falls back to the normal default behavior already configured in the grading logic.

## Pass Threshold Logic

For completion-style scoring:

- score below pass threshold -> `0%`
- fail / redo-only -> `0%`
- missing -> `0%`
- scoreless late -> `0%`
- pass at or above threshold -> `100%`

Then penalties apply:

- `late` subtracts `10%`
- `redo` subtracts `10%`

Examples:

- passed, no flags -> `100%`
- passed, late -> `90%`
- passed, redo -> `90%`
- passed, late + redo -> `80%`

## Drop Lowest

Each category can drop its N lowest assignment scores per student:

```powershell
grades categories drop-lowest Quizzes 1
grades categories drop-lowest Quizzes 0   # back to counting everything
```

Rules:

- only assignments that count toward the category average are considered (a score or a flag must exist)
- ranking uses each assignment's effective percent, after curves, pass rates, and late/redo penalties
- ties drop the higher-point assignment first, then the earlier assignment
- at least one assignment always remains; a category can never be emptied by dropping
- missing work counts as `0%`, so it is dropped first
- `average` / `completion`: dropped assignments leave the mean
- `total-points`: dropped assignments leave both the earned and possible sums
- the student portal marks dropped assignments with a `dropped` badge and the What-If Studio applies the same rule

## Flags

### Missing

Missing indicates no valid submission.

Effects:

- contributes zero
- appears in overview
- can be bulk-converted to late using `mark-late`

### Late

Late can exist with or without a score.

Rules:

- `mark-late` replaces missing with scoreless late
- `mark-late -undo` converts scoreless late back to missing
- `mark-late` is intended as a bulk conversion

Overview behavior:

- late only appears in overview when there is no score attached

### Redo

Redo means the student must redo the work.

Rules:

- a score below the pass threshold sets redo
- redo is sticky
- a later higher score does not automatically clear redo
- use `clear-redo` to remove it explicitly

Overview behavior:

- redo appears in overview when the score is below the threshold
- if the student has since passed and redo remains stored, overview treats it as OK
- `grades show` still shows the stored flag state

### Cheat

`cheat` is a locked zero.

Rules:

- created by entering `cheat`
- does not show up in overview
- cannot be overwritten through normal grade entry
- must be cleared with `clear-cheat`
- appears in the gradebook as a visually distinct zero

## Grade Entry Inputs

Examples of supported inputs:

- `8`
- `8l`
- `19r`
- `l`
- `p`
- `pass`
- `f`
- `fail`
- `cheat`

Meaning:

- `l` -> scoreless late
- `19r` -> score plus explicit redo
- `pass` -> pass result
- `fail` -> redo-required result with no score
- `cheat` -> locked zero

## Views

### grades show

Shows the current assignment with the actual stored flags.

This is the best view for checking the exact state of an entry.

### grades overview

Shows per-student grouped status for the current term.

Current behavior:

- `Late` only shows when there is no score
- `Redo` shows for below-threshold / active redo work
- otherwise the work is treated as OK in overview

You can set an assignment cutoff so older assignments are ignored. See `grades overview --set-after` and `grades overview --clear-after`.

### grades gradebook

Shows the broader table view across assignments.

Important display behaviors:

- colored cells
- chunked output when there are many assignments
- passing numeric grades can be shown in green
- cheat entries are shown distinctly

## Student Status

Students can be:

- `active`
- `inactive`

Inactive students are hidden from normal active workflows such as:

- list
- gradebook
- overview
- grade entry lookup

But they are still handled specially during export.

## Repair Command

The repair command exists to normalize legacy rows that were created under older rules.

Use:

```powershell
grades system repair audit
grades system repair apply
```

It currently repairs cases such as:

- `missing + late` -> late only
- low score with missing redo flag -> add redo
- redo-only zero-score rows -> scoreless redo
