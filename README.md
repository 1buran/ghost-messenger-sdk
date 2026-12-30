# Ghost Messenger SDK

[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fgist.githubusercontent.com%2F1buran%2Faa427cf6ee78c6f2c9c3e0988df4c111%2Fraw%2Fcoverage.json)](https://app.circleci.com/pipelines/github/1buran/ghost-messenger-sdk?branch=main)
[![Go Reference](https://pkg.go.dev/badge/github.com/1buran/ghost-messenger-sdk.svg)](https://pkg.go.dev/github.com/1buran/ghost-messenger-sdk)

A Go SDK for building bots for
[Ghost Messenger](https://github.com/1buran/ghost-messenger), a decentralized
messenger built on libp2p.

A bot is an ordinary libp2p peer with its own identity and storage. It announces
itself in the messenger's global room, receives messages from contacts, answers
commands and can push topic news to its subscribers. This module packages the
pieces a bot needs — node bootstrap, the bot runtime and the command registry —
so a useful bot is a `main` package of a few dozen lines.

## Requirements

- Go 1.27 or newer.
- A Ghost Messenger client (the Android app or the web client) on the same
  network to talk to the bot.

## Install

```sh
go get github.com/1buran/ghost-messenger-sdk/bot
```

A bot imports the SDK and nothing else: the messenger core comes along as a
transitive dependency, and everything a bot names — the logger, a message, a
message type — belongs to the SDK. The core repository is private, so a consumer
still has to be able to fetch it:

```sh
export GOPRIVATE="${GOPRIVATE:+$GOPRIVATE,}github.com/1buran/*"
```

and a git credential for GitHub (the SSH key, or the usual `insteadOf` rewrite to
`git@github.com:`). `AGENTS.md` has the details.

## Your first bot

[`cmd/bot`](cmd/bot) in this repository is the smallest useful bot: it echoes
text back and answers `/ping`. Create a module and a `main.go`:

```sh
mkdir my-bot && cd my-bot
go mod init example.com/my-bot
```

```go
package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	sdk "github.com/1buran/ghost-messenger-sdk"
	"github.com/1buran/ghost-messenger-sdk/bot"
)

// EchoBot embeds the SDK bot and adds the handlers this bot answers with.
type EchoBot struct {
	*bot.Bot
}

// Echo sends the same text back; the bot acknowledges the incoming message.
func (e *EchoBot) Echo(msg *bot.GhostMessage) {
	_, _ = e.SendMessage(msg.GetText(), msg.SenderID())
}

func main() {
	sdk.SetLogLevel(os.Getenv("GHOST_LOG_LEVEL"))

	logger := sdk.NewLogger("my-bot")
	if err := run(); err != nil {
		logger.Fail("failed to start the bot", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	home, _ := os.UserHomeDir()

	b, err := bot.NewBot(ctx, "Echo", filepath.Join(home, ".ghost-echo-bot"))
	if err != nil {
		return err
	}

	echo := &EchoBot{Bot: b}
	echo.SetCommand("/ping", "ping bot", "", bot.Public, func(msg *bot.GhostMessage) {
		_, _ = echo.SendMessage("pong", msg.SenderID())
	})
	echo.SetReply(bot.GhostMessageText, echo.Echo)

	echo.RunForever(ctx)
	return nil
}
```

```sh
go mod tidy
go run .
```

`NewBot` creates the storage and the node key under the given path on first
start, starts the libp2p host and registers the built-in commands. `RunForever`
announces the bot, serves the bot and chat streams and blocks until the context
is cancelled.

`NewBot` advertises `/ghost/bot/2.0.0` for typed bot frames. `SendManifest`
sends the typed manifest, and the client renders its command menu from it. The
manifest is built for the recipient: admin commands appear only in the manifest
of an admin account.

Start the messenger client (the web client is handy for a second local peer) and
find the bot through the global room: it appears as a normal contact. Send it a
text message and it echoes, send `/ping` and it answers `pong`.

`NewBot` returns an error if the node cannot start (storage or key failure); the
bot above logs it and stops. A distinct storage path is a distinct bot identity.

## Weather bot example

The live [Weather demo bot](https://github.com/1buran/ghost-weather-bot) is a
complete bot built on this SDK: it replies with HTML cards, quick-command
buttons, an interactive 7-day SVG temperature chart and daily digests delivered
through the news and subscriptions subsystem. Add it in Ghost Messenger with its
invite link:

```text
ghost://add/FJ-djwqQ_lk?key=CAESIPeXBA3bsVMPqz36L5HjY5fMD2IE_A-HFOSldOV3jhwr&name=Weather&node=12D3KooWSUrRrWqZv1gisg9KJG47y22zPvssHNWaE9uKPMKNivSN&v=2
```

## The bot runtime

`bot.NewBot(ctx, name, storagePath, admins...)` returns a `*Bot` (and an error)
with these commands already registered. The optional `admins` are account IDs
(`types.GhostID`); the bot neither stores nor loads them, so the caller decides
where the list comes from. All built-in commands are public:

| Command | Description |
| --- | --- |
| `/start` | add the sender to the roster, announce the bot name and send the manifest |
| `/stop` | remove the sender from the roster and drop its subscriptions and read cursor |
| `/help` | send the list of commands |
| `/update` | re-send the bot name and manifest |
| `/subscribe [topics]` | subscribe the sender to topics |
| `/unsubscribe [topics]` | unsubscribe the sender |
| `/subscriptions` | list the sender's topics |

Add your own through the same registry:

```go
b.SetCommand("/ping", "ping bot", "", bot.Public, onPing)   // any saved user
b.SetCommand("/broadcast", "broadcast to all users", "text", bot.Admin, onBroadcast)
b.SetReply(bot.GhostMessageText, onText)   // handler for a message type
```

`SetCommand` takes the command, the description shown by `/help` and in the
manifest, the argument placeholder, the access level and the action. A
`bot.Public` command is available to every saved user. A `bot.Admin` command is
shown in the manifest and `/help` only to the accounts passed to `NewBot` (the
client highlights it in red with a shield icon), and the bot refuses it for any
other sender even if the command is typed or sent as a typed frame. The check
uses the verified sender account ID, so it works from every device of an admin
account. An admin still has to send `/start` first, like any other user;
`b.IsAdmin(accountID)` reports the admin status in your own handler. `SetReply`
handles an incoming `bot.GhostMessageType` — `bot.GhostMessageText`,
`bot.GhostMessageAck`, `bot.GhostMessageMeetRequest` and the other types. A
handler receives the whole `*bot.GhostMessage`.

The built-in mechanics also travel as typed `bot` frames: a client that received
the typed manifest sends `START`, `STOP`, `SUBSCRIBE`, `UNSUBSCRIBE`,
`SUBSCRIPTIONS`, `HELP` and `UPDATE` frames, and the bot routes them to the
matching handlers. `SetCommand` registers a custom command (`CUSTOM`);
`SetType` registers a mechanic and the type the manifest advertises.
`bot.CommandArgs(msg)` returns the arguments of either a typed frame or a text
command, so a handler does not split the message text itself. The text path
stays for commands typed by hand.

Note that the `/help`, `/start`, `/stop`, `/update`, `/subscribe`,
`/unsubscribe` and `/subscriptions` commands stay registered and win over the
text handler: a message that matches a command runs that command and is
acknowledged after it. Any other text of a user in the roster runs the handler
registered for `TEXT`, and the bot acknowledges that after it too.

A client adds the bot through the MEET handshake: the bot answers every
`MEET_REQUEST` with `MEET_ACK` and `MEET_ACCEPT` carrying its name, so the client
can store the bot as a contact. The handshake alone does not add the client to
the bot roster. The client then sends `/start`; the bot records the sender
account and the node the message came from right before the `/start` handler
runs, because the GhostID of a client the bot has not saved has no peer address
and the manifest would have nowhere to go. Only `/start`, or its typed `START`
frame, joins the roster — a client keeps every peer it meets because otherwise
it has nobody to write to, while a bot would collect strangers. `/start` and
`/update` announce the current bot name with `MEET_UPDATE` before the manifest.

`InviteLink` returns the same contact as a shareable `ghost://add` link, so a
bot can print it at startup and a client can add the bot without finding it in
the global room.

Messages are read as v2 envelopes: the bot requests the sender's device
certificate over `/ghost/device/1.0.0`, verifies it against the transport peer
and the claimed account, and pins the account key on first use. A sender that
cannot present a valid certificate is dropped before a command runs. Signed
account device lists are applied too: a device that leaves the list is blocked
permanently and its certificate is removed. The bot has no separate account key
— its node key signs a self-issued device certificate, so its GhostID stays the
same and clients verify its replies the same way.

A text, HTML, image or forwarded message of a user the bot has saved is
answered with an acknowledgement, so the sender sees the delivery — a
recognized command after its reply. The bot also acknowledges the loggable
controls of a saved user (`edit` with `edit_ack`, `delete`, `reaction`,
`reaction_delete`, and valid `subscribe`/`unsubscribe`): it keeps no incoming
history, but the acknowledgement releases the sender's queue entry instead of
retrying the control until it expires. `ack`, `edit_ack`, the `meet_*`
handshake and `bot` frames drive the UI of the sender instead and are not
acknowledged. A content message of a user the bot does not know gets the
greeting that asks for `/start`, delivered straight to the peer of the message
and without saving the user; a typed bot frame of a stranger is control data
and gets neither the greeting nor an implicit roster entry. The notice about a
throttled message of a stranger goes the same way.

`/stop` sends the unsubscribe control and the farewell while the address is
still known, and then drops everything the bot holds about the user: the
contact, the subscriptions, the notifications and the pushes that were waiting
for an ack, and the read cursor; the client drops the bot manifest when it gets
that unsubscribe.

### Throttling

Without `WithThrottle` the bot accepts messages as fast as a peer sends them. The
option limits them per user: after an allowed message the same user waits `delay`
before the bot accepts the next one, and `maxUsers` caps how many users are
tracked at once. A user that stops is forgotten after ten delays, so the cap is
about the users seen recently, not about the lifetime of the process.

```go
if b, err = b.WithThrottle(100, time.Second); err != nil {
	logger.Fail("failed to enable the throttle", "error", err)
	os.Exit(1)
}
```

A throttled user is told about it at most once per minute instead of on every
refused message. The automatic `ACK` and `EDIT_ACK` frames the client sends for
every delivered message are not throttled, so acknowledging the bot's reply
neither consumes the delay nor triggers the notice.

### Sending

The recipient of every send is a `types.GhostID`, which `msg.SenderID()`
returns:

```go
id, err := b.SendMessage("hello", msg.SenderID()) // text, returns the message ID
err = b.SendAck(msg.GetId(), msg.SenderID())      // acknowledge a message
_, _ = b.SendHTML("<b>hi</b>", msg.SenderID())    // HTML, sanitized by the client
b.SendManifest(msg.SenderID())                    // the bot command manifest
```

An HTML reply can carry quick-command buttons: a click sends the command from
the user account, the same way a command selected from the bot menu is sent.
`ButtonsHTML` validates that every command names a registered bot command,
rejects control characters and long content, and escapes the label and the
command before rendering:

```go
nav, err := b.ButtonsHTML(
	bot.Button{Label: "prev", Command: "/search --prev"},
	bot.Button{Label: "next", Command: "/search --next"},
)
if err != nil {
	logger.Fail("failed to render buttons", "error", err)
	return
}
_, _ = b.SendHTML("<b>hi</b>"+nav, msg.SenderID())
```

`Button.Variant` picks the accent: `ButtonDefault` uses the bot accent,
`ButtonSuccess` is green, `ButtonDanger` is red and `ButtonNeutral` is slate:

```go
bot.Button{Label: "next", Command: "/search --next", Variant: bot.ButtonSuccess}
```

An HTML reply can carry an interactive line chart built with `ChartHTML`. The
client draws it as an SVG chart with a tooltip (hover and tap) using its bot
SDK, which is loaded with the client; clients without that support show the
fallback text. `ChartHTML` validates the limits and escapes all text before
rendering:

```go
chart, err := b.ChartHTML(bot.ChartSpec{
	Labels: []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
	Series: []bot.ChartSeries{
		{Label: "High", Values: []float64{6, 7, 9, 8, 10, 9, 7}},
		{Label: "Low", Values: []float64{2, 1, 3, 4, 5, 4, 2}},
	},
	Unit: "°C",
})
if err != nil {
	logger.Fail("failed to render chart", "error", err)
	return
}
_, _ = b.SendHTML(chart, msg.SenderID())
```

A chart accepts 1–32 labels, 1–4 series with one finite value per label (within
±1e6), labels and series names up to 32 runes and a unit up to 8 runes.

A send reaches a user the bot has saved in the roster: the address of a
`GhostID` is what `/start` records for it. The bot acknowledges the text, HTML,
image and forwarded messages and the loggable controls of such a user itself,
so `SendAck` is for the cases a handler answers on its own; a content message
of anyone else is answered with the greeting that asks for `/start`, straight
to the peer of that message.

### Greetings

The greeting asks a user the bot does not know to start it: a stranger gets
"send /start" as the answer to a text, HTML or image message, delivered straight
to the peer of that message, and is not saved. The service messages of a
stranger (`ack`, `meet_request`, `meet_accept`, ...) are not greeted: a client
acknowledges every text it receives, and answering those acknowledgements would
loop. The outgoing greeting is throttled on its own, to one per minute per peer,
whether or not the bot enables `WithThrottle`.

A user the bot has saved in the roster is not greeted again — the text, HTML,
image and forwarded messages and the loggable controls of that user get an
acknowledgement instead. Replace the greeting text:

```go
b.SetGreetings("Hello! I am the news bot. Send /help to see what I can do.")
```

### Storage

`b.Database()` returns the underlying BadgerDB for your own keys — task queues,
scraped results, anything:

```go
db := b.Database()
```

## Pushing news to subscribers

A bot with news enabled publishes items to a *topic*; every subscriber of that
topic receives them, and their acknowledgement advances a per-user read cursor.
Each minute the news loop looks at the connected contacts of the roster and
delivers their unread items.

```go
b, err := bot.NewBot(ctx, "News", storagePath)
if err != nil {
	logger.Fail("failed to create the bot", "error", err)
	os.Exit(1)
}

b.WithNews().                // deliver news to connected subscribers
	WithConnectSubscribers() // keep a connection to the known subscribers

// A plain-text item on the topic "releases"; returns the event ID.
_, _ = b.PublishNews("releases", []byte("v0.2.0 is out"), false)

// An HTML item that expires after 30 days instead of being kept forever.
_, _ = b.PublishNewsWithTTL("releases", []byte("<b>v0.2.0</b> is out"), true,
	30*24*time.Hour)
```

Users subscribe with `/subscribe releases` and stop with
`/unsubscribe releases`; `/subscriptions` lists their topics. Without
`WithNews` the bot still stores subscriptions but never pushes anything.

## Logs

The SDK logs through the messenger logger and exposes it, so a bot never reaches
into the core for one:

```go
logger := sdk.NewLogger("my-bot")              // the component column of a record
logger.Success("started")                      // ✓ started
sdk.SetLogLevel(os.Getenv("GHOST_LOG_LEVEL"))  // the SDK obeys that level too
```

Set the level with `GHOST_LOG_LEVEL`:

```sh
GHOST_LOG_LEVEL=debug go run .   # info by default; debug adds the traces
```

## Packages

A bot imports these packages and no others: the core is a dependency of the SDK,
not of the bot.

| Package | Contents |
| --- | --- |
| `github.com/1buran/ghost-messenger-sdk` | `Init`, `Store`, `Roster` — store, identity, roster and host bootstrap; `Logger`, `NewLogger`, `SetLogLevel` — the logging of the process |
| `.../bot` | `Bot`, `NewBot`, commands, senders, button and chart HTML helpers, the run loop, news publishing, and `GhostMessage`, `GhostMessageType` with the message-type constants |
| `.../bot/handlers` | the command and message-type registry |
| `.../bot/news` | topic news publishing and delivery |
| `.../bot/pusher` | push tracking and the per-user read cursor |
| `.../bot/subscriptions` | per-user topic subscriptions |

Use `go doc` for the full API:

```sh
go doc github.com/1buran/ghost-messenger-sdk/bot
```

## Development

See [AGENTS.md](AGENTS.md) for the architecture, the conventions and the
`go.work` setup used to develop against a live `ghost-messenger` checkout, and
[CHANGELOG.md](CHANGELOG.md) for the release history.

```sh
go build ./...
go test ./...
golangci-lint run --fix
go run ./cmd/bot    # the example echo bot
```

## Continuous integration

CircleCI runs `golangci-lint` and the tests on pushes and pull requests; the
badge at the top of this file is the total coverage of the `test` job. A fresh
project needs three steps.

`.circleci/config.yml` is a setup pipeline: it diffs the push against `main`
with the `path-filtering` orb and continues into
`.circleci/continue-config.yml` (the jobs `lint` and `test`) only when a changed
file can affect them — a `*.go` file, a `*.txt` file (the templates are embedded
with `go:embed`), `go.mod`, `go.sum`, `.golangci.yml` or `.circleci/**`. A
docs-only push ends at the green setup job, so no credits are spent and the
coverage badge keeps its value.

**1. The project.** Add the repository in CircleCI and choose the config file of
the repository; the wizard has nothing else to set up.

**2. A key that reads the private core.** The checkout key CircleCI creates for
this project is a deploy key of `ghost-messenger-sdk` only, and a deploy key
cannot see another repository, so the jobs need one more SSH key that reaches
`github.com/1buran/ghost-messenger`:

```sh
ssh-keygen -t ed25519 -f ~/.ssh/ghost-core-ci -N '' -C 'circleci ghost-messenger-sdk'
```

Put `~/.ssh/ghost-core-ci.pub` into the deploy keys of the core
(`ghost-messenger` → Settings → Deploy keys, without write access), and the
private key into the project: Project Settings → SSH Keys → Add SSH Key,
hostname `github.com`. Your own GitHub key works as well, but only with the
GitHub OAuth app: with the GitHub App integration CircleCI offers additional and
deploy keys only. The `prepare` command of the config adds every key of the
project to the agent, rewrites GitHub to SSH and runs `git ls-remote` against
the core, so a missing key fails there and not inside `go mod download`.

**3. The badge.** Coverage lives in a secret gist rather than in a coverage
service: both repositories are private and the services that render such badges
need a public one. Create a GitHub token with the `gist` scope only, keep a
secret gist with a `coverage.json`, and add two variables in Project Settings →
Environment Variables:

- `GH_TOKEN` — the token (the core project can reuse the same one);
- `GIST_ID` — the id of the gist; it is not a secret, the badge URL names it.

The `test` job prints the total coverage, stores the HTML report as an artifact
and, on `main`, patches the gist; shields.io serves the badge from that JSON —
`brightgreen` from 80 %, `yellow` from 60 %, `red` below. Without the two
variables the step logs that it skips, and nothing else changes.

The status badge of the pipeline itself is optional and needs the
`circle-token` of the project in its URL (the embed code is in the project
settings): the status of a private repository is not public, so the same badge
without the token renders as a broken image.

Two things there look like a broken configuration and are not:

- `go mod download` names `https://github.com/...` in the log although the
  config rewrites GitHub to SSH. Go prints the URL it handed to git, and git
  applies the rewrite itself: the transport shows in the errors, not in the
  command line.
- `ERROR: Repository not found.` for the core means the key in the agent cannot
  read it — GitHub answers that way both for a repository that does not exist
  and for one the key is not authorized for.

## Tasks

These are tasks of [xc](https://github.com/joerdav/xc) runner. Release through
them, never by hand.

### release
Inputs: VERSION

Tag the release commit of `main` and publish it, after the `[Unreleased]`
entries have moved under the new version. The release body is the `CHANGELOG.md`
section of the version — what changed since the previous release — plus the
compare link to that release, so the page shows the changes. The task is
re-runnable: a tag or a release that is already there is kept, so a run
interrupted halfway is finished by running it again.

```
TAG="v${VERSION}"
if [ -n "$(git status --porcelain)" ]; then
    echo "❌ the tree is dirty, commit first"
    exit 1
fi
if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
    echo "ℹ️ the tag $TAG exists, keeping it"
else
    git tag "$TAG"
fi
git push origin main "$TAG"
# the body of the release: the CHANGELOG section of this version, then the
# compare link to the previous release
NOTES=$(mktemp)
awk -v tag="[$TAG]" '
    index($0, "## " tag) == 1 {inside=1; next}
    inside && index($0, "## [") == 1 {exit}
    inside && !started && $0 == "" {next}
    inside {started=1; print}
' CHANGELOG.md > "$NOTES"
PREV=$(git describe --tags --abbrev=0 --match 'v[0-9]*' "$TAG^" 2>/dev/null || true)
if [ -n "$PREV" ]; then
    printf '\n**Full Changelog**: https://github.com/1buran/ghost-messenger-sdk/compare/%s...%s\n' \
        "$PREV" "$TAG" >> "$NOTES"
fi
gh release view "$TAG" >/dev/null 2>&1 ||
    gh release create "$TAG" --title "$TAG" --notes-file "$NOTES"
rm -f "$NOTES"
echo "✅ $TAG released"
```

The module lives at the root of the repository, so the tag is what the module
proxy resolves for `go get`. A published tag is never moved: a fix needs a new
patch version.

## License

MIT — see [LICENSE](LICENSE).
