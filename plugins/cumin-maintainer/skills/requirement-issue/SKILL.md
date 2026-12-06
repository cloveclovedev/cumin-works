---
name: requirement-issue
description: Write a requirement issue with the Maintainer, open it, and add the ready label. Use when a Maintainer tells the session what they want cumin to build. The session drafts every section of the requirement issue template, shows the draft, opens the issue with cumin/type/requirement after one answer, and adds cumin/status/ready only after its own question.
---

# Write a requirement issue

A requirement issue decides what cumin builds. The Planner of cumin reads it and plans the work. This skill turns the need of the Maintainer into a requirement issue in the form of the requirement issue template of cumin. Then it adds `cumin/status/ready` on the word of the Maintainer, so that cumin starts the Planner.

The skill reads GitHub, the clone of the current repository, and the files of this plugin only.

## Steps

1. Take the need from the conversation: what the Maintainer wants, and why. Ask only for a part that the conversation does not hold. Read the issues, the pull requests, and the files of the clone that the need names.
2. Read the template with `cat ${CLAUDE_SKILL_DIR}/templates/requirement-issue.md`. Follow its rules.
3. Draft the title and every section of the template, as the table under "The draft" says. Write in English.
4. Show the draft: the title, the body, and the label `cumin/type/requirement`. Ask one question: open the issue with this text and this label? Change the draft as the Maintainer says, and show it again.
5. After a yes, write the body to a temporary file outside the repository. Open the issue with `gh issue create`, as listed under "Commands". Report the link of the new issue.
6. Ask the Maintainer to check the content of the new issue on GitHub. Then ask the question under "The ready label".
7. After a yes, add the label with `gh issue edit`, as listed under "Commands". Report the result.
8. End with the state: the issue with its meaning, its labels, and what cumin does next.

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

## The ready label

`cumin/status/ready` starts the Planner of cumin. The session adds the label only after the Maintainer has checked the content of the issue and says so.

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
- `gh issue view <number>`
- `gh pr view <number>`

Recorded by GitHub, so ask first:

- `gh issue create --title <title> --label cumin/type/requirement --body-file <file>`
- `gh issue edit <number> --title <title>`
- `gh issue edit <number> --body-file <file>`
- `gh issue edit <number> --add-label cumin/status/ready`

The session runs these commands in the clone of the current repository. The new issue goes to the repository of that clone. Each file of a body is a temporary file outside the repository.
