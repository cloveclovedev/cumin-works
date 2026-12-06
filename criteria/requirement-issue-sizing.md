# Requirement issue sizing criteria

A Maintainer uses these criteria to decide the size of one requirement issue. The Planner splits a requirement issue into implementation issues. When a requirement issue is over the limit of criterion 4, the Planner returns `blocked` and does not split it.

These criteria cover only the size of a requirement issue. Other criteria decide the size of each implementation issue.

## Criteria

When the answer to one of the criteria 1 to 7 is "no", split the requirement issue or rewrite it. Criterion 8 stops a split that goes too far.

| # | Criterion | When the answer is "no" |
|---|---|---|
| 1 | The requirement issue has one goal. The Goal fits in one or two sentences without "and". | Split the requirement issue. |
| 2 | The Maintainer can decide the acceptance at one time. When all sub-issues are closed, the Maintainer decides the acceptance with a few checks: a few tests of the requirements, or one demonstration. | Split the requirement issue. When you cannot write the check, rewrite the requirement issue. |
| 3 | When the requirement issue closes, something that a user can see from outside works. Otherwise, the requirement issue says that it is preparation. | Cut the requirement issue again. Do not cut it by layer, such as "only the database" or "only the API". A cut by layer works only together with the other issues. |
| 4 | The expected number of sub-issues fits the target. The target is 8 implementation issues or fewer. The limit is 12. One sub-issue is also fine. | Split the requirement issue. |
| 5 | No open question changes the split. When the answer to an Open question changes the set of sub-issues, the Maintainer decides that answer first. | Decide the answer first. When the decision needs research, open a requirement issue for only the research first. |
| 6 | The requirement issue depends on few other requirement issues, and in one direction only. It has 2 or 3 blocked-by issues at most. | Change the split. Put a part that can go on in parallel into another requirement issue. |
| 7 | All sub-issues close within one or two weeks. The time that waits for the Maintainer does not count. | Split the requirement issue. A late acceptance finds a mistake late. |
| 8 | Stop the split when the split makes one of these: a requirement issue whose acceptance cannot be decided without another requirement issue, or only more dependencies between requirement issues. | — |

## Notes

- One requirement issue may cover more than one area. An example: the part that talks with GitHub, and the part that starts an agent on the Host. The Planner cuts the work by area into implementation issues. Do not cut the requirement issue again by area.
- The limit of criterion 4 is also the condition for `blocked` of the Planner. Then the Planner writes a proposed split of the requirement issue in `blocked_reason`. The Maintainer reads the proposal and rewrites the requirement issue.
- Criterion 3 tends to raise the number of sub-issues. One working change often needs changes in more than one area. The numbers of criterion 4 allow for this.
