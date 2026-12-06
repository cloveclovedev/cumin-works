---
name: watch
description: Watch for an issue that newly waits for a decision of the Maintainer, beside cumin. Use when the Maintainer asks the session to watch, to wait for the next plan, pull request, acceptance, or decision request, or to say when something new waits. A script reads the waiting issues of the Maintainer from GitHub at an interval in the background and reports only the new ones.
---

# Watch for an issue that waits for a person

An issue waits for a decision of the Maintainer when it holds one of the four labels `cumin/status/awaiting-*` and the Maintainer is its assignee. This skill starts one script that waits for a new waiting issue. At an interval, the script runs `list-waiting.sh --no-tree` of the skill `session-start`, which reads GitHub only. The session types no loop of its own, and it reads no file of the account that runs cumin.

## Steps

1. Start `${CLAUDE_SKILL_DIR}/wait-for-waiting.sh` in the background, with the background option of the shell tool. Start one script at a time. Do not replace it with a loop or with a read of GitHub typed in the chat.
2. Tell the Maintainer in one line only that the watch runs. Say nothing about entries that may be reported as new. Then go on with the other work of the session.
3. When the script ends, read its exit code with the table under "What the script says". Only the exit codes 0 and 3 mean that a new entry waits. Empty output never means "nothing waits".
4. After the exit code 0, start the script again as in step 1. Then report each printed entry, one at a time, in the order that the Maintainer names. Report each entry with the skill of its kind from "The skill of each kind", in the form of `report.md`: the five parts of "The report for a decision" of that skill.
5. After the exit code 124, read the message as the list under "What the script says" says. When the message names no failed read, start the script again as in step 1, and write no text to the Maintainer. When the message names failed reads, start the script again as in step 1, then tell the Maintainer.
6. After the exit code 3 or 4, start no new script until the Maintainer says to watch again. Then show the list of the skill `session-start` once, directly before you start the script as in step 1. The seen file may still hold an entry that left the list and waits again, and the script does not report such an entry.
7. Stop the watch when the Maintainer says so, or at the end of the session: stop the background script, and start no new one.

## What the script says

The script prints one line for each new entry, with a tab between the fields: the kind, the repository, the number of the issue, the title, the address.

| Exit code | Meaning | What the session does |
|---|---|---|
| 0 | At least one new entry is printed | Go on with step 4 |
| 2 | A wrong argument, or a seen file that the script cannot read | Say so, with the message. After a wrong argument, correct the argument, and start again once. After a seen file that the script cannot read, start no new script until the Maintainer says so |
| 3 | At least one new entry is printed, and the seen file cannot be written | Say the message. Report each entry as step 4 says, but start no new script until the Maintainer says so: the next script reports the same entries again. Then go on with step 6 |
| 4 | No entry is new, and the seen file cannot be written, so it is out of date | Show the list of the skill `session-start` once. Say that the watch stopped because the seen file cannot be written, with the message. Start no new script until the Maintainer says so. Then go on with step 6 |
| 124 | The time limit ended with no new entry. The message holds "time limit" | Go on with step 5 |
| 129, 130, 143 | The script was stopped from outside: HUP, INT, or TERM | After a stop of step 7, say nothing. Otherwise say that the watch stopped, with the exit code. Start no new script until the Maintainer says so |

- The script reads GitHub every 60 seconds. `--interval <seconds>` changes it.
- The default time limit is 28800 seconds (8 hours). `--timeout <seconds>` changes it. Every wait has a limit, so a script that hangs shows. The long limit keeps the restarts few.
- At the exit code 124, the message names the reads of GitHub that failed, with the last reason. Tell the Maintainer, because the watch saw nothing during that time.
- A message of the exit code 124 that names no failed read means that nothing new waits. After a time limit with no new entry and no failed read, the session starts the script again and writes no text to the Maintainer. After the call of the shell tool returns, write no text about the restart: no line and no summary. Go on with other work of the session only when there is some.
- A read that only the time limit of the script ends is no failed read. The script starts no read when less than one interval is left.
- The script skips a read that fails. Such a read reports nothing as new, and it keeps the seen file.
- The seen file holds the entries that wait and that the script reported. The script writes it after each good read. An entry that leaves the list and comes back is new again. An issue whose kind changes is a new entry.
- The script keeps one seen file for each repository, `${XDG_STATE_HOME:-~/.local/state}/cumin-maintainer/watch-seen/<owner>/<repository>`, and creates it. `--seen <path>` names another file.
- When the seen file does not exist, the call prints every entry that waits. Do not remove the seen file to see the list again. To see the waiting decisions of your account in this repository again, use the skill `session-start`.

## The skill of each kind

| Kind | What waits | Skill |
|---|---|---|
| `plan-review` | A plan of the Planner waits for the review | `plan-review` |
| `merge-decision` | A pull request waits for the merge decision | `merge-decision` |
| `decision` | A stopped issue waits for an answer | `decision-request` |
| `acceptance` | A requirement issue waits for the acceptance | `acceptance-leftovers`, also when the check lists no leftover: no row with `Fail`, no failed constraint, no proposed fix, and no item left after the requirement. No skill accepts: the Maintainer decides |

- The address of a `merge-decision` entry is the implementation issue, not the pull request. The skill `session-start` shows the pull request that closes the issue.
- An entry with another kind comes from a newer plugin. Report it as it is, and name no skill.
- The watch only reports. Each skill of the table asks its own questions before an action that GitHub records.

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

- `${CLAUDE_SKILL_DIR}/wait-for-waiting.sh`
- `${CLAUDE_SKILL_DIR}/wait-for-waiting.sh --timeout <seconds> --interval <seconds>`

The script reads GitHub only through `list-waiting.sh --no-tree` of the skill `session-start`, which runs only reads of `gh`. It writes one file, the seen file, which only this script reads. It reads no file of the account that runs cumin. This skill runs no command that GitHub records.
