# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [v0.14.0] - 2026-12-27

### Added

- `bot.ChartSpec`, `bot.ChartSeries` and `(*Bot).ChartHTML` render the inert
  markup of an interactive line chart for the core client: 1-32 labels, 1-4
  series with matching finite values and an optional unit, validated and
  escaped before rendering; the client draws it with its bot SDK and shows the
  fallback text otherwise.

### Changed

- The required core version is now v0.48.0, which renders the declarative bot
  charts built with `ChartHTML` in the web client.

### Fixed

- The incoming throttle skips the automatic client `ACK` and `EDIT_ACK`
  frames: acknowledging the bot's reply no longer consumes the delay or
  triggers the "You have been throttled" notice.

## [v0.13.0] - 2026-12-27

### Backward Incompatible Changes

- `bot.NewBot` accepts optional admin account IDs, and `(*Bot).SetCommand`,
  `handlers.Set` and `handlers.SetType` take a command access level.
  `handlers.Manifest` takes the viewer's admin flag.

### Added

- `bot.Public` and `bot.Admin` mark a command as available to every saved user
  or only to the bot admins. Admin-only commands appear in the manifest and
  `/help` only for the accounts passed to `NewBot`, are marked `ADMIN` in the
  manifest for the client's red shield accent, and are refused at runtime for
  every other sender; `(*Bot).IsAdmin` reports the admin status.

### Changed

- The required core version is now v0.47.0, which carries the command access
  levels in the bot manifest and renders admin commands grouped at the end of
  the web bot menu under an `ADMIN COMMANDS` heading in red with a
  `shield-cog-corner` icon.

## [v0.12.2] - 2026-12-27

### Changed

- The required core version is now v0.46.0, which deletes any direct-chat
  message on both sides and keeps a deleted placeholder when a DELETE arrives
  before the message.
- The example bot uses the client's CSS icon class (`gi gi-terminal`) instead
  of the removed Lucide `data-lucide` placeholder.

### Fixed

- Bots acknowledge `DELETE`, `EDIT`, `REACTION`, `REACTION_DELETE`, forwarded
  messages and valid subscribe controls of saved users: `EDIT` is answered with
  `EDIT_ACK` and the rest with `ACK`, so the core queue releases them instead
  of retrying until the TTL expires. The bot still keeps no incoming history.

## [v0.12.1] - 2026-12-21

### Changed

- The required core version is now v0.43.1 with updated Go and web
  dependencies; libp2p is updated to v0.55.0 and libp2p-kad-dht to v0.43.1.

## [v0.12.0] - 2026-12-15

### Added

- `bot.Button.Variant` and the `ButtonDefault`, `ButtonSuccess`, `ButtonDanger`
  and `ButtonNeutral` constants choose the accent color of a quick-command
  button.

### Changed

- The required core version is now v0.38.0, which adds the button accent
  variants.

## [v0.11.0] - 2026-12-15

### Added

- `bot.Button` and `(*Bot).ButtonsHTML` render validated quick-command buttons
  in HTML replies; a click sends the command as a typed bot command, like the
  bot menu.

### Changed

- The required core version is now v0.37.0, which allows bot HTML buttons in
  the sanitizer and the web client.

## [v0.10.0] - 2026-12-14

### Backward Incompatible Changes

- The required core version is now v0.35.0, which removes the v1 message
  envelope and the legacy `MEET = 1` type.

### Removed

- The deprecated `GhostMessageMeet` alias; use `GhostMessageMeetRequest` and
  the other explicit `MEET_*` constants.

## [v0.9.0] - 2026-12-14

### Backward Incompatible Changes

- The SDK adopts the typed bot protocol and requires core v0.34.0: the legacy
  base64 manifest, `GhostMessageSpec`, the text manifest template and the regex
  command matcher are removed.

### Added

- Typed bot protocol types and constants (`GhostBot`, `GhostBotType`,
  `BotManifest`, `BotCommand`, `GhostMessageBot` and `GhostBot*`), `BotFrame`
  and `CommandArgs`.
- `Bot` dispatches typed `START`, `STOP`, `SUBSCRIBE`, `UNSUBSCRIBE`,
  `SUBSCRIPTIONS`, `HELP`, `UPDATE` and `CUSTOM` frames to the registered
  handlers while legacy text commands keep working.
- `handlers.SetType` registers a mechanic and its frame type, `Manifest`
  builds the typed command menu, and `Match` resolves an exact command token.

### Changed

- `SendManifest` validates and sends the typed manifest frame; the bot
  advertises the typed bot protocol. The typed `START` frame and `/start`
  share one onboarding path: roster entry, device-list exchange, name update
  and manifest.
- Legacy text commands are matched as exact tokens, so `/subscriptions` is no
  longer shadowed by `/subscribe`.

### Removed

- `GhostMessageSpec`, the `commands.txt` manifest template and the
  regex-based command matcher.

## [v0.8.5] - 2026-12-13

### Fixed

- Keep `bot.Bot` copyable after adding the device-list deduplication state by
  storing that state behind a pointer.

## [v0.8.4] - 2026-12-13

### Fixed

- The bot retries its device-list announce when a peer connects and remembers
  devices that already received it; successful peers are never re-announced.

## [v0.8.3] - 2026-12-13

### Fixed

- The bot no longer sends its device list for arbitrary saved-contact frames;
  like the core master, it announces at startup and when `/start` accepts a new
  contact.

## [v0.8.2] - 2026-12-13

### Fixed

- Device-list broadcasts are limited to content messages, so a client's ACK no
  longer triggers another list and starts an endless feedback loop.

## [v0.8.1] - 2026-12-13

### Fixed

- The bot master now broadcasts its signed account device list to every known
  device of its contacts, so clients can verify replicated bot-origin msglog
  events and do not drop incoming bot messages.

### Changed

- The required core version is now v0.32.2.

## [v0.8.0] - 2026-12-13

### Added

- Bot outgoing messages are stored in the signed message log and served over
  `/ghost/sync/messages`, so they replicate to other devices of an account.

### Changed

- The required core version is now v0.32.1.

## [v0.7.0] - 2026-12-13

### Added

- `Bot.InviteLink` returns a shareable `ghost://add` link for the bot, so a
  client can add it without finding the bot in the global room.

## [v0.6.0] - 2026-12-13

### Backward Incompatible Changes

- The required core version is now v0.32.0. `sdk.Roster.Add` takes the explicit
  account ID and the contact node; the roster exposes `PeerIDs`, `AccountPub`
  and `PinAccount` instead of the v1-only `PeerAddressMatch`; the store exposes
  the device-certificate and device-list storage.
- The bot accepts only v2 senders: a message without a valid device certificate
  is dropped.

### Added

- The bot verifies the device certificate of a sender on demand, serves its own
  self-issued certificate, and applies signed account device lists, blocking a
  device removed from its account.

### Changed

- The bot acknowledges a message through the transport peer that delivered it;
  `SendAck` keeps its public signature and resolves the stored contact node.

## [v0.5.4] - 2026-11-23

### Changed

- The required core version is now v0.28.0; the bot notifier implements the
  file, delete and edit callbacks of the core chat service. File transfer is not
  exposed by the SDK yet.

## [v0.5.3] - 2026-11-11

### Changed

- The required core version is now v0.21.0.

### Fixed

- The bot notifier implements the reaction callbacks added in core v0.20, so
  the SDK builds against the current core again.

## [v0.5.2] - 2026-11-08

### Changed

- A successful news send moves the per-user read cursor at once; ACKs no
  longer move it. A lost or out-of-order ACK can no longer make the same
  event be sent every minute.
- Events whose ID is not newer than the cursor are skipped even when the
  event iterator yields them by their timestamp.

## [v0.5.1] - 2026-11-07

### Fixed

- The per-user read cursor only moves forward: an ACK of an older message that
  arrives after a newer one no longer rewinds it and makes the next fetch send
  the newer events again.
- A push is tracked even when the send reports an error, so the ACK of a message
  that was delivered before the stream failed still advances the read cursor.
- A fetch already running for a user is skipped, so the minute loop cannot run
  two deliveries from the same cursor in parallel.

## [v0.5.0] - 2026-11-07

### Backward Incompatible Changes

- The required `github.com/1buran/ghost-messenger` version is now `v0.18.1`.
  `sdk.Roster.Delete` returns an error, and `bot.GhostMessageMeet` is deprecated
  in favor of the explicit `MEET_*` message types.
- A bot answers `MEET_REQUEST` with `MEET_ACK` and `MEET_ACCEPT`; `/start` and
  `/update` send `MEET_UPDATE` instead of the legacy `MEET`. The legacy
  handshake is not completed for old clients.

### Added

- `bot.GhostMessageMeetRequest`, `bot.GhostMessageMeetAccept`,
  `bot.GhostMessageMeetDecline`, `bot.GhostMessageMeetUpdate` and
  `bot.GhostMessageMeetAck`.

### Changed

- The bot runtime follows the current core API: the chat notifier reports
  forwards and failed sends, `chat.NewService` receives the optional message
  store, frames are marshaled before `P2PChannel.Send`, and streams use
  `protocol.IdleReader`.

## [v0.4.2] - 2026-10-01

### Changed

- The bot logs the chat notifications itself instead of building the client SSE
  pipeline. A bot has no UI, so the `chat.Notifier` of a bot is now a small
  logger in the SDK, and the SDK no longer depends on the core `sse` and `core`
  packages (nor starts a dispatcher goroutine for a UI that is not there). The
  behaviour is unchanged: those notifications were only traced at Debug before.

## [v0.4.1] - 2026-10-01

### Changed

- The greeting of a stranger is throttled on its own: the bot sends it at most
  once per minute per peer, independent of `WithThrottle`. A client acknowledges
  every text it receives, so without the limit a peer that repeats its message
  turns the greeting into a flood.

### Fixed

- The greeting no longer answers the service messages of a stranger. A client
  acknowledges every text it receives, so the bot answered the acknowledgement
  of its own greeting with another greeting, endlessly: `/stop` makes the client
  acknowledge the unsubscribe control and the farewell after the bot has already
  forgotten the user, and the bot greeted those acks. Only a content message
  (text, HTML, image) of a stranger gets the greeting now; its service messages
  are left alone.

## [v0.4.0] - 2026-10-01

### Backward Incompatible Changes

- The bot no longer answers a text message with the greeting. The greeting
  answers a user the bot has not saved in the roster only, and a message of a
  user the bot has saved gets an acknowledgement instead; a bot that replied to
  text registers its own handler with `SetReply(bot.GhostMessageText, ...)`.

### Changed

- A text, HTML or image message of a user the bot has saved in the roster is
  answered with an ACK, so the sender sees that the message was delivered. A
  handler registered for the message type runs before the ACK; without a handler
  the bot just acknowledges the message. A recognized command is text too, so it
  is acknowledged after its reply. The service messages (`ack`, `meet`,
  `subscribe`, `unsubscribe`, `spec`) drive the UI of the sender and get no ACK.

### Removed

- `bot.Bot.Greetings` and `bot.Bot.OnTextMessage`: the greeting is not a reply
  to a text message anymore, and the bot sends it to a stranger itself.
  `SetGreetings` still replaces the text of that greeting.

## [v0.3.1] - 2026-09-30

### Added

- Continuous integration on CircleCI: a setup pipeline
  (`.circleci/config.yml`) runs `golangci-lint` and the tests
  (`.circleci/continue-config.yml`) on every push and pull request that touches
  a `*.go` or `*.txt` file, `go.mod`, `go.sum`, `.golangci.yml` or the CI config
  itself, so a docs-only push stops at the setup job. The modules of the private
  core are fetched over SSH, the HTML coverage report is stored as a build
  artifact, and on `main` the total percentage is published to a secret gist
  that feeds the coverage badge in the README.
- `pusher.Service.DeleteLastRead(user)` drops the read cursor of a user; the bot
  calls it on `/stop`, so a later subscription of the same user does not resume
  the cursor of the previous visit.
- `pusher.Service.DeletePushes(user)` drops the pushes of a user that are still
  waiting for an ack; the bot calls it on `/stop`, so an ack that arrives later
  does not restore the read cursor of a user the bot has forgotten.
- `subscriptions.Service.DeleteSubscribeNotifies(user)` drops the subscribe
  notifications of a user that are still waiting for an ack; the bot calls it on
  `/stop`, so the records of the users that come and go do not pile up in the
  database of a long-lived bot.

### Removed

- `subscriptions.Service.RegisterUnsubscribeNotify` and
  `subscriptions.Service.UnsubscribeConfirmation`: `/stop` says goodbye before it
  forgets the user, so a confirmation that arrives later has no address left to
  be delivered to.

### Fixed

- A bot answers the first `/start` of a user it has not saved. The roster held
  no peer address for such a user, so `/start` sent the manifest to the peer ID
  the bot could not resolve (the empty string) — and stored that empty address
  as a contact: a new client received no spec at all, and the roster grew a
  bogus entry. The bot now records the peer the message came from when `/start`
  arrives, and there only: any other message from an unknown user gets the
  greeting that asks for `/start`, delivered straight to the peer of the message,
  so a bot does not collect the strangers that write to it (a client keeps them
  all — otherwise it has nobody to write to). The notice about a refused message
  goes the same direct way, so a stranger that is throttled learns about it too.
  `/stop` sends the unsubscribe control and the farewell while the address is
  still known, and then drops everything the bot holds about the user: the
  contact, the subscriptions, the notifications and the pushes that were waiting
  for an ack, and the read cursor.

## [v0.3.0] - 2026-09-29

### Backward Incompatible Changes

- `bot.NewBot` returns `(*Bot, error)` instead of `*Bot`: a bot no longer starts
  from a half-initialized SDK, and the caller handles the failure (the
  constructor used to panic). The example bot shows the new call.

### Added

- `bot.WithThrottle(maxUsers, delay)` limits the incoming messages: after an
  allowed message the same user waits `delay` before the bot accepts the next
  one, and `maxUsers` caps how many users are tracked at once. The records of
  the users that stopped are dropped after ten delays, so the cap is about the
  users seen recently rather than about the lifetime of the process. A throttled
  user is told about it at most once per minute. Without the option the bot does
  not limit the incoming messages at all.

### Fixed

- The `/html` command of the example bot passes the markup and the recipient to
  `SendHTML` in the right order: it used to send the sender ID as the HTML and
  the markup as the recipient. The example reports its start-up failures through
  `sdk.NewLogger` instead of the standard `log` package, and embeds the bot by
  pointer rather than copying it.

## [v0.2.0] - 2026-09-28

### Added

- A bot imports the SDK and nothing else. `sdk.Logger`, `sdk.NewLogger` and
  `sdk.SetLogLevel` expose the logging of the process, and `bot.GhostMessage`,
  `bot.GhostMessageType` with the `GhostMessage*` constants expose the message a
  handler receives. The example bot demonstrates it: it no longer imports the
  core.

## [v0.1.0] - 2026-09-28

### Backward Incompatible Changes

- The SDK is a standalone module now: `github.com/1buran/ghost-messenger/ghost/sdk`
  and its `bot`, `handlers`, `news`, `pusher` and `subscriptions` subpackages no
  longer resolve. Import `github.com/1buran/ghost-messenger-sdk` and its `bot/...`
  subpackages instead, and add the new module to `go.mod`.
- The module requires the messenger core `github.com/1buran/ghost-messenger` at
  `v0.3.0`: the core moved to the root of its repository, so its version is a
  plain tag now and the path-prefixed `ghost/v0.2.0` is history. That repository
  is private, so a consumer needs `GOPRIVATE=github.com/1buran/*` and a git
  credential; the guide in `AGENTS.md` spells it out.

### Added

- The root package `sdk` with `sdk.Init`, which opens the BadgerDB store, loads
  or creates the node key, derives the `types.GhostID`, builds the roster and
  starts the libp2p host in one call, plus the narrow `sdk.Store` and
  `sdk.Roster` interfaces it exposes to consumers.
- `bot.NewBot` and the bot runtime: the command registry, message-type replies,
  text, HTML and acknowledgement senders, the greetings message and
  `RunForever`, which announces the bot in the global room and its own room and
  serves the bot and chat streams.
- The built-in commands `/start`, `/stop`, `/help`, `/update`, `/subscribe`,
  `/unsubscribe` and `/subscriptions`.
- `SetCommand` and `SetReply` to register custom commands and handlers for an
  incoming `protocol.GhostMessage_Type`.
- `SetGreetings` to replace the default "send /start" reply, and `Database` to
  reach the underlying BadgerDB for bot-specific keys.
- `bot/handlers`: the command and reply registry (`Set`, `SetReplyOn`, `Regex`,
  `Get`, `GetReplyFor`, `AllCommands`, `Desc`, `Arg`).
- `bot/news`: `Publish` and `PublishWithTTL` to store topic news, and `Fetch`,
  which delivers the unread items of every subscribed topic to a user (capped at
  five text and five HTML items per topic per minute).
- `bot/pusher`: push tracking with a short TTL and the per-user read cursor that
  an acknowledgement advances.
- `bot/subscriptions`: topic subscriptions per user, bulk removal and the
  subscribe/unsubscribe confirmations.
- `WithNews` and `WithConnectSubscribers` to enable news delivery and the
  subscribers connector, and `PublishNews` / `PublishNewsWithTTL` on the bot.
- `cmd/bot`: the echo bot example (`/ping`, `/html` and an echo reply to every
  text message) and the only `main` in the module.
- The embedded `bot/templates` for the `/help` output and the bot command
  manifest.
- `GHOST_LOG_LEVEL` controls the bot log level: `info` by default, `debug`
  enables the trace records.

### Changed

- Logging goes through `ghost/logging` instead of the standard `log` package, so
  the bot's records reach the console and the UI log tab in the messenger
  format and obey `GHOST_LOG_LEVEL`. `Success`/`Fail` carry the ✓/✕ prefixes;
  high-frequency traces moved to `Debug` and transient failures to `Warn`.
- Each package scopes its records with its component (`bot`, `news`, `pusher`),
  and the SDK root logs as `init`.
