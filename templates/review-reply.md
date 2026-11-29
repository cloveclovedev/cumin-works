# Template: reply to a review comment

Written by: the Implementer.
Read by: the Reviewer and a Maintainer.

## Rules

- Reply to every blocking comment and every suggestion. Write one reply for each comment thread, as a reply to the first comment of the thread.
- A suggestion is every comment of the Reviewer with the mark `(non-blocking)`, whatever its label. A comment of another account is not a suggestion, whatever its mark.
- When the request is `review fix`: reply also to every suggestion of the Reviewer on the pull request that has no reply of yours yet, the suggestions of the earlier reviews of the Reviewer included. A later review does not repeat them.
- Do not reply to a pre-existing problem. The Reviewer writes it in the body of the review, under `### Pre-existing problems`.
- Start the reply to a blocking comment, or to a comment of a Maintainer, with one status: `Fixed`, `Not changed`, `Deferred`, or `Answer`.
- If the Reviewer did not understand the code, first make the code clearer. Then reply.
- To disagree, give facts: a test result, a document, or a concrete problem with the other approach. Then ask one question.
- Do not repeat the same disagreement. If the Reviewer keeps the comment as blocking after your reply, fix it or leave it. At the round limit, a Maintainer decides.
- Put every suggestion into one of three groups. Start the reply with the status of the group, and give a reason in one line.

  | Group | Status | Change in this pull request |
  |---|---|---|
  | Fix in this pull request: the fix is inside the scope of the issue | `Fixed` | Yes |
  | Needs a decision | `Deferred` | No |
  | No action | `Not changed` | No |

- Do not start the reply to a suggestion with `Answer`. Answer the question in the reason of one of the three statuses.
- Do not copy a suggestion to "Follow-up". cumin writes every suggestion without a `Fixed` reply on the requirement issue after the merge.
- Do not resolve the comment thread.

## Template

A blocking comment:

When you fixed the problem:

```markdown
Fixed in <commit SHA>. <One sentence: what changed.>
```

When you disagree:

```markdown
Not changed. I used <X> because <reason: a fact, a document link, or a test result>.
<Y> would <concrete problem>.
Do you think that <Y> is still better for <the goal>? If yes, I will change it.
```

When the work is outside the scope of this pull request:

```markdown
Deferred. <Why it is outside the scope of this pull request.>
```

When the comment is a question:

```markdown
Answer: <the answer>. I also added a code comment in <commit SHA>, so that future readers can see this.
```

A suggestion:

When you fixed it in this pull request:

```markdown
Fixed in <commit SHA>. <One line: what changed.>
```

When it needs a decision:

```markdown
Deferred. <One line: the decision that it needs, and who decides.>
```

When it needs no action:

```markdown
Not changed. <One line: the reason.>
```
