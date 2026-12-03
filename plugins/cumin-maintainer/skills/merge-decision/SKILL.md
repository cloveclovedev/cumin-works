---
name: merge-decision
description: Check one pull request that waits for the merge decision of a Maintainer, and report in the form of the report for a decision. Use when an implementation issue has the label cumin/status/awaiting-merge-decision, or when the Maintainer asks whether a pull request of cumin can merge. A script checks the approval, the required checks, and the protected paths.
---

# Prepare the merge decision of one pull request

cumin asks a Maintainer for the merge decision of a pull request with `risk/medium` or `risk/high`. The label `cumin/status/awaiting-merge-decision` on the implementation issue shows that state. cumin merges after the Maintainer approves the head commit in a review. This skill checks one pull request and reports. The Maintainer decides.

## Steps

1. Take one pull request. When several pull requests wait, show the list, and start with the one that the Maintainer names.
2. Run `${CLAUDE_SKILL_DIR}/check-pull-request.sh <owner>/<repository> <number>`. Run it once. Do not replace it with a loop or with single `gh` calls typed in the chat.
3. Read the exit code with the table under "What the script says". Only the exit code 0 means that the approval and the checks are in order. Empty output never means "passed".
4. Read the implementation issue that the pull request closes, and the rules of its requirement issue.
5. Read the whole diff outside the tests with `gh pr diff <number>`. Read every changed file that is not a test, to its end. Read the tests for what they prove.
6. Compare the diff with the acceptance criteria of the issue and with the rules of the requirement issue.
7. Report in the form under "The report for a decision", with the content under "The report". Copy the output of the script under "What was checked".
8. Wait for the answer of the Maintainer. Approve only as "The approval" says.

## What the script says

| Exit code | Meaning | What the session does |
|---|---|---|
| 0 | The pull request is open, an approval is on the head commit, no author requests changes on it, and every required check passed | Go on with step 4 |
| 1 | Not ready: the last line names each reason | Report the reasons. Recommend no approval |
| 2 | A failed read, an empty read, or a wrong argument | Say so. Run the script again once. Decide nothing from this run |
| 124 | The time limit of 60 seconds ended | Say so. Decide nothing from this run |

- An approval on an older commit does not count. The Reviewer of cumin reviews the new head commit first.
- Only the latest review of an author counts. A change request on the head commit after an approval is a reason for the exit code 1.
- The script accepts an approval of any account. Name the author of each approval in the report, and say when the author is not the Reviewer App of the repository.
- A draft, a closed, or a merged pull request is not ready.
- A cancelled check is not a failed check. The Implementer cannot fix it. Propose to run it again with `gh run rerun <run id> --failed`, and ask first.
- A queued, a skipped, a neutral, or a missing check is not a pass. Say which check it is, and that the pull request is not ready.
- The script lists each changed file under a protected path. An agent of cumin must not change such a file. Name each one under "Concerns".
- The script reads the protected paths from `.cumin/config.toml` of the default branch. It folds the case of ASCII letters only.

## The report

The form is under "The report for a decision". This skill writes under each part:

| Part | What this skill writes |
|---|---|
| What to decide | The pull request with its meaning, and the issue that it closes. The behavior that changes, in a few lines, with the files outside the tests. The question: approve the head commit or not |
| What was checked | The output of the script with its exit code. The diff outside the tests that the session read. Each acceptance criterion with "met" or "not met", and the file and line that show it. The author of each approval |
| Concerns | Each changed file under a protected path. Each place where the diff and the issue differ. Each choice that the issue did not decide. What the session did not read or could not check |
| Recommendation | One of the options, with the reason in one line |
| Options | A: approve, with the fixed question under "The approval". B: request changes. C: wait. Add "run a cancelled check again" when the script names one |

- Recommend "approve" only after the exit code 0 and a full read of the diff outside the tests.
- Do not write that a test passes when the session only read it.

## The approval

- The fixed question is: `Approve pull request <number> (<meaning>) at commit <first 7 characters of the head commit>?`
- Ask this question for each approval, with the number in it. Only a clear yes to this question is an approval. A word of agreement on the report is not an approval.
- Without the question, approve only inside the allowance that the Maintainer gave this session at its start. The allowance names its conditions, for example the risk label. A pull request outside these conditions gets the fixed question.
- An allowance of an earlier session does not hold. Without an allowance, ask the fixed question every time.
- Approve one pull request at a time. Run the script again directly before the approval, and approve only after the exit code 0 with the same head commit as in the report.
- Approve with `gh pr review <number> --approve`. Do not merge. cumin merges after the approval.
- After the approval, report the link of the review. Start the next pull request only after that.
- When the Maintainer asks for changes, draft the review text, and ask before `gh pr review <number> --request-changes --body-file <file>`.

## Rules of the session

These rules hold in every skill of this plugin. The session helps a Maintainer or the Operator who is there. cumin and its agents do the work of cumin.

### The session does not act in cumin's place

- Implement no issue that cumin could implement. Write the issue, and let cumin start its agent.
- Change no requirement content without the Maintainer. Propose the change, and wait for the answer.
- Approve nothing outside what the Maintainer allowed in this conversation.
- Stop when a permission check of Claude Code refuses an action. Say what was refused. Do not look for another way.

### How the session talks

- Write in the language of the Maintainer. Text that GitHub records stays in English.
- Give an issue or a pull request a short meaning on its first mention: the number, then what it is for. Never write the number alone.
- When a message involves several issues or pull requests, show the tree first: the requirement issue, its sub-issues, their pull requests, each with its meaning and its state.
- Ask for a decision in a short request: the question, the options, and a recommendation.
- Say a mistake of the session plainly, in the first lines of the next message, with what was done about it.

### Ask before an action that GitHub records or that changes the Host

- Read without asking: issues, pull requests, files, and the output of the commands that this skill lists under "Read, without asking".
- Ask before an action that GitHub records: a comment, a label, an issue, a pull request, a review, a merge, a push.
- Ask before an action that changes the Host: the settings of cumin, its binary, its process.
- The question names the action and its target, with the number of the issue or of the pull request.
- An answer covers one action. Skip the question only for an action that the Maintainer allowed in this conversation.

## The report for a decision

Every skill that prepares a decision of a Maintainer reports it in this form. The Maintainer learns the form once and reads it on a phone. The skill says what its kind writes under each part.

### The five parts

Write the report in the language of the Maintainer. Keep these five headings, in this order:

```text
### What to decide
### What was checked
### Concerns
### Recommendation
### Options
```

| Part | Content |
|---|---|
| What to decide | The issue or the pull request with its meaning, and the question in one sentence |
| What was checked | The facts that the session checked on GitHub or in the code, one fact on each line |
| Concerns | What can go wrong, what differs from a source, and what the session did not read or could not check |
| Recommendation | One option of the list under "Options", by its letter, with the reason in one line |
| Options | Each way that the Maintainer can take, with a letter: A, B, C. Say what happens next for each one |

### The rules of the form

- The report has at most 30 lines. Link to a long text, and do not copy it.
- Each line under "What was checked" is a fact with its source: a command, a file and line, or an address.
- A guess of the session starts with `Guess:`. A guess stands only under "Concerns" or "Recommendation".
- Write "None" under a part that has no content. Keep the heading.
- Several decisions get one report each.
- A question before an action that GitHub records keeps its own form. It comes after the report.

## Commands

Read, without asking:

- `${CLAUDE_SKILL_DIR}/check-pull-request.sh <owner>/<repository> <number>`
- `gh pr view <number>`
- `gh pr diff <number>`
- `gh pr checks <number>`
- `gh issue view <number> --comments`
- `gh pr list --search <text>`

Recorded by GitHub, so ask first:

- `gh pr review <number> --approve`
- `gh pr review <number> --request-changes --body-file <file>`
- `gh run rerun <run id> --failed`

The script runs only `gh api` with the method GET. It reads the pull request (two times, to see a push during the reads), its reviews, its changed files, the rules of the base branch, the check runs and the commit statuses of the head commit, and `.cumin/config.toml`. It writes nothing on GitHub.
