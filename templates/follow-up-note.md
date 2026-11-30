# Template: follow-up note

Written by: cumin, without an agent, as one comment on the requirement issue.
Read by: a Maintainer, when the Maintainer accepts the requirement.

cumin writes this comment after a pull request of an implementation issue is merged. The comment collects the work that is left, so that it is not lost in the pull request.

## Rules

- Write the comment for every merged pull request. If there is no item to list, write the form "Nothing is left" below.
- Write at most one comment for each pull request. End the comment with the hidden marker line, which names the implementation issue, the pull request, and every pull request of the issue that needs a note. cumin finds its notes by the marker after a restart.
- Give each item the ID `F<pull request>-<n>`. Count `<n>` from 1 through the whole note: first the items of "Follow-up", then the suggestions, then the pre-existing problems.
- Copy each item of "Follow-up" from the pull request description as it is, under a heading with its ID. Do not change the text. A line that starts with `- ` starts an item, and every other line belongs to the item above. Text before the first such line is one item.
- List each suggestion that is not fixed, with a link. A suggestion is a thread whose first comment is a `(non-blocking)` comment of the Reviewer App, whatever its label. It is fixed if a reply of the Implementer App starts with `Fixed`.
- List each pre-existing problem of the reviews of the Reviewer App, in the order of the reviews. A line that starts with `- ` under `### Pre-existing problems` in the body of a review starts a problem, and the indented lines that follow belong to it. The section ends at the next heading or at a line that is only `---`. Copy the text as it is. List the same text once.
- Write "None" under a heading that has no item.

## Template

```markdown
## Follow-up from #<pull request> (<implementation issue title>)

### From the pull request description
#### F<pull request>-<n>
<one item of the "Follow-up" section>

#### ...

### Suggestions that are not fixed
- F<pull request>-<n>: `<path>:<line>` — <the first line of the comment> (<link>)
- ...

### Pre-existing problems
- F<pull request>-<n>: <label> (pre-existing): `<path>:<line>` <problem>
- ...

To do any of this work: write a new requirement issue that names the items. This list is only a record.

<!-- cumin:follow-up-note issue=<implementation issue> pull-request=<pull request> notes=<the pull requests of the issue that need a note, comma-separated> -->
```

## Template: nothing is left

```markdown
## Follow-up from #<pull request> (<implementation issue title>)

Nothing is left.

<!-- cumin:follow-up-note issue=<implementation issue> pull-request=<pull request> notes=<the pull requests of the issue that need a note, comma-separated> -->
```
