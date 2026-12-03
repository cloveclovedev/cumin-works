---
name: plan-review
description: Review a plan of the Planner of cumin before the Maintainer adds `cumin/status/ready`. Use when a requirement issue waits for the plan review. Checks the rules of the requirement, the assumptions, the Owner tasks, the risk labels, the order, the time limit of an agent run, and the rows of the requirement documents. Drafts the instruction to the Planner when the plan should change.
---

# Review a plan before `ready`

The Planner of cumin splits a requirement issue into sub-issues, and writes one comment `## Plan for approval` on it. The requirement issue then has the label `cumin/status/awaiting-plan-review` (waits for a Maintainer). This skill checks the plan in seven fixed checks, so that no check depends on habit. When the plan itself should change, the skill drafts the instruction to the Planner. The Maintainer approves the plan: the label `cumin/status/ready` on a sub-issue starts the work.

## Steps

1. Read the requirement issue, its newest comment that starts with `## Plan for approval`, and every sub-issue with its labels and its "blocked by". When the issue has no such comment, say so and stop. The author of the comment is the Planner App of the repository. When the author is another account, say so, and ask the Maintainer before the next step.
2. Check each rule under "Requirements" of the requirement issue. Find the rule under "Requirement coverage" of the plan, then read the sub-issues that the plan names for it. The rule is covered when their acceptance criteria, taken together, make the rule true. Note each rule under "Requirements" that no sub-issue meets: a rule that the list lacks, and a rule that the list names but no criterion meets.
3. Check each item under "Assumptions" of the plan. Compare it with the requirement issue, the answers of the Maintainer in its comments, and the documents of the repository. Sort it: agrees, contradicts a source, or decides a thing that only the Maintainer can decide.
4. Check each Owner task: a sub-issue with the label `cumin/type/owner-task` (the Maintainer does it by hand). Say what the Maintainer must do, why the Implementer cannot do it, and which issues wait for it through "blocked by". cumin never starts an Owner task. Note an Owner task that "Please check" of the plan does not name.
5. Check each risk label against the risk criteria of the repository. Find the criteria as "The risk criteria" below says. Every sub-issue has exactly one `risk/*` label. Note a label that is lower than the criteria ask for, with the row of the criteria. When two rows fit, the higher risk applies.
6. Check the order of the sub-issues, as "The check of the order" says.
7. Check each acceptance criterion against the time limit of an agent run. Read the limit as "The time limit" below says. For each criterion and each command under "How to verify", estimate how long the check takes: a repeated test run, a wait, a live run. Note a criterion whose check does not fit in one run together with the work itself. Note also a criterion that no command of an agent run can check. When no estimate is possible, say so; do not guess.
8. Check the rows of the requirement documents that the plan touches. The instructions of the repository and its document index name the requirement documents. For each sub-issue, open the documents under "Related documents" and "Where this fits", and find the rows on the behavior that the issue changes. Note an issue whose behavior differs from a row, and an issue that needs a new row or a changed row. Such a change is requirement content: the Maintainer decides it, and an Owner task or a pull request by hand carries it. Say "no requirement change is needed" only after this step read the rows.
9. Draft the instruction to the Planner when a check found that the plan itself should change, as "The instruction to the Planner" says.
10. Report in the form under "The report for a decision", with the content under "The report".
11. Correct the text of a sub-issue when a check found an error in it, as "A correction of a sub-issue" says.
12. Add `cumin/status/ready` as "The label `cumin/status/ready`" says. End with the state: which sub-issues have the label now, and which lines under "Concerns" wait for the Maintainer.

## The check of the order

The order is the "blocked by" of each sub-issue: cumin starts a sub-issue only after the issues that block it are closed. Read the "blocked by" of every sub-issue, then note each of the three cases:

| Case | What the session notes |
|---|---|
| A missing "blocked by" | A sub-issue that needs the work of another sub-issue, with no "blocked by" on it: for example, it changes a file or uses a function that the other one adds. Name the two issues and what is needed |
| A circle | Sub-issues that block each other, directly or through other issues. No issue of the circle can start. Name every issue of the circle |
| An unneeded "blocked by" | A "blocked by" that the work does not need. The sub-issue waits for nothing. Name the two issues, and say why the work does not need the other one |

- The need comes from the text of the sub-issues: the scope, the pointers, and the acceptance criteria. When the text does not show the need, say so under "Concerns"; do not guess.
- A change of the order is a change of the plan itself. It goes into the instruction to the Planner.

## The risk criteria

cumin gives the Planner and the Reviewer one file of risk criteria. The session reads the same file. The first file that exists applies, and it replaces the later ones as a whole:

1. `.cumin/risk-criteria.md` on the default branch of the repository.
2. `risk-criteria.md` in the directory of the Host settings file of cumin.
3. The built-in criteria of cumin: `disciplines/software-engineering/risk-criteria.md` in the checkout of cumin.

- Read the first file from the default branch, not from the checkout of the session: another branch can hold another text.
- When the session can read none of the three, ask the Maintainer for the criteria. The session does not check a risk label from memory.

## The time limit

- The limit is the key `roles.<role>.time_limit` of the Host settings file of cumin. Two roles run the checks of an implementation issue: `implementer` does the work, and `reviewer` runs the checks again. Read the limit of both roles, and compare each criterion with the lower one.
- The Host settings file is `~/.config/cumin/config.toml`, or the file that the Maintainer gives to `cumin run --config <path>`.
- When the file does not hold the key, the default of cumin applies. Read the default in the row of the key in `docs/ja/development/configuration.md` of the checkout of cumin.
- When the session can read neither the file nor the default, ask the Maintainer for the limit. This skill holds no value of the limit, and the session does not take one from memory.
- Read only the lines of the key. The session does not print the other lines of the settings file.

## The report

The form is under "The report for a decision". This skill writes under each part:

| Part | What this skill writes |
|---|---|
| What to decide | The requirement issue with its meaning. The question: which sub-issues get `cumin/status/ready` now |
| What was checked | The parts under "What was checked" below, in their order |
| Concerns | For each item of a sub-issue under "What was checked", what the Maintainer decides, in one line. That line also covers the finding of the order and the correction of the same sub-issues. Then only what concerns no listed sub-issue: each rule under "Requirements" of the requirement issue that no sub-issue meets, and each assumption that contradicts a source, or that only the Maintainer can decide. The most important one first |
| Recommendation | One of the options, with the reason in one line. Name the sub-issues that wait, with the reason. For the sub-issues that can get the label now, refer to the line for the rest under "What was checked" |
| Options | For example: A: add the label to the named sub-issues. B: correct the named sub-issues first. C: send the draft of the instruction to the Planner, then ask the Planner to plan again. C excludes A and B: see "The instruction to the Planner" |

The whole report keeps to the limit of 30 lines. The plan is already in the comment `## Plan for approval`, so the report links to that comment and does not copy the plan. When the items do not fit, group the findings of one kind in one item, and name the issues of the group. Do not drop a finding to fit the limit.

### What was checked

Write these parts, in this order:

1. The approach of the plan, in one or two sentences: how the work is split and ordered, and its main design choice. The source is the comment `## Plan for approval`. Write no list of issue numbers.
2. Each sub-issue with a finding, one item each: the issue with its meaning, and the finding with its source. Sub-issues that form one finding, such as a circle, share one item. The kinds of finding are in the table below.
3. One line for the rest: the numbers of the sub-issues with no finding, with a link to the comment `## Plan for approval`.
4. One line that names the checks of steps 2 to 8 that found nothing.

| Kind of finding | What the item says | Source |
|---|---|---|
| Rules | The rule of the requirement that the issue should meet and does not | The requirement issue |
| Owner task | What the Maintainer must do, and which issues wait | The labels of the sub-issue |
| Risk | The label, and the row of the criteria that asks for another label | The risk criteria |
| Blocked by | The case of the check of the order, and the other issues | The "blocked by" of the sub-issues |
| Time limit | The criterion that is too long, with the estimate and the limit | The time limit |
| Requirement rows | The row that the issue touches, and the difference | The rows that step 8 read |

Every sub-issue with the label `cumin/type/owner-task` gets an item, also an Owner task that the plan names under "Please check": the Maintainer must learn which issues wait for a task by hand.

## A correction of a sub-issue

- A correction changes the text of one sub-issue so that the text says what the plan means: an acceptance criterion that can be true or false, a command under "How to verify", a pointer, a link, a criterion that is too long for one run.
- A new issue, a removed issue, a different split, or a changed order is a change of the plan itself. The session does not make it. "The instruction to the Planner" says which change goes to the Planner and which one the Maintainer makes by hand.
- A correction that changes what the requirement asks for is requirement content. The session proposes it and waits for the answer.
- Show the change first: save the body of the issue to a file, write the new body to a second file, and show the difference of the two files. Then ask, as the rules of the session say. Change the issue only after the answer.
- Write the new body from the saved body. When the saved body is empty, stop: the read failed.
- After the change, read the issue again, and say what changed: the issue, the section, the old text, and the new text.
- The session does not change the body of the requirement issue, and does not change the comment of the Planner.
- A `risk/*` label that the Maintainer wants to change is one more recorded action: show the old label and the new one, then ask.

## The instruction to the Planner

- The session drafts the instruction when a check found that the plan itself should change. The draft holds only the changes that the Planner carries out:

| Change | Who makes it |
|---|---|
| A new issue, for example for a rule that no sub-issue meets | The Planner, through the draft |
| A new "blocked by", for a missing "blocked by" | The Planner, through the draft |
| A removed issue, a split of an issue, or a removed "blocked by" (an unneeded one, or one that breaks a circle) | The Maintainer, by hand. On a new run, the Planner keeps the existing sub-issues and creates only the missing ones (`roles/planner.md`, "When you run again") |

- Name each change by hand under "Recommendation", with the issues and the reason. The session does not make it.
- The draft is an English comment for the requirement issue. It follows the writing rules of the repository for text on GitHub.
- The draft starts with one line that asks the Planner to change the plan. Then it has one list item for each change: the change, with the issue number and its meaning, and the reason in one line with its source. The source is a rule of the requirement issue, a sub-issue, or a row of the criteria.
- The draft names only changes of the plan. A correction of the text of a sub-issue goes through "A correction of a sub-issue".
- Write the draft to a temporary file outside the repository. Show the draft after the report, before any question.
- Ask before the comment, as the rules of the session say: `gh issue comment <number> --body-file <file>` on the requirement issue. After the comment, read the issue again with `gh issue view <number> --comments`, and say the address of the comment.
- The Planner reads only the comments of the Issue Owner of the requirement issue (`roles/planner.md`, "What you read"). When the account of the session is not the Issue Owner, offer neither the comment nor the label. Show the draft, and say that the Issue Owner posts it.
- After the comment, ask again before `gh issue edit <number> --add-label cumin/status/ready` on the requirement issue. This label asks the Planner to plan again. It is a second action, and the answer for the comment does not cover it.
- Option C excludes the corrections and the labels of the sub-issues. After the Maintainer chooses C, the session corrects no sub-issue and adds no label to a sub-issue: a label on a sub-issue moves the requirement issue to `cumin/status/implementing` while the Planner plans again. The label on the requirement issue is the last action of the session.

## The label `cumin/status/ready`

- The session adds the label in one of two cases only: the Maintainer says so for the named issues after the report, or the Maintainer allowed it in this conversation for a plan that the session read. In the second case, the session adds the label only when the report holds no line under "Concerns" and no item under "What was checked" for that issue.
- The label goes on a sub-issue. On the requirement issue, it asks the Planner to read the requirement again: the session adds it there only after the comment of the instruction to the Planner, as "The instruction to the Planner" says.
- An Owner task gets no label from the session. The Maintainer does the task and closes the issue.
- Add the label to one issue at a time, and say each issue with its meaning.
- The Maintainer may approve a part of the sub-issues. Name the ones that stay without the label in the final state.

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

- `gh issue view <number> --comments`
- `gh issue view <number> --json number,title,body,labels,state`
- `gh api repos/{owner}/{repo}/issues/<number>/sub_issues`
- `gh api repos/{owner}/{repo}/issues/<number>/dependencies/blocked_by`
- `gh api repos/{owner}/{repo}/contents/.cumin/risk-criteria.md -H "Accept: application/vnd.github.raw"`
- `grep -n -E '^\[roles\.|time_limit' <Host settings file>`
- `gh issue view <number> --json body --jq .body > <file>`
- `diff -u <file of the old body> <file of the new body>`

Recorded by GitHub, so ask first:

- `gh issue comment <number> --body-file <file>`
- `gh issue edit <number> --body-file <file>`
- `gh issue edit <number> --add-label cumin/status/ready`
- `gh issue edit <number> --remove-label <old risk label> --add-label <new risk label>`

The session runs these commands in the repository of the requirement issue. `gh` fills `{owner}` and `{repo}` from that repository. The two files of a correction and the file of the draft are temporary files outside the repository.
