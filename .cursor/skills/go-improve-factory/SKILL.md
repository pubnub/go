---
name: go-improve-factory
description: >-
  Review a go-implementation-skill run in the same conversation and change the
  factory only where this run shows a later task of the same kind would be
  faster, more accurate, or cheaper in context. Covers the implementation
  skill, go-pr-review, .ai/knowledge, AGENTS.md pointers, and Cursor hooks.
  Use when the user invokes go-improve-factory after an implementation,
  with or without notes on how the run felt. Skip when this conversation
  has no factory run.
disable-model-invocation: true
---

# Factory retrospective

Run this after `go-implementation-skill`, in the same conversation. Judge the factory from how that run actually went. A run that needs no factory change is a successful result. Say so and stop. Do not add process, knowledge, or hooks to look thorough.

Do not delegate this to a subagent. The evidence is this conversation. Do not re-implement the ticket, and do not review the SDK change for merge. `go-pr-review` already did that.

## Git

Git is read-only, same as `go-implementation-skill`. Edit factory files with file tools. The user commits.

## Context gate

A factory run is present only when this conversation shows `go-implementation-skill` was followed: its checklist, the analysis, the questions, the edits, the tests, or the review loops.

These do not count:

- This skill was invoked in a chat that never ran the factory
- A summary pasted from another chat
- The skill files were only read or discussed
- An SDK edit that did not follow `go-implementation-skill`
- Compaction left only the outcome. Decisions, questions, corrections, test failures, and the review ledger are gone

If no run is present, reply with this and stop:

```markdown
## Factory retrospective

Skipped. This skill belongs in a conversation that already ran go-implementation-skill. This conversation has no such run.
```

If the run stopped early, review only the steps that happened.

## Inputs

User impressions are optional. They count as evidence of friction or as a standing preference about how the agent should work. They do not lower the bar below. A feeling that the run was slow is not, by itself, a new rule.

## Factory files

| Surface | When it is the right place |
|---------|----------------------------|
| `.cursor/skills/go-implementation-skill/SKILL.md` | A step was silent or vague, and that caused a wrong plan, a wasted round, or a late fix. Standing user preferences go under Implementation rules, above the HTML comment, as one bullet. |
| `.cursor/skills/go-pr-review/SKILL.md` | The review's verdict or a finding class was wrong, and the skill's text is why. |
| `.ai/knowledge/<owning-note>.md` | A stable repo rule was missing or false, and this run had to rediscover or unlearn it. |
| New `.ai/knowledge/<topic>.md` | The lesson is real and none of `endpoints.md`, `errors.md`, `testing.md`, or `datasync.md` owns the topic. |
| `AGENTS.md` | A new knowledge note needs one pointer, or a convention stated there is false. |
| `.cursor/hooks.json`, `.cursor/hooks/` | Propose only. See Apply. |

The rule itself lives in one place. A new note gets one pointer in `AGENTS.md`, one row in the implementation skill's read table, and one line in `go-pr-review`'s knowledge list. Do not paste the rule into all four.

Never edit `evals/worktrees/`. Those are snapshots.

## Do not change

SDK product code, tests, `README.md`, `CHANGELOG.md`, `Version`, `.pubnub.yml`. If the finished tree disagrees with the user's latest instruction, name that under Open on the task. Do not fix it here.

Do not edit this skill unless its own instructions contradicted each other and blocked this retrospective.

## Procedure

```
- [ ] Context gate
- [ ] Reconstruct the run, including later user input
- [ ] Split execution misses from factory gaps
- [ ] Keep only candidates that pass the bar
- [ ] Apply those edits
- [ ] Reply
```

### Reconstruct

From this conversation, note only what is concrete:

- Ticket, outcome, and whether the final tree matches the last user instruction
- Corrections and extra requirements after the run started
- Questions whose answers were already in a peer, a knowledge note, or the ticket comments
- Wrong turns: bad peer, failed command, test fixed on the wrong side, valid review finding, rejected review finding
- Context that was spent re-deriving a stable fact from a large file or a subagent
- Review loops that found new real defects versus loops that repeated a rejected finding

Open a factory file only to check whether a candidate is already written there. Do not read every knowledge note up front. Do not judge the factory from the diff alone.

### Execution miss vs factory gap

An execution miss: the factory already says what to do, and this run did not do it. Record it in the reply. Do not add a second copy of the rule.

A factory gap: the factory is silent, wrong, or vague enough that a careful next run would repeat the waste or the defect.

One execution miss is not a hook and not a new checklist item.

### Where to look

Use these buckets. An empty bucket is a valid result. Do not fill a bucket because it is listed.

- Quality and speed: a sharper step or a better peer rule would have reached the final behavior in fewer rounds
- Context: a few lines in the owning note would replace a large read or a subagent this run needed. A hook is only for a mechanical tool check the skill already forbids and the run still performed
- Tests: a behavior class that Step 4 and `testing.md` both omit, which this run shipped untested or which review caught late
- Knowledge: a stable rule that was wrong or missing. Not this ticket's path, payload, status code, or field list
- Else: a standing user preference, or a review-skill blind spot that caused a wrong verdict or a wasted loop

### Bar

Every edit has to pass all of these. One failure, and the candidate is left out.

1. Evidence is in this conversation (the trace or the user's note about this run).
2. A later task of this kind hits the same gap. A one-off ticket fact does not.
3. The factory does not already say it.
4. It is not a one-time execution miss.
5. It is the smallest edit that prevents the recurrence.
6. It is shorter than the waste it removes, or it prevents a wrong public behavior.
7. It does not add a step, read, command, loop, or file "in case".

Knowledge edits stay a few lines in the owning note. A note that restates a peer file is too long. Ticket requirements, example payloads, and one-off statuses do not belong in the factory.

### Apply

Apply text edits that pass the bar. Match the voice of the file you edit: short, imperative, same terms as that file.

Do not apply these. Put them under Proposed, with the evidence and the file you would change:

- A new or changed hook
- Deleting or weakening a safety rule (read-only Git, no secrets, no unapproved breaking change, enum order, review stays read-only, the denied `go test ./...` forms)
- Any new mandatory read, test command, or review pass on every future task

A hook has to be a project hook, on the narrowest event, local and deterministic, with no network. Fail open unless it denies a known-dangerous command. Read `.cursor/hooks.json` before proposing one. `preToolUse` on Shell already wraps Go tests and denies all-package `go test`. `afterFileEdit` and `stop` already record and run gofmt. A hook is the wrong tool for reminding the agent to read a note.

### Check the edit

Re-read what you changed. Remove it if it duplicates another factory file, contradicts the code, or is longer than the lesson.

## Reply

Chat only. Do not write a report file.

```markdown
## Factory retrospective

<One sentence: no factory change, or what class of gap was fixed.>

### This run
- Ticket, outcome, and the friction that mattered. A few bullets.

### Applied
- `path` — what changed, and the moment in this run that justified it

### Proposed
- Change — why it was not applied

### Left out
- Candidate — which bar it failed, or that it was an execution miss

### Open on the task
- The tree disagrees with the user's latest instruction, or None
```

Omit a section when it is empty, except the opening sentence. When nothing was applied or proposed, "Left out" still lists what was considered, so the user can disagree.

## Calibration

Apply:

- The user corrected a stable naming or wire rule that no note states, and the next endpoint in that family will need it. Add a few lines to the owning note.
- Step 2 asked for a product decision the ticket had not made. That is not a factory gap. Leave the questions as they are.
- Review kept flagging README for a new endpoint that follows peers. The review skill already says that needs no README paragraph. Execution miss. Leave the skill alone.
- The agent inserted an Objects enum in the middle, and the skill already forbids it. Execution miss.
- The user stated a standing preference, such as how comments should read, and Implementation rules do not already say it. One bullet there.

Leave out:

- A paragraph that copies this endpoint's path and body into `endpoints.md`
- A hook that tells the agent to open `datasync.md`
- A sixth review loop, or a new test command, because this run felt long
- A second copy of a rule that is already in `AGENTS.md` or the skill
- Any lesson taken from general SDK knowledge rather than this run
