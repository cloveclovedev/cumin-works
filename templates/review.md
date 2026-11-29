# Template: review

Written by: the Reviewer, with the GitHub pull request review feature.
Read by: the Implementer and a Maintainer.

## Rules

- Every line comment has exactly one label and exactly one decoration: `(blocking)` or `(non-blocking)`.
- Allowed labels: `issue`, `todo`, `question`, `suggestion`, `nitpick`, `note`, `praise`. The labels `nitpick`, `note`, and `praise` are always non-blocking.
- A comment can be `(blocking)` only if it names one of these:
  - an acceptance criterion that is not met
  - wrong behavior, or missing tests for the new behavior
  - a bug fix that only hides the symptom and leaves the root cause
  - a security problem
  - a change outside the scope of the issue
  - documentation that must change but did not
  - a rule in the repository instructions that is broken
  - a clear performance problem at a realistic data size
  - code so tangled that you cannot confirm it is correct
- A suggestion is a `(non-blocking)` comment, whatever its label. Write one for what meets none of the reasons above but is better fixed, for example:
  - duplicate or unneeded code that can be merged or removed
  - a name or a structure that is hard to understand
  - performance or usability that can be better
- Write one comment for the same kind of mistake in several places. Name every place in that comment.
- A pre-existing problem is a problem that was on the default branch before the pull request, and that the change does not newly reach or make worse. Write it in the summary, under `### Pre-existing problems`, never as a line comment. It needs no reply, and it does not count for the result.
- Result: submit `APPROVE` only when no `(blocking)` comment is left and every suggestion has a reply of the Implementer. Comments of earlier rounds count, and so do the new comments of this review. Otherwise submit `REQUEST_CHANGES`. Never submit a review with only `COMMENT`.
- A reply of the Implementer is a reply of the Implementer App in the thread of the suggestion. `Fixed`, `Not changed`, `Deferred`, and `Answer` all count.
- Comment on the code, not on the author.
- In round 2 and later, first read your earlier comments, blocking and suggestions, and their replies. Check that each earlier blocking comment is fixed or answered with facts.
- In round 2 and later, a new comment is allowed only for one of these:
  - a wrong fix
  - a reply that you do not accept
  - wrong behavior or a security problem inside the diff since your last review
- Never repeat a comment. An earlier comment that is still open counts for the result without a new comment.

## Comment format

```markdown
<label> (<blocking|non-blocking>): <the problem in one sentence>

Why: <what goes wrong, which acceptance criterion, document, or rule is broken, or what gets better>
Fix: <the change that you suggest>
```

Use a GitHub suggestion block under "Fix" when the fix is a few lines.

Example of a blocking comment:

```markdown
issue (blocking): The handler returns the tasks of another user when `user_id` is set in the query.

Why: The user ID must come from the verified token. This breaks acceptance criterion 2 ("A user can read only their own tasks").
Fix: Read the user ID from the request context, and ignore the query parameter.
```

Example of a non-blocking comment:

```markdown
suggestion (non-blocking): This loop can use `slices.Contains`.

Why: The code is shorter and has the same behavior.
Fix: Replace the loop with `if slices.Contains(allowed, status) {`.
```

## Review summary format

Write this as the body of the review.

```markdown
Result: Changes requested (round <n> of <limit>)
Blocking: <count>. Non-blocking: <count>. Suggestions without a reply: <count>.
Review skills: <the review skills that ran, or None>

### Blocking comments
1. `<path>:<line>` — <the problem in one sentence>
2. ...

### Suggestions without a reply
1. `<path>:<line>` — <the suggestion in one sentence>
2. ...

### Acceptance criteria
<x> of <y> are met. Not met: <list, or "None">.

### Pre-existing problems
- <label> (pre-existing): `<path>:<line>` <problem>
```

Count the blocking comments that are left and all suggestions, earlier rounds included. Under "Blocking comments", list every blocking comment that is left. Under "Suggestions without a reply", list every suggestion that has no reply of the Implementer, new ones included, and write "None" when there is none.

Under "Pre-existing problems", write one bullet for each problem, on one line. Do not write a problem again that an earlier review of yours holds. When there is none, write `None` without a bullet.

When the result is approval, write `Result: Approved (round <n> of <limit>)` and "None" under "Blocking comments". Keep the first three lines as lines and the four `###` headings as headings. The request gives the round and the limit.
