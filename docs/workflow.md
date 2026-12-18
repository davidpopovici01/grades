# Workflow Guide

This guide shows the intended teacher workflow from setup through export.

## 1. Create Or Select Context

The CLI works best when you set context first.

Show the dashboard:

```powershell
grades
```

Set the active year, term, and course:

```powershell
grades context use year 2026-27
grades context use term "Fall 2026"
grades context use course 1
```

Optional:

```powershell
grades context use section 12A
grades context use assignment HW1
```

### Multiple Classes

If you teach more than one class, each course keeps its own saved context. When you switch courses, the previous course's section and assignment are remembered and the new course's last-used context is restored automatically.

```powershell
grades context use course APCSA
grades context use section 12A
grades context use assignment HW1
# APCSA's context is saved automatically

grades context use course APCSP
# APCSP's last section/assignment are restored
```

Saved profiles live in `~/.grades/contexts/<Course>.yaml`. Shared settings such as portal configuration stay in `~/.grades/config.yaml`.

You can list and clean up profiles:

```powershell
grades context profiles
grades context forget APCSP
```

For even faster switching, create shell aliases that pre-load a class:

```powershell
# PowerShell
function ga { grades --class APCSA @args }
function gp { grades --class APCSP @args }
```

```bash
# Bash / zsh
alias ga='grades --class APCSA'
alias gp='grades --class APCSP'
```

Then `ga enter`, `gp show`, etc. work exactly like `grades` but start in the right class. You can also set the `GRADES_CONTEXT` environment variable instead of `--class`.

## 2. Set Up The Class

### Guided Setup

```powershell
grades setup
```

Use this when starting a new course-year from scratch.

### CSV Setup

Roster:

```powershell
grades import
```

Categories:

```powershell
grades categories import
```

## 3. Configure Categories

List categories:

```powershell
grades categories list
```

Set weights:

```powershell
grades categories set-weight Homework 40
grades categories set-weight Exam 60
```

Set schemes:

```powershell
grades categories set-scheme Homework completion
grades categories set-scheme Exam average
```

Set default pass rates:

```powershell
grades categories pass-rate Homework 80
grades categories pass-rate Exam raw
```

`raw` means the category uses raw numeric grades rather than pass/fail-style completion scoring.

### Overall Extra Credit

Enable Extra Credit once per course and term:

```powershell
grades extra-credit enable
```

The app automatically prepares its internal `Extra Credit` category with a default 1% PowerSchool weight. You do not create a category or assignment in the CLI. Use `extra-credit status` to check the setting. `extra-credit disable` pauses bonus calculation and export without deleting student entries; re-enabling restores them. Website changes appear after the next `grades publish` or export.

Set each student's overall bonus independently of assignments:

```powershell
grades extra-credit set Alice 1
grades extra-credit set Bob 0.5
grades extra-credit list
```

Or enter bonuses interactively:

```powershell
grades extra-credit enter
```

Search for a student and the app displays their current bonus before prompting for a new score. Blank input keeps it. Use `undo`/`u` to restore the previous value and `done`/`q` to finish. `grades extra-credit enter Alice` goes directly to Alice's prompt. To give all currently blank students the same bonus without overwriting existing values, use `grades extra-credit fill enter 1`.

The points add directly to the regular weighted total: Alice moves from 89 to 90. Set 0 to clear a bonus. After the next publish or export, the student and teacher websites show regular total, bonus, and final total, and What-If includes the same bonus.

In PowerSchool, create the matching Extra Credit category and one generated assignment with the same fixed weight. Run `grades categories export` after changing regular grades or bonuses. See [Grading Rules](grading-rules.md#overall-extra-credit) for the direct formula and [Import And Export](import-export.md#overall-extra-credit-export) for the PowerSchool compatibility calculation.

## 4. Create Assignments

```powershell
grades assignments add
```

The assignment prompt asks for:

- title
- max score
- category
- pass rate

When an assignment is created, the CLI switches to it automatically.

## 5. Enter Grades

Standard mode:

```powershell
grades enter
```

Ordered by last name:

```powershell
grades enter -lastname
```

Useful inputs:

- `8`
- `19r`
- `l`
- `p` or `pass`
- `f` or `fail`
- `cheat`

Examples:

- `l` marks a scoreless late entry
- `19r` stores a score and forces redo
- `pass` stores a pass result
- `fail` stores a redo-required result with no score
- `cheat` stores a locked zero that cannot be overwritten through normal grade entry

## 6. Review Progress

Current assignment:

```powershell
grades show
```

Whole course or section:

```powershell
grades gradebook
grades overview
grades categories totals
```

### Mid-Semester Cutoff

If you want `grades overview` to ignore older assignments (for example, after a midterm):

```powershell
grades overview --set-after 12
```

This persists the cutoff for the current course and term. From then on, `grades overview` only checks assignments with an ID greater than `12`.

To clear it later:

```powershell
grades overview --clear-after
```

To override the persisted cutoff for a single run:

```powershell
grades overview --after 15
```

Student detail:

```powershell
grades students show Noah
```

The student view includes:

- weighted total at the top
- category totals
- assignment list
- category per assignment
- flags
- `Counts As` percentage

## 7. Manage Flags

Bulk late conversion:

```powershell
grades mark-late
```

Undo bulk late conversion:

```powershell
grades mark-late -undo
```

Clear individual flags:

```powershell
grades clear-late Noah
grades clear-redo Noah
grades clear-cheat Noah
```

## 8. Export Grades

Export the current assignment:

```powershell
grades assignments export
```

Batch export all pending assignments:

```powershell
grades export
```

Or:

```powershell
grades assignments export -all
```

The export system tracks:

- assignments never exported
- assignments changed since the last confirmed export

After each export, the CLI asks:

```text
Was the export successful? [y/N]
```

Only a confirmed export is marked complete.

### Student Portal

When `portal.url` is set in `~/.grades/config.yaml`, every export (including `grades export` and `grades assignments export`) also pushes the course snapshot to the student portal. To publish without exporting, run:

```powershell
grades publish
```

See [`portal-deployment.md`](portal-deployment.md) for setup.

### Class Q&A And Announcements

The portal's **Discussion** page is separate from grade snapshots. Students can ask questions, start statements or discussions, answer classmates, comment, upload images with alt text, vote in polls, follow threads, and bookmark or search class posts. Questions can be marked resolved by accepting an answer; teacher endorsements are a separate quality signal.

Students can display their names or choose **Anonymous to classmates**. Anonymous authors receive a pseudonym that is stable within one thread but changes across threads. The teacher always sees the real author, including in participation reports and moderation tools, with an **Anonymous to classmates** label beside the real name. **Private to teacher** is a separate option for questions classmates should not see.

Use **Admin → Discussion** to create and schedule announcements, organize categories and posting templates, answer or endorse questions, pin or lock threads, handle duplicates, review edits, approve or decline pending posts, add staff-only notes, and temporarily restrict posting. The statistics view reports each student's questions, statements, answers, comments, accepted answers, endorsements, helpful votes, and poll participation, plus class response times and nonparticipants. Reports can be filtered and exported as CSV. These measurements do not automatically change any grade.

#### Karma And The Leaderboard

Each course has an all-time karma leaderboard. Karma measures discussion participation; it does not affect academic grades. The teacher can change every value below under **Discussion → Course settings → Karma**. Changing a rule recalculates existing activity immediately.

Default earning rules:

| Action | Karma |
|---|---:|
| Publish a question | +5 for the author |
| Publish a statement, discussion, or poll | +3 for the author |
| Post an answer | +5 for the answer author |
| Post a normal comment | +1 for the comment author |
| Participate in a poll | +1 per poll |
| Upvote a classmate's question | +1 for the voter and +5 for the question author |
| Mark a classmate's answer Helpful | +1 for the voter and +5 for the answer author |
| Have an answer accepted | +15 for the answer author |
| Have an answer accepted on your question | +5 for the asker |
| Receive a teacher endorsement | +5 for the answer author |
| Use **I have this question too** | +1 for the participant and +2 for the question author |
| React to a classmate's thread with emoji | +1 for the reactor and +1 for the author, once per classmate per thread |
| Have a classmate follow or bookmark your thread | +1 for the author per classmate and action |

The asker receives the +5 acceptance bonus even when the teacher selects an answer on their behalf. Accepting one's own answer gives no acceptance bonus. Teacher content, staff-only notes, self-interactions, and automatic self-follows earn nothing. Reading, editing, uploading images, and changing a poll vote add no separate points. Multiple emoji on one thread do not increase its interaction award.

Students can comment on answers as well as the main question. Replies can be nested, and each normal comment earns its author +1 once.

Default losses:

| Action | Karma |
|---|---:|
| Student downvote on a question or answer | −2 for the author per student |
| Teacher downvote on a question or answer | −10 for the author |
| Question has five or more student downvotes | Additional −10 for the author while it remains at or above five |
| Active posting restriction | Teacher-chosen amount for the restricted student |

The teacher downvote is separate from the student threshold. Casting a downvote costs the voter nothing. Students cannot vote on their own content, and upvote/Helpful and downvote are mutually exclusive per target. A restriction penalty is chosen when the restriction is created or edited and applies once while active. It does not repeat daily, and it reverses when the restriction expires or is removed early. Updating a restriction replaces its previous penalty.

Removing a vote, reopening an accepted answer, removing an endorsement, unfollowing, removing a bookmark, removing Me too, or removing the last emoji reverses the associated award or loss. Pending, scheduled, hidden, or deleted content and its interactions have no karma effect; restoring content recalculates its current effect. Displayed karma cannot fall below zero by default.

Default levels:

| Level | Minimum karma | Title |
|---:|---:|---|
| 1 | 0 | Newcomer |
| 2 | 25 | Participant |
| 3 | 75 | Contributor |
| 4 | 150 | Helper |
| 5 | 300 | Expert |
| 6 | 600 | Mentor |
| 7 | 1000 | Master |
| 8 | 1500 | Grandmaster |

Levels continue without a maximum. By default, each additional 500 karma advances one level: 2000 is Level 9 — Grandmaster II, then 2500 is Level 10 — Grandmaster III. The teacher can customize title names, thresholds, and the later-level interval.

The public student leaderboard excludes anonymous and private activity, including its effect on public scores, counts, and ranks. It uses current roster names and public aggregate activity only, without voter identities or thread links. Restriction penalties are disciplinary details visible only to the student and teacher, so they do not change the public leaderboard. Students can see their own full totals and detailed points breakdown, including anonymous/private activity; the teacher can see all full breakdowns and include karma in the CSV report.

Notifications are in-app rather than email. Discussion content remains available to the teacher if a student leaves the roster, but that student loses access; deleting a published course also deletes its discussion records, karma settings, and uploaded images.

## 9. Backup And Repair

Backup:

```powershell
grades system db backup
```

Copy the database to the portal server over SSH (requires `portal.server` in `~/.grades/config.yaml`):

```powershell
grades system db backup-remote
```

Audit repairable legacy rows:

```powershell
grades system repair audit
```

Apply repairs:

```powershell
grades system repair apply
```
