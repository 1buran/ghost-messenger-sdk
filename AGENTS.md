# AGENTS.md

Instructions for AI agents working in this repository.

## Agent-Specific Instructions

- After changes to logic, public API, or a refactoring, add a note to
  `~/worklogs/ghost-messenger-sdk.txt` (the maintainer's local notes, outside
  the repo) describing what changed and why. Write new entries at the beginning
  of the file (newest first) using the `@date`, `@title` and `@pt` markers.
- Update `CHANGELOG.md` under `[Unreleased]` only immediately before a commit,
  never during review, testing or intermediate iterations. Describe the final
  state and the net change against the previous commit or release; do not log
  each intermediate fix or rework. Keep the section compact.
- The git index is the maintainer's review state: never stage, unstage, reset
  the index, or otherwise change what is staged. The maintainer stages files to
  mark them reviewed.
- Review starts when you report a change set as complete and continues until the
  user explicitly approves committing, releasing, or pushing. Do not commit,
  tag, push, update `CHANGELOG.md`, or write the worklog while review is active.
- A task stays uncommitted until that explicit approval. When the user reviews
  the change set and asks for fixes or changes, apply them, check the result
  again, and report the updated change set for approval; do not commit
  intermediate states.

## Language policy

- All project files: code, comments, README, CHANGELOG and this file: English
  only.

## About the project

`ghost-messenger-sdk` is the Go SDK for bots and other clients of
[Ghost Messenger](https://github.com/1buran/ghost-messenger), a decentralized
messenger built on libp2p. It is a module of its own that depends on the
messenger core.

- `github.com/1buran/ghost-messenger-sdk` (root package `sdk`, `node.go`,
  `logging.go`) — `sdk.Init` wires the store, the node key and identity, the
  roster and the libp2p host in one call; `sdk.Store` and `sdk.Roster` are the
  narrow interfaces it exposes instead of the concrete implementations.
  `logging.go` is the logger of a bot: `NewLogger` and `SetLogLevel` wrap the
  core's logging, so that a bot does not import the core for one.
- `bot/` — the bot runtime: the command registry, message-type replies,
  text/HTML/ack senders, the manifest, greetings, device-certificate
  verification and the run loop; `message.go` aliases the message of the protocol
  as `GhostMessage`, `GhostMessageType` and the `GhostMessage*` constants.
- `bot/devices.go` — the bot's self-issued device certificate, the
  cert-on-demand verification of client senders and the account device lists
  that block revoked devices.
- `bot/handlers/` — the command and message-type registry (`Set`,
  `SetReplyOn`, `Regex`, `Get`); no I/O.
- `bot/news/` — publish topic news and deliver it to subscribers.
- `bot/pusher/` — the per-user read cursor and push tracking.
- `bot/subscriptions/` — per-user topic subscriptions.
- `bot/templates/` — the embedded `/help` output and command manifest.
- `cmd/bot/` — the echo bot example, the only `main` in the module.

The SDK is the only import of a bot: everything a bot has to name — a logger, a
message, a message type — is exposed here, and the example bot demonstrates it by
importing nothing else. The bot API keeps naming core types — `sdk.Init` returns
`types.GhostID`, `crypto.PrivKey` and `host.Host`, and the senders take a
`types.GhostID` — and that stays: the dependency on the core is deliberate, and
wrapping its types here would only add a surface to keep in step with the core.
For the same reason do not copy or re-wrap the core's helpers (a logger, an
`htmlpart` function, a dispatcher) just to keep them out of the SDK's imports.
The direction is the opposite one: where the SDK would take a thick core
implementation, take the narrow interface the code actually uses, as `bot/news`
does with its `EventsRepository`, `Sender` and `Pusher`.

The messenger core is the single non-obvious dependency:
`github.com/1buran/ghost-messenger`. It lives at the root of its repository, so
its version is a plain tag: `vX.Y.Z` in `go.mod` is the git tag `vX.Y.Z`. The
subdirectory-prefixed tags of the older layout (`ghost/v0.2.0`) are history.

The core repository is private, so the toolchain has to be told not to ask the
module proxy or the checksum database about it:

```sh
export GOPRIVATE="${GOPRIVATE:+$GOPRIVATE,}github.com/1buran/*"
GOWORK=off go build ./...
```

With that and a git credential (the SSH key, or the `insteadOf` rewrite to
`git@github.com:`) a consumer builds against the released tag. Without it the
build fails with `verifying go.mod: ... 404` or waits for a username.

## Local development with the live core

Development happens against a checkout of `ghost-messenger`, wired in with a
`go.work` file that lives **outside** this repository (the maintainer keeps it
at `~/projects/go.work`). `go.work` and `go.work.sum` are gitignored and must
never be committed.

```go
// ~/projects/go.work
go 1.27.0

use (
	./ghost-messenger-sdk
	./ghost-messenger
)
```

`go`, `go test` and `golangci-lint` in this directory then compile against the
live `~/projects/ghost-messenger` instead of the released version.

`go.mod` still requires the released tag, and Go resolves that requirement for
the module graph even in workspace mode, so the tag has to exist (or be replaced
in the workspace for exactly that version):

```go
// ~/projects/go.work
replace github.com/1buran/ghost-messenger v0.18.1 => ./ghost-messenger
```

`GOWORK=off` bypasses the workspace and reproduces what a public consumer sees.
**Validate the consumer path this way before committing:**

```sh
GOWORK=off go build ./...
GOWORK=off go test ./...
GOWORK=off go mod tidy    # keeps the ghost entry in go.sum
```

`go mod tidy` must run with `GOWORK=off`: in workspace mode the dependency is
satisfied by the local directory, so the `ghost` entries are never written to
`go.sum` and the published SDK would not build for consumers.

## Commands

All commands run from the repository root (where `go.mod` lives):

```sh
go build ./...
go test ./...
golangci-lint run --fix     # uses .golangci.yml; must report 0 issues before commit
go run ./cmd/bot            # the echo bot, storage in ~/.ghost-echo-bot
```

Bump the core dependency against a published release:

```sh
GOWORK=off go get github.com/1buran/ghost-messenger@vX.Y.Z
```

`gofmt` and `go vet` are covered by golangci-lint; run them directly only for
spot checks.

CI runs the same lint and the tests on pushes and pull requests via CircleCI.
`.circleci/config.yml` is a setup pipeline: the `path-filtering` orb diffs the
push against `main` and continues into `.circleci/continue-config.yml` (the jobs
`lint` and `test`) only for a `*.go` or `*.txt` file, `go.mod`, `go.sum`,
`.golangci.yml` or anything under `.circleci/`; a docs-only push stops at the
setup job. Both jobs fetch the private core over SSH: the deploy key CircleCI
creates for this project reaches this repository only, so the project needs one
more SSH key for `github.com` with read access to the core — an additional key
in Project Settings → SSH Keys (the public part as a deploy key of the core), or
the user key with the GitHub OAuth app. The `prepare` command prints the keys
added to the agent and checks that `ls-remote` of the core succeeds, so a missing
key fails there and not inside `go mod download`.
The test job prints the total coverage, stores the HTML report as an artifact,
and on `main` patches the secret gist that feeds the coverage badge in the
README; the project therefore needs `GH_TOKEN` (a GitHub token with the `gist`
scope) and `GIST_ID` (the gist with `coverage.json`; its id is also the one in
the badge URL) in the environment variables — without them the badge step only
says so and skips.

The release tags of this module are plain `vX.Y.Z` — the module is at the
repository root, unlike the core.

## Go architecture

- `node.go` — `sdk.Init` and the `Store`/`Roster` interfaces; the composition
  root of a bot process.
- `bot/bot.go` — `Bot`, `NewBot`, the stream handler, the built-in commands and
  `RunForever`.
- `bot/meet.go` — automatic acceptance of `MEET_REQUEST`: the bot answers with
  `MEET_ACK` and `MEET_ACCEPT` without adding the client to its roster.
- `bot/commands.go`, `bot/senders.go` — the built-in command actions and the
  send helpers (`SendMessage`, `SendAck`, `SendHTML`, `SendManifest`).
- `bot/network.go` — DHT discovery, announcing and the subscribers connector.
- `bot/spec.go` — parses the embedded `templates/*.txt`.
- `bot/handlers/` — the command and reply registry.
- `bot/news/`, `bot/pusher/`, `bot/subscriptions/` — the store-backed features,
  each behind consumer-side interfaces (`EventsRepository`, `Sender`, `Pusher`,
  `Repository`).

## Design Principles

- KISS: prefer the simplest design that works; avoid frameworks and layered
  folder structures (`domain/app/infra`) added for their own sake.
- Decoupling: depend on narrow interfaces declared in the consumer package, not
  on concrete types or on one shared fat interface. `bot/news` receives only
  the `EventsRepository`, `Sender` and `Pusher` methods it uses and never
  imports `sdk`. That is the whole rule: a thick core implementation becomes a
  narrow interface at the consumer, while a thin core helper is used as it is
  and never copied into the SDK.
- SOLID, Go style:
  - SRP: one package/type = one responsibility (`handlers` routes, `news`
    delivers, `pusher` tracks reads, `subscriptions` stores topics).
  - OCP/LSP: extend through interfaces and composition; avoid type switches over
    concrete types.
  - ISP: keep interfaces small and consumer-side. `sdk.Store` and `sdk.Roster`
    are deliberately narrow views of `storage.Storage` and `contacts.Service`.
  - DIP: services must not import infrastructure packages (libp2p, BadgerDB,
    SSE); inject dependencies via constructors.
- Clean architecture: the SDK is a library and a composition root. It may wire
  the core together, but features stay independent of transport and storage.
- The SDK must not write to stdout or call `os.Exit`; records go through
  `ghost/logging`, failures are returned as errors.
- Actor models (`core.Model`): `Update` is a pure state transition and must not
  do I/O; all side effects go through the returned `core.Effect`. An effect
  returns a `core.Msg` only when someone reacts to the result; use
  fire-and-forget (`nil`) otherwise. `Update` must never call
  `core.Dispatcher.Send` synchronously.

## Coding Style & Naming Conventions

- Go 1.27; format with `gofmt` and pass `golangci-lint` (config in
  `.golangci.yml`) before committing.
- Follow standard Go conventions: exported identifiers use `CamelCase`,
  package/file names use lowercase single words.
- Every exported type and function requires a Godoc comment (enforced by
  `godoclint`).
- Error strings are lowercase, have no trailing punctuation, and use "failed"
  phrasing (`"failed to X"`). Wrap the cause with `%w`:
  `fmt.Errorf("failed to load X: %w", err)`.
- JSON/other non-Go files use Prettier (`printWidth: 100`).

## Conventions

- Wrap errors with `fmt.Errorf("...: %w", err)`.
- Log through `ghost/logging` (`logging.New`) inside the SDK, and expose it to
  bots as `sdk.NewLogger`/`sdk.SetLogLevel`; never the standard `log` package and
  never `slog.SetDefault` (rejected by `forbidigo`). Levels: `Fail`
  (Error) when the operation did not achieve its goal, `Warn` when the code
  handled an abnormal situation and continues (retry, fallback), `Success`
  (`Info`) for status, `Debug` for the traces `GHOST_LOG_LEVEL=debug` enables.
  `Success`/`Fail` carry the ✓/✕ prefixes; do not hand-roll them with
  `WithPrefix`.
- Do not mix up domain ID types: `types.GhostID` (the short internal contact
  ID) != `types.PeerID` (the libp2p peer.ID string).
- Do not edit generated code (`ghost/protocol/*.pb.go`) here: the protobuf
  messages are generated in the core repository from `message.proto`.
- Known gaps are marked with `// todo:` next to the code; keep them when moving
  code around and prefer fixing them in a separate, behavior-preserving change.
- Keep linter fixes minimal and behavior-preserving.

## Changelog & Releases

- `CHANGELOG.md` follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
  and the project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
- Keep the `[Unreleased]` section at the top. Assemble its entries immediately
  before the commit from the final diff; do not append during review or testing.
  Describe the net change, not every iteration. Categories, in this order:
  `Backward Incompatible Changes`, `Added`, `Changed`, `Deprecated`, `Removed`,
  `Fixed`, `Security`.
- Release by moving the `[Unreleased]` entries under a new
  `## [vX.Y.Z] - YYYY-MM-DD` heading and leaving `[Unreleased]` in place, then
  tag `main` with a lightweight tag: `git tag vX.Y.Z`.
- The GitHub release of a version carries the `CHANGELOG.md` section of that
  version — what changed since the previous release — followed by a
  `**Full Changelog**: .../compare/PREV...TAG` line. The `release` task builds
  the body from the changelog; do not ship the GitHub-generated notes.
- The module is pre-1.0, so a breaking change to the public API is a `0.x`
  minor bump (`v0.1.0` → `v0.2.0`) until `v1.0.0`. Raising the required
  `ghost` version counts as one when it changes an imported type or signature.
- Every changelog update comes with a readme check: the examples in `README.md`
  are the API a consumer copies, so walk each of them against the code of
  `cmd/bot` (the reference bot) and fix what no longer compiles or lies. The
  same check runs before tagging a release.

## Commit & Pull Request Guidelines

- Never commit or push without explicit approval from the user. Prepare the
  changes, show what was done, and wait for the user's go-ahead. Review remains
  active from that report until the explicit approval; a revert, amend, tag
  move or release is a change too and needs the same explicit approval.
- Before committing Go changes, run `golangci-lint run --fix` and make sure it
  reports 0 issues; it uses the project `.golangci.yml` and covers
  `gofmt`/`go vet`.
- Also run `GOWORK=off go build ./...` and `GOWORK=off go test ./...`: the
  workspace hides a missing `go.sum` entry for the core module.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/#specification):
  `type: description`, lowercase and imperative (e.g.
  `fix: prevent racing of requests`, `feat: add send media content`,
  `docs: document the public api`).
- Keep the commit subject within 50 characters.
- Wrap the commit body at 72 characters: hard-wrap every line at a word
  boundary, so no body line is longer than 72 characters.
- Split a change set into thematic commits by slicing what is already on disk:
  never roll the working tree back, hand-craft intermediate file states or
  rewrite commits to make every commit in the series build on its own.
- A file that carries several themes goes into a single commit; only the final
  state has to pass `go build`, `go test` and the linter.
