# Template: pull request description

Written by: the Implementer.
Read by: the Reviewer and a Maintainer.

## Rules

- Title: use Conventional Commits, `<type>(<scope>): <description>`. Write the description as an order: "add ...", not "added ...".
- Write `Closes #<implementation issue>` so that the merge closes the issue.
- When the issue names requirement IDs, write them on a line `Requirements:` under `Closes`, so that a reader goes from the pull request to the requirements. Leave the line out when the issue names none.
- Keep the description within 40 lines, folded blocks excluded. A Maintainer reads it on a phone and decides from "What" with its diagram, "Design", and the table under "How it was checked".
- Under "Where this fits", copy the section of the issue as it is: the image and the sentence that names the box or the arrow. Rewrite it only when the implementation moved the change to another place. To change the image, add a new SVG `issue-<issue number>/<name>.svg` on the branch `cumin/diagrams`, as your role says, and show it at its commit; never commit such a diagram on the branch of this pull request. When this pull request changed a diagram of the design documents, show that SVG at the commit of this branch. The heading is the same in the issue and in the pull request on purpose. The address of a new image follows rule 13 (diagrams as images) of the writing rules: `https://raw.githubusercontent.com/<owner>/<repo>/<commit>/<path>.svg` on a public repository, `../blob/<commit>/<path>.svg?raw=true` on a private repository.
- Under "What", give the same information that the diff of a design note gives: how it worked before, what this pull request changes, and the approach. Write it as "Before" and "After", each one to three lines. An identifier never stands alone; add its meaning.
- When the change alters a flow, a state, or a structure, show one diagram with the before on the left and the after on the right, above "Before" and "After". Color what changes in the after. Add it as a new SVG `issue-<issue number>/before-after.svg` on the branch `cumin/diagrams`, as your role says. Decide by the behavior, not by the size of the diff: a new or changed branch, step, state, or part needs the diagram, even when the diff is one line or the file is new. Write `No diagram: <reason in a few words>` in its place only when a drawing of the behavior stays the same, for example a rename, a change of text, or a fix of a path.
- Under "Design", list every choice between two or more ways that would work, one bullet for each choice. A Maintainer reads this section to check that each choice follows the policy of the project.
  - A choice that the issue made: name the choice and what was chosen, and end with `(the issue decides)`.
  - A choice that you made: name the ways, the one you chose, and why, and end with `(this pull request)`.
  - A choice that a review changed: name what it was before, what it is now, and why, and end with `(changed after review round <n>)`.
  - When the change holds no such choice, write `None: <reason in a few words>`.
- When a choice is easier to see as a picture, for example two ways that send data along different paths, show one diagram under "Design" with the ways side by side and the chosen one in color. Add it as `issue-<issue number>/design.svg` on `cumin/diagrams`, in the same way. At most one diagram under "Design".
- Under "How it was checked", write one row for each thing that changed: what it is, how you checked it, and the result. Put the command output in a `<details>` block. Do not only say that the tests pass.
- Update the description when you push more commits, review fixes included, so that it still describes the whole change: "What", its diagram, "Design", and "How it was checked".
- Under "Follow-up", write only work that you noticed yourself and that is outside the scope of the issue. Write a bulleted list, with one bullet for each item; start each item with `- `, at the start of the line. cumin reads one item for each such line, with the lines under it. Write no heading and no `---` line inside "Follow-up": cumin stops at a line that is only `---`, and at a line that starts with `## `. cumin copies this section to the requirement issue after the merge. Do not create issues.
- End the description with a line `---` after "Follow-up", with an empty line before it, as the template shows. cumin copies "Follow-up" up to that line. Write nothing below "Follow-up" except the follow-up text; a signature that your CLI adds belongs after the line.
- If someone must do something after the merge, write it under "Follow-up", and nowhere else. cumin reads only "Follow-up". Text under "Notes for the reviewer" is lost after the merge.

## Template

```markdown
## Where this fits
<!-- Copied from the issue: the image and one sentence that names the colored box or arrow. A changed image: a new SVG on cumin/diagrams, or a changed design-document SVG at the commit of this branch. -->

## What
<!-- One or two sentences, written as an order: "Add ...". Then the before-and-after diagram, or "No diagram: <reason>". Then "Before" and "After", one to three lines each: how it worked, what changes, and the approach. -->
![before and after: ...](<address of issue-<issue number>/before-after.svg>)

Before: ...
After: ...

## Design
<!-- Every choice between two or more ways that would work: who made it, the ways, the choice, and why. Or "None: <reason>". -->
- ...: ... (the issue decides)
- ...: A or B. A, because ... (this pull request)

## Why
<!-- The problem, and why you chose this approach. Known limits of this approach. "Requirements:" only when the issue names requirement IDs. -->
Closes #<implementation issue>
Requirements: `CWK-<AREA>-<number>`

## Acceptance criteria
<!-- Copy from the issue. Mark each criterion, and say where it is covered. -->
- [x] ... — `path/to/test`

## How it was checked
<!-- One row for each thing that changed. The command output goes into a folded block below the table. -->
| What changed | How it was checked | Result |
|---|---|---|
| ... | ... | ... |

<details><summary>Commands and output</summary>

```
$ go test -race ./...
```
</details>

## Notes for the reviewer
<!-- Where to start reading. Decisions that you are not sure about. Risk, and how to revert. Or "None". -->

## Documentation
<!-- Files that you updated. Or "No documentation change is needed." -->

## Follow-up
<!-- Work outside the scope of the issue that you noticed: one `- ` bullet for each item, with the reason. Write no heading here. Or "None". Do not copy review comments here. -->

---
```

## Example

The example is of a public repository: `![...](https://raw.githubusercontent.com/<owner>/<repo>/<commit>/<path>.svg)`. On a private repository, the image is `![...](../blob/<commit>/<path>.svg?raw=true)`.

````markdown
## Where this fits
![the verification of the pull request after done](https://raw.githubusercontent.com/<owner>/<repo>/<commit>/docs/ja/designs/poll-verify.svg)

The failure branches of the verification of the pull request after `done` (diagram changed by this pull request).

## What
Hand the issue back to a Maintainer when the verification of the pull request (open, author, head pushed) fails after `done`.

![before and after: a failed verification that only logged, and the new stop with a comment, a label, and a notification in red](https://raw.githubusercontent.com/<owner>/<repo>/<commit>/issue-141/before-after.svg)

Before: a failed verification was logged; the issue kept `cumin/status/implementing` with nothing on GitHub to say why.
After: cumin posts one comment in a fixed shape (`templates/stop-note.md`), sets `cumin/status/awaiting-decision`, and sends one notification that names the failed check.

## Design
- Where the stop goes: the label `cumin/status/awaiting-decision` (the issue decides)
- Who writes the comment: a template of cumin or the agent. A template of cumin, so that its shape stays a contract (this pull request)

## Why
A stopped issue was invisible to a Maintainer. The same sentence goes into the comment and the notification, so a Maintainer reads the same words in both places.
Closes #141
Requirements: `CWK-IMPL-007`

## Acceptance criteria
- [x] Each check gives its own reason, the same in the comment and in the notification — `VerificationReason`, `TestVerificationReason_OneSentenceForEachCheck`
- [x] One comment, the label, exactly one notification — 3 tests in `internal/workflow/service_test.go`
- [x] The template reaches no agent — `TestTemplatesOfCumin_ReachNoAgent`

## How it was checked
| What changed | How it was checked | Result |
|---|---|---|
| The stop after a failed verification | 3 tests with the fake GitHub, a fake CLI, a fake webhook | pass, one comment, one notification each |
| The comment follows `stop-note.md` | `TestStopNote_FollowsTheTemplate` | pass |
| The diagram `poll-verify.puml` and its SVG | `scripts/render-diagrams.sh`, then `git status` | no diff |

<details><summary>Commands and output</summary>

```
$ go build ./... && go vet ./... && gofmt -l .
$ go test -race -count=1 ./...
ok  (every package)
```
</details>

## Notes for the reviewer
- Start at `stopForMaintainer` in `internal/workflow/stop.go`. Revert: the path only logged before.

## Documentation
- `designs/poll.md` (the way back to a Maintainer), `designs/poll-verify.puml` and its SVG, `designs/code-layout.md`, `templates/stop-note.md` (new).

## Follow-up
- The retry after an abnormal end is the next issue; it calls the same step with `Retried: once`.

---
````
