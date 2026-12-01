# Grading Rules

This document describes how grades, flags, and category totals behave.

## Category Scoring Modes

Each category can use a grading scheme.

Available schemes:

- `average`
- `completion`
- `total-points`
- `extra-credit`

## Extra-Credit Categories

The `extra-credit` scheme implements a PowerSchool-compatible weighted-category bonus. Configure it with a separate weight in addition to regular category weights:

```powershell
grades categories set-scheme "Extra Credit" extra-credit
grades categories set-weight "Extra Credit" 5
```

Rules:

- ungraded, missing, and scores at or below `100%` count as `100%`
- scores above `100%` remain above `100%`
- multiple assignments average their individual baseline-adjusted percentages
- a category with no assignments is inactive
- optional extra-credit work does not appear as missing, late, or redo action items

The category keeps its weight in the normal weighted-total denominator. It is not an additive `+5` calculation:

```text
overall = sum(category percent × category weight) / sum(category weights)
```

For regular weights totaling `100`, regular grade `G`, extra-credit weight `w`, and extra-credit score `E`:

```text
overall = (100G + wE) / (100 + w)
bonus over the grade without the category = w(E - G) / (100 + w)
```

For `G = 80` and `w = 5`:

- `E = 100` gives `80.952%`: the baseline boosts a below-100 regular grade slightly; it is not neutral
- `E = 110` gives `81.429%`: the higher score earns a larger bonus
- moving from the baseline to `110%` adds another `5 × 10 / 105 = 0.476` points

Thus the 100% baseline avoids penalizing non-participants whose regular grade is at most 100%, while scores above 100% earn more. See the export guide for the required PowerSchool setup.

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
