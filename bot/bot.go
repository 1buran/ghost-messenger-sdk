package bot

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	dht "github.com/libp2p/go-libp2p-kad-dht"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/libp2p/go-libp2p/p2p/discovery/routing"

	"github.com/microcosm-cc/bluemonday"

	"github.com/1buran/ghost-messenger/chat"
	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/node"
	"github.com/1buran/ghost-messenger/node/syncer/msgsync"
	"github.com/1buran/ghost-messenger/node/syncer/state"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/types"

	sdk "github.com/1buran/ghost-messenger-sdk"
	"github.com/1buran/ghost-messenger-sdk/bot/handlers"
	"github.com/1buran/ghost-messenger-sdk/bot/news"
	"github.com/1buran/ghost-messenger-sdk/bot/pusher"
	"github.com/1buran/ghost-messenger-sdk/bot/subscriptions"
)

const (
	roomPrefix = "ghost-room-bot-"

	// startCommand is the command that puts a user into the roster of the bot;
	// /stop takes the user and the data of that user out again.
	startCommand = "/start"

	// helloDelay is the minimum interval between two greetings to the same user,
	// and helloMaxUsers caps how many strangers the outgoing greeting tracks.
	// The greeting throttle is always on, unlike the incoming one (WithThrottle):
	// a client acknowledges every text it receives, and a greeting answered by
	// the ack of the previous greeting would never stop.
	helloDelay    = time.Minute
	helloMaxUsers = 10_000
)

// logger is the package logger, scoped with the "bot" component.
var logger = logging.New("bot")

var Policy = bluemonday.StrictPolicy()

type Bot struct {
	id   types.GhostID
	name string
	room string
	h    host.Host

	// accountKey is the bot's account/master key. The bot has no separate
	// account key: its node key is both the account and the master device key.
	accountKey crypto.PrivKey
	accountPub []byte

	// deviceListSent remembers peers that already received the bot's signed
	// device list in this process. Successful peers are never sent a list again;
	// failed peers are retried by the background announce loop. The pointer keeps
	// Bot copyable, as the Rutor bot embeds a value copy.
	deviceListSent *sync.Map

	roster sdk.Roster
	store  sdk.Store
	im     chat.Service
	rt     *routing.RoutingDiscovery
	kdht   *dht.IpfsDHT

	// p2p is the channel the chat service sends through; the bot also uses it
	// directly for the answers the roster cannot address (the greeting of a
	// stranger).
	p2p node.P2PChannel

	// auth verifies the device behind an incoming message and serves the bot
	// certificate to clients.
	auth *deviceAuth

	// msgProvider serves the bot's signed message log to account and contact
	// devices, so messages sent by the bot replicate like a regular client's.
	msgProvider *msgsync.Service

	// deviceList applies the signed account device lists of saved contacts.
	deviceList *devicelist.Model

	handlers *handlers.Handlers

	// options
	newsEnabled, connectSubscribers bool

	news   *news.Service
	pusher *pusher.Service
	subs   *subscriptions.Service

	hello string

	throttle      *throttler // throttle incoming messages
	notifier      *throttler // throttle outgoing messages
	helloThrottle *throttler // throttle outgoing greetings to strangers

	// stop is closed when the context passed to NewBot is done; the throttlers
	// stop their background goroutines on it.
	stop <-chan struct{}

	// admins is the set of account IDs that may see and run admin commands.
	admins map[types.GhostID]struct{}
}

// NewBot creates a bot with the given name and storage path. admins are the
// account IDs allowed to see and run admin commands; the bot does not persist
// the list and takes it from the caller on every start.
func NewBot(ctx context.Context, name, storagePath string, admins ...types.GhostID) (b *Bot, err error) {
	b = &Bot{
		name: name, room: roomPrefix + name, stop: ctx.Done(),
		deviceListSent: new(sync.Map),
		admins:         make(map[types.GhostID]struct{}, len(admins)),
	}
	for _, admin := range admins {
		b.admins[admin] = struct{}{}
	}

	var privKey crypto.PrivKey
	if b.id, privKey, b.h, b.roster, b.store, err = sdk.Init(ctx, storagePath); err != nil {
		return nil, err
	}
	b.accountKey = privKey
	if b.accountPub, err = crypto.MarshalPublicKey(privKey.GetPublic()); err != nil {
		return nil, fmt.Errorf("failed to marshal the bot account key: %w", err)
	}

	b.p2p = node.NewP2PChannel(b.h, privKey)
	if b.auth, err = newDeviceAuth(privKey, b.h, b.store, b.roster); err != nil {
		return nil, err
	}
	store, ok := b.store.(*storage.Storage)
	if !ok {
		return nil, errors.New("bot storage does not expose messages")
	}
	msgLog := store.MsgLog()
	b.im = chat.NewService(b.id, b.name, b.p2p, b.roster, time.Minute, sendEvents{},
		store, nil, types.PeerID(b.h.ID().String()), msgLog.Create)
	b.msgProvider, err = msgsync.New(
		msgLog.Load, state.NewDevices(store), b.auth, b.id,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create message sync provider: %w", err)
	}
	logger.Success("message sync provider ready")
	if b.deviceList, err = devicelist.NewModel(b.roster, b.store, b.im); err != nil {
		return nil, err
	}

	// basic commands:
	handlers := handlers.NewHandlers()
	handlers.SetType("/update", protocol.GhostBot_UPDATE,
		"update bot spec", "", Public, b.Meet)
	handlers.SetType("/subscribe", protocol.GhostBot_SUBSCRIBE,
		"subscribe to list of topics", "topics", Public, b.Subscribe)
	handlers.SetType("/unsubscribe", protocol.GhostBot_UNSUBSCRIBE,
		"unsubscribe from topics", "topics", Public, b.Unsubscribe)
	handlers.SetType("/subscriptions", protocol.GhostBot_SUBSCRIPTIONS,
		"list of subscriptions", "", Public, b.Subscriptions)
	handlers.SetType("/help", protocol.GhostBot_HELP,
		"list of commands", "", Public, b.Help)
	handlers.SetType(startCommand, protocol.GhostBot_START,
		"start the bot", "", Public, b.Start)
	handlers.SetType("/stop", protocol.GhostBot_STOP,
		"stop the bot", "", Public, b.Stop)

	// handle message types: only the ack is built in, the content messages are
	// acknowledged and a text handler is registered by the bot itself (SetReply).
	handlers.SetReplyOn(protocol.GhostMessage_ACK, b.OnAck)

	b.handlers = handlers

	// functionality:
	b.subs = subscriptions.NewService(b.store)
	b.pusher = pusher.NewService(b.store)
	b.news = news.NewService(b.store, b.subs, b.im, b.pusher)

	// default hello message
	b.hello = fmt.Sprintf(
		"Hello! I am %s bot. To start using me please send me the /start command.", b.name)

	// the greeting is throttled on its own and always, unlike the incoming
	// messages (WithThrottle), because a stranger is not tracked by that option.
	if b.helloThrottle, err = newThrottler(ctx.Done(), helloMaxUsers, helloDelay); err != nil {
		return nil, err
	}

	return b, nil
}

// SetGreetings replaces the message the bot sends to a user it does not know:
// the greeting asks the user to start the bot with /start. A user the bot has
// already saved in the roster gets an acknowledgement instead of the greeting.
func (b *Bot) SetGreetings(hello string) {
	b.hello = Policy.Sanitize(hello)
}

// SetCommand registers a bot command handler with the given access level.
// Admin commands are shown only to the bot admins and run only for them.
func (b *Bot) SetCommand(cmd, desc, arg string, access BotAccess, action handlers.Action) {
	b.handlers.Set(cmd, desc, arg, access, action)
}

// SetReply registers the handler of a message type, so a bot can answer
// messages the commands did not produce. A content message (text, HTML, image)
// is acknowledged after its handler, so the sender sees the delivery.
func (b *Bot) SetReply(typ GhostMessageType, action handlers.Action) {
	b.handlers.SetReplyOn(typ, action)
}

// IsAdmin reports whether account is in the bot's admin list.
func (b *Bot) IsAdmin(account types.GhostID) bool {
	_, ok := b.admins[account]
	return ok
}

// allowed reports whether account may run the command: public commands are
// open to every saved user, admin commands to the bot admins only.
func (b *Bot) allowed(cmd string, account types.GhostID) bool {
	return !b.handlers.IsAdmin(cmd) || b.IsAdmin(account)
}

func (b *Bot) handlersTemplateContext(admin bool) []map[string]string {
	all := b.handlers.AllCommands()
	info := make([]map[string]string, 0, len(all))
	for _, cmd := range all {
		if !admin && b.handlers.IsAdmin(cmd) {
			continue
		}
		info = append(info,
			map[string]string{"Cmd": cmd, "Arg": b.handlers.Arg(cmd),
				"Desc": b.handlers.Desc(cmd)})
	}
	return info
}

const throttledNotifyMessage = "You have been throttled!\n" +
	"Please wait some time before sending again."

// unsubscribedFarewell is the answer to /stop; it goes before the bot forgets
// the user, otherwise there is no address left to deliver it to.
const unsubscribedFarewell = "You have been unsubscribed, I will not bother you anymore ;("

func (b *Bot) handleThrottleError(ghostID types.GhostID, peerID peer.ID, err error) {
	switch {
	case errors.Is(err, errUserThrottled):
		// tell the user about throttling at most once per minute, not on every
		// refused message.
		if b.notifier.Allowed(ghostID) {
			b.answer(ghostID, peerID, throttledNotifyMessage)
		}
	case errors.Is(err, errMaxUsers):
		// b.throttle is not nil here: this handler runs only from the
		// throttled branch of handleStream.
		logger.Warn(err.Error(), "limit", b.throttle.maxUsers)
		// todo: notify the admins when the throttle map is full; the admin
		// privileges (broadcast to all users, incident notifications) are a
		// feature for the future, so the sending stays disabled for now.
		// msg := fmt.Sprintf("%v, limit: %d", err, b.throttle.maxUsers)
		// for _, admin := range b.admins {
		// 	if _, err := b.im.SendText(msg, admin); err != nil {
		// 		logger.Fail("failed to send message to admin", "error", err, "admin", admin)
		// 	}
		// }
	default:
		logger.Fail("unexpected throttle error", "error", err)
	}
}

func (b *Bot) handleStream(s network.Stream) {
	defer func() { _ = s.Close() }()

	peerID := s.Conn().RemotePeer()
	in, err := protocol.ReadEnvelope(protocol.IdleReader(s), peerID)
	if err != nil {
		logger.Fail("failed to read message from stream", "error", err)
		return
	}
	msg := in.Message
	if !domain.IsUUID(msg.GetId()) || msg.GetSenderId() == "" {
		logger.Fail("malformed packet", "peer", peerID)
		return
	}
	if err := b.auth.verify(in); err != nil {
		logger.Warn("failed to verify the sender device", "peer", peerID, "error", err)
		return
	}

	// The device list model verifies the signature against the pinned account
	// key, stores the certificates, blocks the removed devices and acknowledges
	// the message itself. The bot has no dispatcher, so the effect runs inline.
	if msg.GetType() == protocol.GhostMessage_DEVICE_LIST {
		if effect := b.deviceList.Update(in); effect != nil {
			effect()
		}
		return
	}

	// check when we know that the message is not malformed
	ghostID := msg.SenderID()
	if b.throttle != nil && !isDeliveryAck(msg.GetType()) {
		if err := b.throttle.Allow(ghostID); err != nil {
			b.handleThrottleError(ghostID, peerID, err)
			return
		}
	}

	if msg.GetType() == protocol.GhostMessage_MEET_REQUEST {
		b.acceptMeet(peerID)
		return
	}

	// The typed bot frames are the bot protocol: START records the sender,
	// STOP drops the user, SUBSCRIBE/UNSUBSCRIBE change the topic filter and
	// CUSTOM dispatches a bot-specific command. They are control data, so a
	// stranger gets neither a greeting nor an implicit roster entry.
	if msg.GetType() == protocol.GhostMessage_BOT {
		b.handleBotFrame(msg, ghostID, peerID)
		return
	}

	matched := ""
	if msg.GetType() == protocol.GhostMessage_TEXT {
		matched, _, _ = b.handlers.Match(msg.GetText())
		if matched == startCommand {
			if err := b.start(msg, ghostID, peerID); err != nil {
				logger.Fail("failed to add the user to the roster", "error", err)
				return
			}
			b.acknowledge(msg, ghostID, peerID)
			return
		}
	}

	// A user the bot has not saved gets the greeting that asks for /start and
	// nothing else: the bot answers the users that started it, and a stranger is
	// not stored (see joinOnStart). Only a content message is greeted: a client
	// acknowledges every text it receives, so answering that acknowledgement of
	// the greeting with another greeting would never stop — the /stop of a user
	// and the farewell that follows it used to start exactly that loop.
	if !b.roster.Saved(ghostID) {
		if contentType(msg.GetType()) {
			b.sendHello(ghostID, peerID)
		}
		return
	}
	if cmd := b.handlers.Get(matched); cmd != nil {
		if b.allowed(matched, ghostID) {
			cmd(msg) // command is known, run cmd handler
		} else {
			logger.Warn("admin command denied", "command", matched, "user", ghostID)
		}
		b.acknowledge(msg, ghostID, peerID)
		return
	}

	// Handle the other types of messages: the handler a bot registered with
	// SetReply runs first, the type without one is not an error.
	if replyOn := b.handlers.GetReplyFor(msg.GetType()); replyOn != nil {
		replyOn(msg)
	}

	// Acknowledge the message of a saved user, so the sender sees that it was
	// delivered and releases its queue entry. The bot keeps no incoming history
	// and ignores service controls, but the ACK stops the sender's retries.
	if needsAck(msg) {
		b.acknowledge(msg, ghostID, peerID)
	}
}

// handleBotFrame routes one typed bot protocol frame. START records the sender
// and publishes the manifest, STOP drops the user, SUBSCRIBE/UNSUBSCRIBE change
// the topic filter, and CUSTOM dispatches a bot-specific command by name.
func (b *Bot) handleBotFrame(msg *protocol.GhostMessage, ghostID types.GhostID, peerID peer.ID) {
	frame := BotFrame(msg)
	if frame == nil {
		return
	}

	switch frame.GetType() {
	case protocol.GhostBot_START:
		if err := b.start(msg, ghostID, peerID); err != nil {
			logger.Fail("failed to add the user to the roster", "error", err)
			return
		}
	case protocol.GhostBot_STOP:
		if !b.roster.Saved(ghostID) {
			return
		}
		b.Stop(msg)
	case protocol.GhostBot_SUBSCRIBE:
		if !b.roster.Saved(ghostID) {
			return
		}
		b.Subscribe(msg)
	case protocol.GhostBot_UNSUBSCRIBE:
		if !b.roster.Saved(ghostID) {
			return
		}
		b.Unsubscribe(msg)
	case protocol.GhostBot_SUBSCRIPTIONS:
		if !b.roster.Saved(ghostID) {
			return
		}
		b.Subscriptions(msg)
	case protocol.GhostBot_HELP:
		if !b.roster.Saved(ghostID) {
			return
		}
		b.Help(msg)
	case protocol.GhostBot_UPDATE:
		if !b.roster.Saved(ghostID) {
			return
		}
		b.Meet(msg)
	case protocol.GhostBot_CUSTOM:
		if !b.roster.Saved(ghostID) {
			return
		}
		name := frame.GetCommand().GetName()
		cmd := b.handlers.Get(name)
		if cmd == nil {
			return
		}
		if !b.allowed(name, ghostID) {
			logger.Warn("admin command denied", "command", name, "user", ghostID)
			return
		}
		cmd(msg)
	default:
		return
	}

	b.acknowledge(msg, ghostID, peerID)
}

// sendHello answers a stranger with the greeting that asks for /start, straight
// to the peer the message came from. The greeting is throttled on its own: the
// incoming throttle may be disabled, and every greeting is a text the client
// acknowledges, so without the limit a peer that repeats its message — or
// acknowledges the greeting — would turn it into a flood.
func (b *Bot) sendHello(ghostID types.GhostID, peerID peer.ID) {
	if !b.helloThrottle.Allowed(ghostID) {
		logger.Debug("greeting throttled", "user", ghostID)
		return
	}

	b.sendToPeer(peerID, b.hello)
}

// acknowledge confirms the delivery of a message of a saved user. The answer
// goes to the transport peer that delivered the message, not to the stored
// node of the contact. A failure is logged: the message itself is already
// handled.
func (b *Bot) acknowledge(msg *protocol.GhostMessage, ghostID types.GhostID, peerID peer.ID) {
	var err error
	if msg.GetType() == protocol.GhostMessage_EDIT {
		err = b.im.SendEditAck(msg.GetId(), types.PeerID(peerID.String()), ghostID)
	} else {
		err = b.im.SendAck(msg.GetId(), types.PeerID(peerID.String()), ghostID)
	}
	if err != nil {
		logger.Fail("failed to acknowledge the message", "error", err)
	}
}

// needsAck reports whether the message of a saved user expects a delivery
// acknowledgment. Content messages and the loggable controls (EDIT, DELETE,
// REACTION, REACTION_DELETE) are acknowledged even when the bot does not keep
// an incoming history: the ACK releases the sender's queue entry instead of
// retrying the message until it expires.
func needsAck(msg *protocol.GhostMessage) bool {
	switch msg.GetType() {
	case protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_FORWARD:
		return true
	case protocol.GhostMessage_SUBSCRIBE,
		protocol.GhostMessage_UNSUBSCRIBE:
		return domain.IsRoomName(msg.GetText())
	case protocol.GhostMessage_REACTION:
		return domain.IsUUID(msg.GetText()) && domain.IsReactionCode(string(msg.GetBlob()))
	case protocol.GhostMessage_REACTION_DELETE,
		protocol.GhostMessage_DELETE,
		protocol.GhostMessage_EDIT:
		return domain.IsUUID(msg.GetText())
	default:
		return false
	}
}

// isDeliveryAck reports whether a message is an automatic delivery
// acknowledgement of the client. The client acknowledges every delivered
// message it receives, so these frames must not consume the incoming throttle
// or trigger its notice after the bot's own reply.
func isDeliveryAck(typ protocol.GhostMessage_Type) bool {
	switch typ {
	case protocol.GhostMessage_ACK, protocol.GhostMessage_EDIT_ACK:
		return true
	default:
		return false
	}
}

// contentType reports whether a message of this type carries the content of the
// sender: the text, the HTML and the image messages. The service messages (ACK,
// the MEET handshake, SUBSCRIBE, UNSUBSCRIBE and BOT) drive the UI of the
// sender instead. A command is text, so it is content too.
func contentType(typ protocol.GhostMessage_Type) bool {
	switch typ {
	case protocol.GhostMessage_TEXT, protocol.GhostMessage_HTML, protocol.GhostMessage_IMAGE:
		return true
	default:
		return false
	}
}

// answer sends a text message to the user a stream message came from: through
// the chat service when the roster knows the user, and straight to the peer of
// the stream otherwise. A stranger is never saved (see joinOnStart), so the
// roster has no address for them and the chat service has nothing to send to —
// the throttle notice of a stranger goes over this path.
func (b *Bot) answer(ghostID types.GhostID, peerID peer.ID, text string) {
	if b.roster.Saved(ghostID) {
		if _, err := b.im.SendText(text, ghostID); err != nil {
			logger.Fail("failed to answer the user", "error", err)
		}
		return
	}

	b.sendToPeer(peerID, text)
}

// sendToPeer writes a text message to the peer the message came in from: the
// address is the authenticated peer of the stream, not the id the message
// claims to come from.
func (b *Bot) sendToPeer(peerID peer.ID, text string) {
	msg := protocol.NewTextMessage(b.id, protocol.GhostMessage_TEXT, text)
	logger.Debug("answering the peer", "peer", peerID)

	data, err := proto.Marshal(msg)
	if err != nil {
		logger.Fail("failed to marshal the message", "peer", peerID, "error", err)
		return
	}

	// the timeout matches the one the chat service sends with
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if err := b.p2p.Send(ctx, data, types.PeerID(peerID.String())); err != nil {
		logger.Fail("failed to send the message", "peer", peerID, "error", err)
	}
}

// start is the only place a client joins the bot roster: it records the sender,
// sends the bot device list (the certificate exchange) and answers with the
// MEET update and manifest. The typed START frame and the legacy text /start
// command share this path.
func (b *Bot) start(msg *protocol.GhostMessage, ghostID types.GhostID, peerID peer.ID) error {
	if err := b.joinOnStart(ghostID, peerID); err != nil {
		return err
	}
	go b.broadcastDeviceListTo(context.Background(), ghostID)
	go b.sendDeviceListToPeer(context.Background(), types.PeerID(peerID.String()))
	b.Start(msg)
	return nil
}

// joinOnStart records the sender of a /start message in the roster: the bot
// answers the users it has saved, and the GhostID of a peer the bot does not
// know has no peer address at all, so without the record /start has nowhere to
// send the manifest. Only /start joins the roster — a client stores every peer
// it meets because otherwise it has nobody to write to, while a bot would
// collect strangers — and /stop drops the contact with the rest of its data
// again. The node comes from the stream, and the account ID is the one
// protocol.Read has matched against that node.
func (b *Bot) joinOnStart(ghostID types.GhostID, peerID peer.ID) error {
	if b.roster.Saved(ghostID) {
		return nil
	}
	return b.roster.Add(ghostID, types.PeerID(peerID.String()), false)
}

// Database returns the underlying BadgerDB storage.
// Use it for bot needs: task queues, scraped site results, etc.
func (b *Bot) Database() *badger.DB { return b.store.Database() }

// InviteLink returns a shareable ghost://add link for the bot. The link carries
// the bot account ID, its account public key and the node clients can reach.
func (b *Bot) InviteLink() string {
	return identity.AccountInvite(b.id, b.accountPub, types.PeerID(b.h.ID().String()), b.name)
}

func (b *Bot) RunForever(ctx context.Context) {
	b.h.SetStreamHandler(protocol.BotProtocolID, b.handleStream)
	b.h.SetStreamHandler(protocol.ChatStreamID, b.handleStream)
	b.h.SetStreamHandler(protocol.DeviceControlStreamID, b.auth.handle)
	b.h.SetStreamHandler(protocol.SyncMessagesStreamID, b.msgProvider.Handle)

	b.kdht, b.rt = node.Announce(ctx, b.h)
	// todo: Announce may return nil rt on DHT init failure; nil-check before
	// KeepAnnouncing/StartSubscribersConnector or they will panic.

	b.KeepAnnouncing(ctx)
	go b.broadcastDeviceList(ctx)
	b.watchDeviceListConnections(ctx)

	if b.connectSubscribers {
		b.StartSubscribersConnector()
	}
	if b.newsEnabled {
		b.StartNews()
	}

	<-ctx.Done()
	logger.Info("context done, stopping")
	_ = b.h.Close()
	_ = b.store.Close()
}

// OnAck handles incoming Ack messages.
// The bot does not care about read confirmations except when tracking
// the progress of read news.
func (b *Bot) OnAck(msg *protocol.GhostMessage) {

	logger.Debug("ack received", "message", msg)

	// Ack on subscribe: // todo: change this to /start
	if user, err := b.subs.SubscribeConfirmation(msg.GetText()); err == nil {
		_, _ = b.im.SendText("You have been subscribed, I'll inform you about news!", user)
		return
	}

	// Ack on push:
	b.pusher.AckProcessing(msg.GetText())
}

func (b *Bot) WithNews() *Bot {
	b.newsEnabled = true
	return b
}

func (b *Bot) WithConnectSubscribers() *Bot {
	b.connectSubscribers = true
	return b
}

// WithThrottle limits the incoming messages: after an allowed message the user
// must wait delay before the bot accepts the next one, and maxUsers caps how
// many users are tracked at the same time. A user that stopped is forgotten
// after 10*delay. Without this option the bot does not limit incoming messages
// at all. Call it before RunForever.
func (b *Bot) WithThrottle(maxUsers int, delay time.Duration) (_ *Bot, err error) {
	if b.throttle, err = newThrottler(b.stop, maxUsers, delay); err != nil {
		return b, err
	}

	// the notifier keeps the "you are throttled" reply to one per minute, so a
	// spammer does not turn the notify into a second flood.
	if b.notifier, err = newThrottler(b.stop, maxUsers, time.Minute); err != nil {
		return b, err
	}
	return b, nil
}

func (b *Bot) StartNews() {
	logger.Success("starting news")

	go func() {
		for {
			// notify only subscribers
			for contact := range b.roster.All() {
				logger.Debug("loop over roster", "contact", contact.ID)
				// note: use peer.Decode instead of simple wrapping peer.ID(id)!
				p, err := peer.Decode(string(b.roster.PeerID(contact.ID)))
				if err != nil {
					logger.Fail("failed to decode peer id", "contact", contact.ID, "error", err)
				}
				if b.h.Network().Connectedness(p) == network.Connected {
					logger.Debug("peer connected, pushing news", "contact", contact.ID)
					// todo: one goroutine per connected peer per minute with no
					// concurrency limit and no ctx cancellation; add a semaphore
					// and make the loop stop on ctx.Done().
					go b.news.Fetch(contact.ID)
				}
			}
			time.Sleep(time.Minute) // todo: not interruptible by ctx
		}
	}()
}

// PublishNews saves news to the database and returns its event ID.
// Other goroutines may fetch the news later (see FetchNews) and send it to users.
func (b *Bot) PublishNews(topic string, content []byte, html bool) (string, error) {
	return b.news.Publish(topic, content, html)
}

// PublishNewsWithTTL saves news with a time-to-live and returns its event ID.
// A good default TTL is 30 days; keeping all news forever wastes storage space.
func (b *Bot) PublishNewsWithTTL(topic string, content []byte, html bool, ttl time.Duration) (id string, err error) {
	return b.news.PublishWithTTL(topic, content, html, ttl)
}
