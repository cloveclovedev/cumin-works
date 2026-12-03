# The report for a decision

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
