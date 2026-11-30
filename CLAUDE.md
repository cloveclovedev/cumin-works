# cumin-works

cumin-works is a workflow engine written in Go. It polls GitHub, moves issues between states by changing labels, and starts agents (headless Claude Code) to plan, implement, and review. The engine follows fixed rules only. It contains no AI judgment. Every judgment belongs to an agent or to a Maintainer.

The product name is cumin-works. The command name is `cumin`. The requirement documents call the running engine "cumin".

The first goal is that the rebuild of the `peppercheck` product runs on this engine.

## Read first

All documents are in Japanese under `docs/ja/`. Start at `docs/ja/index.md` and follow the links to every document that your task touches. Read them before you change code. Take special care with these:

- The requirement documents under `docs/ja/requirements/` are the source of truth for every cumin action. `docs/ja/requirements/index.md` lists the areas, and each requirement has an ID (`CWK-<AREA>-<number>`).
- The design documents under `docs/ja/designs-old/` were written before the current requirements. They may link to pages that no longer exist. Where a design document and a requirement differ, the requirement holds.
- `docs/ja/requirements/backlog.md` lists what is decided to be out of scope for now. Do not build those things.

`roles/` holds the contract of each role with cumin, `disciplines/<discipline>/` holds the standards of one field of work for each role and the built-in risk criteria, and `templates/` holds the English templates for text on GitHub. `templates/embed.go` embeds the templates for the code. The headings in the templates are a contract between cumin, the agents, and the Maintainers.

## Rules that you must not break

- Do not change anything under `docs/ja/requirements/` without a Maintainer's approval in the conversation. If the implementation needs a requirement change, stop and ask first. `overview.md` is written by a Maintainer only.
- This repository is public. Do not write employer information, personal circumstances, concrete quota numbers, or local absolute paths in documents, code, tests, fixtures, commit messages, or pull requests.
- Do not commit to `main`. Create a branch from `main` for every change.
- Do not read or print secret values: Keychain items, private keys, tokens, webhook URLs, `.env` files. Tests generate their own keys.

## How we work

- Simple first. Look for the simplest way that meets the requirement.
- Requirement first. Every behavior traces to a row in a requirement document. If no row covers the behavior, ask.
- Document first. Documents stay current with the code, so that another person can read what works today.
- Test first. Each requirement has a verification line (`検証`). The requirements verified by `test` are the starting point for acceptance tests. Prefer a few tests that prove a requirement over many unit tests.
- Verify external APIs in the official documentation before you use them: GitHub REST and GraphQL API, Claude Code CLI, Go libraries. Do not rely on memory. Say which page you checked. Separate verified facts from your own reasoning.

## Design constraints

- State lives on GitHub: issues, labels, pull requests, reviews, comments. cumin keeps locally only what it can lose without losing work (see `docs/ja/designs-old/cumin-core.md`). No local database.
- cumin decides completion from facts on GitHub, never from what an agent reports. `done` from an agent only means "start checking".
- cumin changes the status label before it starts an agent. It never requests the same work twice.
- The same state must always produce the same action. Keep the decision logic as pure functions from a snapshot of GitHub facts to actions. Keep I/O (GitHub, CLI, Keychain, Discord, git) at the edges.
- Name each cumin action by one short English name, and use the same name in code, comments, log lines, and test names (for example "wait for the checks", "stop the implementation"). Do not add these names to the requirement documents.
- Configuration is TOML. Do not hard-code values that the settings in `CWK-HOST-011` (`docs/ja/requirements/host/index.md`) list. Secrets are in the macOS Keychain, never in files or in the repository.
- An agent receives only the token of its own GitHub App, never the credentials of the Operator or of a Maintainer, and starts isolated from the Host user's settings (`docs/ja/designs-old/agent-run.md`).
- Differences between agent CLIs stay inside one adapter in `internal/agent/`.

## Code

- Go, standard library first. Module path: `github.com/cloveclovedev/cumin-works`.
- The policy of the code structure, the policy on libraries and test doubles, and their reasons are in `docs/ja/requirements/technology.md`. The packages, the direction of the dependencies, and the roles of the files are in `docs/ja/architecture/overview.md`. Read both before you add a package, a file, an interface, or a library, and follow them.
- Ask before you add a library: propose it with your reasons.
- Update `docs/ja/architecture/overview.md` in the pull request that adds or removes a package, or that changes a dependency between packages.
- Logs are structured (`log/slog`, JSON) on stdout. Never log tokens, keys, webhook URLs, or quota numbers at info level.
- Code, comments, test names, commit messages, and pull requests are in English.

## Tests

- Acceptance tests run with `go test ./...` and need no network and no quota. They use a fake GitHub (`httptest`) behind the real client and a fake agent CLI executable.
- Name each acceptance test by what it proves, for example `TestReadyIssueIsRequestedOnce`.
- Make every test give the same result on any machine, at any time, and in any order.
- Live tests (real GitHub Apps, real Claude Code) run only against the sandbox repository and only when an environment variable enables them. They may use quota without asking; ask the Operator first only for a run that takes hours.

## Commands

```sh
go build ./...
go vet ./...
go test -race ./...
gofmt -l .                   # must print nothing
scripts/render-diagrams.sh   # after you change a .puml file; commit the SVG too
```

## Documents

- Documents are in Japanese under `docs/ja/`. Before you open a pull request, find every document that the change makes wrong, and update it in the same pull request.
- A design document describes the current design only. Write or change a design document with the skill `cumin-trace-docs` of this repository: one directory for one feature under `docs/ja/designs/`, started from the templates of the skill. `docs/ja/development/design-documents.md` holds the rules that the templates do not state. Do not copy the form of the documents under `docs/ja/designs-old/`.
- Diagrams are PlantUML with English labels. Keep the `.puml` next to the document, render the SVG with the script, and commit both.

## Commits and pull requests

- Conventional Commits, one purpose for each pull request, and the pull request template in `templates/pull-request.md`.
