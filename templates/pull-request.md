# Template: pull request description

Written by: the Implementer.
Read by: the Reviewer and a Maintainer.

## Rules

- Title: use Conventional Commits, `<type>(<scope>): <description>`. Write the description as an order: "add ...", not "added ...".
- Write `Closes #<implementation issue>` so that the merge closes the issue.
- Keep the description within 40 lines, folded blocks excluded. A Maintainer reads it on a phone and decides from "What", the diagram, "Design", and the table under "How it was checked".
- Under "Where this fits", copy the section of the issue as it is: the image and the sentence that names the box or the arrow. Rewrite it only when the implementation moved the change to another place. To change the image, add a new SVG `issue-<issue number>/<name>.svg` on the branch `cumin/diagrams`, as your role says, and show it at its commit; never commit such a diagram on the branch of this pull request. When this pull request changed a diagram of the design documents, show that SVG at the commit of this branch. The heading is the same in the issue and in the pull request on purpose. The address of a new image follows rule 13 (diagrams as images) of the writing rules: `https://raw.githubusercontent.com/<owner>/<repo>/<commit>/<path>.svg` on a public repository, `../blob/<commit>/<path>.svg?raw=true` on a private repository.
- Under "What", give the same information that the diff of a design note gives: how it worked before, what this pull request changes, and the approach. Write it as "Before" and "After", each one to three lines. An identifier never stands alone; add its meaning.
- Under "How it was checked", write one row for each thing that changed: what it is, how you checked it, and the result. Put the command output in a `<details>` block. Do not only say that the tests pass.
- Update the description when you push more commits, so that it still describes the whole change.
- Under "Follow-up", write only work that you noticed yourself and that is outside the scope of the issue. Write a bulleted list, with one bullet for each item; start each item with `- `, at the start of the line. cumin reads one item for each such line, with the lines under it. Write no heading and no `---` line inside "Follow-up": cumin stops at a line that is only `---`, and at a line that starts with `## `. cumin copies this section to the requirement issue after the merge. Do not create issues.
- End the description with a line `---` after "Follow-up", with an empty line before it, as the template shows. cumin copies "Follow-up" up to that line. Write nothing below "Follow-up" except the follow-up text; a signature that your CLI adds belongs after the line.
- If someone must do something after the merge, write it under "Follow-up", and nowhere else. cumin reads only "Follow-up". Text under "Notes for the reviewer" is lost after the merge.

## Template

```markdown
## Where this fits
<!-- Copied from the issue: the image and one sentence that names the colored box or arrow. A changed image: a new SVG on cumin/diagrams, or a changed design-document SVG at the commit of this branch. -->

## What
<!-- One or two sentences, written as an order: "Add ...". Then "Before" and "After", one to three lines each: how it worked, what changes, and the approach. -->
Before: ...
After: ...

## Why
<!-- The problem, and why you chose this approach. Known limits of this approach. -->
Closes #<implementation issue>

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

Before: a failed verification was logged; the issue kept `cumin/status/implementing` with nothing on GitHub to say why.
After: cumin posts one comment in a fixed shape (`templates/stop-note.md`), sets `cumin/status/awaiting-decision`, and sends one notification that names the failed check. The comment is a template of cumin, not of an agent, so that its shape stays a contract.

## Why
A stopped issue was invisible to a Maintainer. The same sentence goes into the comment and the notification, so a Maintainer reads the same words in both places.
Closes #141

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
