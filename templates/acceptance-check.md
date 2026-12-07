# Template: acceptance check

Written by: the Planner, as one comment on the requirement issue, after the implementation issues of the plan are closed.
Read by: a Maintainer, to accept the requirement or to send work back.

## Rules

- Check on the latest `main`, in a fresh work directory. Do not rely on the pull requests. Each pull request was checked alone; this check covers all of them together.
- Write one row for each line under "Requirements" in the requirement issue. Then write one row for each line under "Constraints", in the same table.
- Start each row with its ID. Line n of "Requirements" is `R<n>`. Line n of "Constraints" is `C<n>`. When the line names a requirement ID, such as `CWK-ACCEPT-009`, write that ID after `R<n>` too. Then shorten the rule to a few words.
- Show evidence. Write the command that you ran and the result, or the file and line that you read. A Maintainer uses the evidence to tell a real failure from a mistake in the check.
- Write `Fail` when a rule is not met. Do not fix anything.
- Sort every remaining item into exactly one of the three groups: "Fix in this requirement", "Needs a decision", or "No action". A remaining item is a `Fail` row or an item of a follow-up note on the requirement issue. Name each item by one ID: `R<n>`, `C<n>`, or the ID `F<pull request>-<n>` of the follow-up note. Use the same ID in the line `Remaining item: <ID>` of its fix issue. Give a reason in one line. Your instruction gives the three questions and their order.
- A follow-up note in the form "Nothing is left" (its only text is `Nothing is left.`) gives no item. Put a duplicate, or an item that a later pull request already did, under "No action".
- Under "Fix in this requirement", name the number of the fix issue of each item. Create every fix issue before you write the comment. At a later acceptance check of the same requirement issue, create no fix issue: put such an item under "Needs a decision", and say why.
- Under "Needs a decision", name the recommended place of each item in a few words: a new requirement issue, or the backlog. Do not write either of them.
- Keep each cell of the table to one or two lines: the name of the test or the file and line, and the result. Put command output in a `<details>` block after the table. Keep each item of a group to one line, and the text outside the table within 15 lines.
- Keep the heading `## Acceptance check` exactly as written. cumin looks for this heading. Keep each `###` heading of the template as a heading.

## Template

```markdown
## Acceptance check

I checked each requirement and each constraint on `main` at <commit SHA>.

| ID | Result | Evidence | Pull requests |
|---|---|---|---|
| R1 `CWK-<AREA>-<number>` <the rule, shortened> | Pass | <command and result, or file and line> | #101, #102 |
| R2 <the rule, shortened> | Fail | <what is missing, with evidence> | #103 |
| C1 <the constraint, shortened> | Pass | <command and result, or file and line> | #101 |

### Not included, as the plan says
<!-- Items that the plan summary listed under "Not included". Or "None". -->

### Fix in this requirement
<!-- One item for each remaining item to fix: the ID, the fix issue, and the reason. Or "None". -->
- R2: #110 — <the reason in one line>

### Needs a decision
<!-- One item for each remaining item that needs a decision: the ID, the recommended place, and the reason. Or "None". -->
- F103-2: a new requirement issue — <the reason in one line>

### No action
<!-- One item for each remaining item that needs no work: the ID and the reason. Or "None". -->
- F102-1: <the reason in one line>

### To accept
When a fix issue is listed: check it and its risk label, then add the label `cumin/status/ready` to it. When every fix issue is closed, the Planner checks again.
To accept: write each item under "Needs a decision" into a new requirement issue or into the backlog. Then close this issue.
To send work back: add a sub-issue, and write the line `Remaining item: <ID>` under "Context" when it fixes a remaining item. Then add the label `cumin/status/ready` to it.
```
