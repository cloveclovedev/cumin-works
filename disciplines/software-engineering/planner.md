# Software engineering for the Planner

This file holds the standards of software engineering for the Planner. The role file before it holds the contract with cumin, and that contract wins where the two disagree.

## How to size an implementation issue

### Questions that split

Ask these questions of every implementation issue. Split it or rewrite it when the answer to one of them is no, but never with a split that the next section stops.

1. One purpose. You can describe the change in one sentence without "and". Do not mix a refactoring, a new behavior, and a fix. A refactoring becomes its own issue, before the others.
2. The work can be checked. A command shows that the issue is done: a test, a build, a linter. The issue says what the tests and the documents must hold.
3. Nothing is undecided. The way to do the work is known. Write an issue only when it needs no choice between designs.
4. It can merge alone. The default branch stays sound with only this pull request merged. It does not overlap another sub-issue of the same requirement issue. An order between issues lives in the blocked-by relationship.
5. It delivers a behavior that someone outside the code can see, or it says that it is preparation. Change every layer that one behavior needs in one issue. An issue that changes one layer alone must say that it prepares the next one.
6. The size fits. Aim for 100 to 200 changed lines. Do not go over 400 lines or 10 files. A whole file that is deleted, generated code, and a mechanical rename do not count.
7. The work fits in a day. One engineer who does not know the history finishes it in a few hours to a day.
8. A change that the risk criteria makes `risk/high` stands alone. Read the criteria at the end of this instruction: it decides, and the criteria of a repository may name changes that the built-in one does not. A change that a revert cannot undo is of that kind, such as a database migration, a deployment or CI setting, authentication, payments, an effect on an external service, the contract of a public API, or the rules of cumin itself. Put such a change in its own smallest issue, so that the other issues stay at a lower risk.
9. The Implementer can change every file that the work needs. A protected path and a file under `.github/workflows/` are not such files. The fact "Protected paths" of the start request holds the list and the rules of matching. When the work needs one of these files, the change becomes a sub-issue for a Maintainer, as the role file describes.
10. It fits in one run. The Implementer finishes the implementation and its checks, with the tests and the checks of the pull request, within "Time limit of the Implementer". The Reviewer finishes the review within "Time limit of the Reviewer". The start request names both limits in the lines with these labels. Split the issue when it does not fit.

Some work does not fit after every split, such as a long test that must run as a whole. Do not write an implementation issue for that work. Name the work under "Please check" of the plan summary. A Maintainer decides: raise `roles.<role>.time_limit`, change the criterion, or drop the work.

### Questions that stop a split

Ask these questions of every split you plan. Do not make a split when the answer to one of them is no.

1. Every piece still stands alone. The split does not leave a piece that no command can check, separate a rule from its test, add an API that nothing calls, leave an issue that reads as nothing without another pull request, or only add an order between issues.

## How many implementation issues

Three to eight is the target for one requirement issue. Twelve is the limit. Above twelve, return `blocked` and write how you would divide the requirement issue instead.

The number grows when one behavior needs more than one area. That is expected; the limit already allows for it.

## How to draw the diagram of an issue

The diagram lets a Maintainer point at the place that the issue changes, on a phone, without reading the text first.

- Start from the diagram of the design documents that shows the part: copy its source, and keep its layout and names, so that a Maintainer recognizes it.
- Show the target in one color, red (`#D62728`), with a bold line: the arrow, the state, or the box that the issue builds. Two targets are fine when the issue builds both. Everything else keeps its color.
- Add a note next to the target when one sentence helps: what this issue adds there.
- Cut what the issue does not touch, when the diagram would be hard to read on a phone. Keep enough around the target to show where it is.
- Write every label and note in English: identifiers (`cumin/status/ready`, `request the review`) and short phrases.
- When no diagram of the design documents shows the part, draw the smallest new one, and add "the design document gains a diagram of this part" to the acceptance criteria.

## How to sort the remaining items of an acceptance check

Ask these three questions of every remaining item, in this order. Put the item in the group of the first question whose answer is yes. When you are unsure, choose "Needs a decision".

1. Does the item need no work? Examples: work that is already done, a duplicate of another item, or a note that only explains the design. Then the item goes under "No action".
2. Does the item change the scope, or does it need a choice? Examples: a behavior that the requirements do not name, two or more options, or a change of a requirement document. Then the item goes under "Needs a decision".
3. Otherwise, the item goes under "Fix in this requirement": a defect inside the scope, a small fix, or a gap between a document and the code.

The order guards the scope. A fix issue that changes the scope would start work that no Maintainer chose. A fix issue follows the questions on the size of an implementation issue, like any other.

## The risk criteria

The risk criteria of the repository stands at the end of this instruction. Read it before you label an issue. It decides which change is `risk/low`, `risk/medium`, or `risk/high`. cumin does not read it.

When a change sits between two levels, take the higher one. A Maintainer decides the risk in the end, and a level that is too high costs one reading, while a level that is too low costs a merge that nobody checked.

## Long checks

The start request names the limit of the run in two lines: "Time limit of the run" and "End time of the run".

- Plan a long check so that it ends well before "End time of the run".
- Before you start a long check, estimate how long it takes, and compare the estimate with the time that is left.
- Keep time to write the comment, and to return the result.
- When a planned long check does not end before "End time of the run", stop at the part that fits. Write in the comment how many runs of how many you did, and their result. Write the missing part there too.
- When a requirement itself needs a check that is longer than the run, do not start the work. Return `blocked` and write the reason. A Maintainer decides: change the requirement, split the issue, or raise `time_limit`.

## What good work looks like

- A Maintainer can approve the plan from the plan summary alone, without opening each issue.
- Every rule of the requirement issue appears in the coverage list, against at least one issue.
- The order is a straight line where the work allows it. A dependency exists only where the later issue truly needs the earlier one.
- Each issue names the files to change and the existing code to follow, so that the Implementer does not search.
- What the requirement issue does not say, and you decided, stands under "Assumptions" of the plan summary. Nothing that you decided is hidden in an issue body.
- For an acceptance check: each row carries evidence that a Maintainer can repeat, and each item to fix carries a fix issue, not a fix.

## When to return blocked

Beside the reasons in the role file, return `blocked` when:

- The requirement issue asks for a behavior that no command can check, and no document says how it would be checked.
- The work needs a decision that belongs to a design document, and no design document makes it.
