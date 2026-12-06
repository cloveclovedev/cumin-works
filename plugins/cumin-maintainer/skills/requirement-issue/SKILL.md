---
name: requirement-issue
description: Write a requirement issue with the Maintainer, open it, and add the ready label. Use when a Maintainer tells the session what they want cumin to build. When the need changes a requirement of the repository, the session first opens a pull request that changes the requirement documents, with the content that the Maintainer decides. The session drafts every section of the requirement issue template, checks the draft against the requirement sizing criteria of the plugin, looks for an open issue with the same content, proposes the blocked-by issues, the milestone, and the assignee, opens the issue with cumin/type/requirement after one answer, and adds cumin/status/ready only after its own question, and only after every pull request of the documents is merged.
---

# Write a requirement issue

A requirement issue decides what cumin builds. The Planner of cumin reads it and plans the work. This skill turns the need of the Maintainer into a requirement issue in the form of the requirement issue template of cumin. Then it adds `cumin/status/ready` on the word of the Maintainer, so that cumin starts the Planner.

The skill reads GitHub, the clone of the current repository, and the files of this plugin only. It changes the requirement documents before it drafts the issue, when the need changes a requirement. It checks the draft before it opens the issue: the size, the same content, and the proposals.

## Steps

1. Take the need from the conversation: what the Maintainer wants, and why. Ask only for a part that the conversation does not hold. Read the issues, the pull requests, and the files of the clone that the need names.
2. Find the requirement documents of the repository, as "The requirement documents" says. When the need changes a requirement, open the pull request of the documents before the draft of the issue, one for each topic. Otherwise, say why, and go to the next step.
3. Read the template with `cat ${CLAUDE_SKILL_DIR}/templates/requirement-issue.md`. Follow its rules.
4. Draft the title and every section of the template, as the table under "The draft" says. Write in English.
5. Check the size of the draft, as "The size" says. When the draft is over the criteria, show the draft with the proposed split, and open no issue before the Maintainer decides.
6. Look for an open issue with the same content, as "The same content" says.
7. Prepare the proposals for the blocked-by issues, the milestone, and the assignee, as "The proposals" says.
8. Show the draft: the title, the body, the label `cumin/type/requirement`, and the proposals. Ask one question: open the issue with this text, this label, and the proposals that the Maintainer took? Change the draft as the Maintainer says, and show it again.
9. After a yes, write the body to a temporary file outside the repository. Open the issue with `gh issue create`, as listed under "Commands". Add an option only for a proposal that the Maintainer took. Report the link of the new issue.
10. Ask the Maintainer to check the content of the new issue on GitHub. Then follow "The ready label": read the state of each pull request of the documents first.
11. After a yes, add the label with `gh issue edit`, as listed under "Commands". Report the result.
12. End with the state: the issue with its meaning, its labels, each pull request of the documents with its state, and what cumin does next.

## The requirement documents

The requirement documents are the source of truth for the Planner. When the need changes a requirement, the documents change first. Otherwise the issue asks for work that the documents do not hold.

- Find the requirement documents in the clone: the instructions of the repository (`CLAUDE.md`, `AGENTS.md`) and its document index name them.
- When the repository has no requirement documents, say so, and go to the draft.
- When the need changes no requirement, say so with the requirements that the session read, and go to the draft.
- When the need changes a requirement, follow these steps before the draft of the issue:
  1. Before you write, check the clone with `git status --short`. When it shows a change, say so, and ask the Maintainer first.
  2. Read the default branch with `gh repo view --json defaultBranchRef`. Update it with `git fetch origin`, and start the branch from it with `git switch -c <branch> origin/<default branch>`. Ask before each of the two actions.
  3. Write the change on that branch, as the rules of the repository say. Show the changed text to the Maintainer.
  4. Ask the Maintainer to decide the content. Change it as the Maintainer says, and show it again. Commit nothing before the Maintainer agrees to the content.
  5. An uncommitted edit is a proposal. When the Maintainer rejects the change, ask before you restore the changed files with `git restore <files>`, and say so. Name each new file of the change, and leave its removal to the Maintainer.
  6. Keep one topic in one pull request. When the change holds two topics, propose one pull request for each topic, and repeat these steps for each one.
  7. After the agreement, ask before each action, in this order: the commit, the push, the pull request. Use the commands under "Commands". One answer allows one action.
  8. Write the commit message and the body of the pull request as the instructions of the repository and its pull request template say. Write the body to a temporary file outside the repository. Report the link of each pull request.
- Note the IDs of the changed requirements. When the requirements have no ID, note no ID.
- The draft of the issue names each pull request of the documents and the IDs:
  - Under "Constraints", write one line for each pull request: the link to the pull request, and the IDs of the changed requirements.
  - Under "Requirements", start a rule that a changed requirement holds with its ID.
  - When the requirements have no ID, write only the links, and name no ID.

## The draft

The draft holds the six sections of the template, with their headings and in their order.

| Section | What this skill writes |
|---|---|
| Goal | The goal of the Maintainer, in one or two sentences |
| Why | The problem today, and who has the problem |
| Requirements | One rule on each line, as a task list item. Each rule is true or false for the result |
| Out of scope | The things that the Planner must not include |
| Constraints | Technology, compatibility, deadlines, and documents to follow, with links |
| Open questions | The things that the Maintainer has not decided |

- Write "None" under a section that has no content. Keep the heading.
- Remove every comment `<!-- ... -->` of the template.
- Write what the Maintainer wants, not how to build it, unless the method is a constraint.
- Keep one goal in one requirement issue.

## The size

The plugin holds the requirement issue sizing criteria of cumin in the directory of this skill. A repository cannot change them.

- Read the criteria with `cat ${CLAUDE_SKILL_DIR}/requirement-issue-sizing.md`. Read the criteria only from this copy. Read no file of the clone and no file on GitHub for them.
- Check the draft against each criterion. Note the answer of each criterion, "yes" or "no", with the reason in one line.
- When the answer to one of the criteria 1 to 7 is "no", the draft is over the criteria. Show the draft, and propose a split under it: one goal and one title for each part, the requirements of the draft that each part takes, and the criterion that asks for the split. Keep to criterion 8 (stop a split that goes too far).
- Open no issue before the Maintainer decides the split. When the Maintainer takes the split, draft each part from the step that drafts the title and every section, one issue at a time.
- When the Maintainer keeps the draft whole, say the criteria that it is over. The Planner returns `blocked` for a requirement issue over the limit of criterion 4.

## The same content

An open issue with the same content costs the work twice. Look for one before the issue exists.

- Search the open issues with `gh issue list --search <text> --state open --limit 100`. Search with the main words of the goal, then with the main words of each requirement.
- Show each issue that the search found with its meaning: the number, the title, and how its content overlaps with the draft in one line.
- When an issue has the same content, propose to open no new issue, or to change the draft. Ask the Maintainer before the next step.
- When the search found nothing, say so with the words that the session searched.
- When a list of `gh issue list` holds 100 issues, the list can miss an issue. Say so, and search again with narrower words.

## The proposals

The session proposes the blocked-by issues, the milestone, and the assignee. The Maintainer decides each one.

| Proposal | What this skill proposes | Read with |
|---|---|---|
| Blocked by | The open requirement issues whose result the draft needs, each with its meaning and the reason in one line | `gh issue list --label cumin/type/requirement --state open --limit 100` |
| Milestone | One open milestone that fits the goal, or none | `gh api --paginate repos/{owner}/{repo}/milestones` |
| Assignee | The account of the session, `@me`, or a login that the Maintainer names | `gh api --paginate repos/{owner}/{repo}/assignees` |

- Write "None" for a proposal that has no content. Say the reason in one line.
- Keep to criterion 6 (few blocked-by issues). Propose at most three blocked-by issues.
- Show each proposal as a proposal. The answer to the question that shows the draft decides each one.
- A proposal that the Maintainer took becomes an option of `gh issue create`: `--blocked-by <numbers>`, `--milestone <name>`, `--assignee <login>`.

## The ready label

`cumin/status/ready` starts the Planner of cumin. The session adds the label only after the Maintainer has checked the content of the issue and says so.

- When the issue links to pull requests of the requirement documents, read the state of each one with `gh pr view <number> --json state,mergedAt` before the question. The Planner reads the requirement documents on the default branch.
- Ask the question only when the state of every linked pull request is `MERGED`. While one of them is open, say that the issue waits for the merge of that pull request, and ask nothing. Read every state again when the Maintainer says that the pull requests are merged.
- When one of them is closed without the merge, say so. Ask the Maintainer how to go on, and ask nothing about the label.
- Ask this question on its own, after the issue is open: "You checked the content of the issue: add `cumin/status/ready` to it now?" Name the number and the meaning of the issue.
- No earlier answer covers this label. The answers to the question at the start of the skill `session-start` cover only the plan of a requirement issue, never a new requirement issue. The answer that opened the issue covers only the issue.
- When the Maintainer wants a change first, show the changed title or body. Write a changed body to a temporary file outside the repository. Change the issue with `gh issue edit` only after a question. Then ask about the label again.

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

## Commands

Read, without asking:

- `cat ${CLAUDE_SKILL_DIR}/templates/requirement-issue.md`
- `cat ${CLAUDE_SKILL_DIR}/requirement-issue-sizing.md`
- `gh issue view <number>`
- `gh issue list --search <text> --state open --limit 100`
- `gh issue list --label cumin/type/requirement --state open --limit 100`
- `gh api --paginate repos/{owner}/{repo}/milestones`
- `gh api --paginate repos/{owner}/{repo}/assignees`
- `gh pr view <number>`
- `gh pr view <number> --json state,mergedAt`
- `gh repo view --json defaultBranchRef`
- `git status --short`

Recorded by GitHub, so ask first:

- `git fetch origin`
- `git switch -c <branch> origin/<default branch>`
- `git restore <files>`
- `git add <files>` and `git commit -m <message>`, for the one action of the commit
- `git push -u origin <branch>`
- `gh pr create --title <title> --body-file <file>`
- `gh issue create --title <title> --label cumin/type/requirement --body-file <file>`, with an option for each proposal that the Maintainer took: `--blocked-by <numbers>`, `--milestone <name>`, `--assignee <login>`
- `gh issue edit <number> --title <title>`
- `gh issue edit <number> --body-file <file>`
- `gh issue edit <number> --add-label cumin/status/ready`

The session runs these commands in the clone of the current repository. The new issue and the pull request go to the repository of that clone. `gh` fills `{owner}` and `{repo}` from that repository. Each file of a body is a temporary file outside the repository.
