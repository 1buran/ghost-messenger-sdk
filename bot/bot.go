package bot

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/dgraph-io/badger/v4"

	dht "github.com/libp2p/go-libp2p-kad-dht"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/libp2p/go-libp2p/p2p/discovery/routing"

	"github.com/microcosm-cc/bluemonday"

	"github.com/1buran/ghost-messenger/chat"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/node"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/sse"
	"github.com/1buran/ghost-messenger/types"

	sdk "github.com/1buran/ghost-messenger-sdk"
	"github.com/1buran/ghost-messenger-sdk/bot/handlers"
	"github.com/1buran/ghost-messenger-sdk/bot/news"
	"github.com/1buran/ghost-messenger-sdk/bot/pusher"
	"github.com/1buran/ghost-messenger-sdk/bot/subscriptions"
)

const (
	roomPrefix = "ghost-room-bot-"
)

// logger is the package logger, scoped with the "bot" component.
var logger = logging.New("bot")

var Policy = bluemonday.StrictPolicy()

type Bot struct {
	id       types.GhostID
	name     string
	room     string
	h        host.Host
	roster   sdk.Roster
	store    sdk.Store
	im       chat.Service
	bus      *sse.Bus
	dispatch *core.Dispatcher
	rt       *routing.RoutingDiscovery
	kdht     *dht.IpfsDHT

	known    *regexp.Regexp
	handlers *handlers.Handlers

	// options
	newsEnabled, connectSubscribers bool

	news   *news.Service
	pusher *pusher.Service
	subs   *subscriptions.Service

	hello string
}

func NewBot(ctx context.Context, name, storagePath string) *Bot {
	b := &Bot{name: name, room: roomPrefix + name}

	var err error
	var privKey crypto.PrivKey
	if b.id, privKey, b.h, b.roster, b.store, err = sdk.Init(ctx, storagePath); err != nil {
		// todo: don't panic in an SDK constructor; return (*Bot, error) instead.
		panic(err)
	}

	b.dispatch = core.NewDispatcher()
	b.dispatch.RegisterConsumer(&sse.SSEMessage{})
	go b.dispatch.Run(ctx)
	b.bus = sse.NewBus(b.dispatch)

	b.im = chat.NewService(b.id, b.name, node.NewP2PChannel(b.h, privKey), b.roster, time.Minute, b.bus)

	// basic commands:
	handlers := handlers.NewHandlers()
	handlers.Set("/update", "update bot spec", "", b.Meet)
	handlers.Set("/subscribe", "subscribe to list of topics", "topics", b.Subscribe)
	handlers.Set("/unsubscribe", "unsubscribe from topics", "topics", b.Unsubscribe)
	handlers.Set("/subscriptions", "list of subscriptions", "", b.Subscriptions)
	handlers.Set("/help", "list of commands", "", b.Help)
	handlers.Set("/start", "start the bot", "", b.Start)
	handlers.Set("/stop", "stop the bot", "", b.Stop)

	// handle message types:
	handlers.SetReplyOn(protocol.GhostMessage_TEXT, b.OnTextMessage)
	handlers.SetReplyOn(protocol.GhostMessage_ACK, b.OnAck)

	b.handlers = handlers
	b.known = handlers.Regex()

	// functionality:
	b.subs = subscriptions.NewService(b.store)
	b.pusher = pusher.NewService(b.store)
	b.news = news.NewService(b.store, b.subs, b.im, b.pusher)

	// default hello message
	b.hello = fmt.Sprintf(
		"Hello! I am %s bot. To start using me please send me the /start command.", b.name)
	return b
}

// SetGreetings register a text message with bot repolys on any incoming text message.
func (b *Bot) SetGreetings(hello string) {
	b.hello = Policy.Sanitize(hello)
}

// Greetings sends the greetings to user.
func (b *Bot) Greetings(msg *protocol.GhostMessage) (string, error) {
	user := msg.SenderID()
	return b.im.SendText(b.hello, user)
}

// SetCommand registers a bot command handler.
func (b *Bot) SetCommand(cmd, desc, arg string, action handlers.Action) {
	b.handlers.Set(cmd, desc, arg, action)
	b.known = b.handlers.Regex()
}

// SetReply registers the handler of a message type, so a bot can answer
// messages the commands did not produce.
func (b *Bot) SetReply(typ GhostMessageType, action handlers.Action) {
	b.handlers.SetReplyOn(typ, action)
}

func (b *Bot) OnTextMessage(msg *protocol.GhostMessage) {
	if _, err := b.Greetings(msg); err != nil {
		logger.Fail("failed to send greetings", "error", err)
	}
}

func (b *Bot) listenSSEBus() {
	go func() {
		for msg := range sse.SSEMEssageBus {
			logger.Debug("sse event", "message", string(msg.Bytes()))
		}
	}()
}

func (b *Bot) handlersTemplateContext() []map[string]string {
	all := b.handlers.AllCommands()
	info := make([]map[string]string, 0, len(all))
	for _, cmd := range all {
		info = append(info,
			map[string]string{"Cmd": cmd, "Arg": b.handlers.Arg(cmd),
				"Desc": b.handlers.Desc(cmd)})
	}
	return info
}

func (b *Bot) handleStream(s network.Stream) {
	defer func() { _ = s.Close() }()

	peerID := s.Conn().RemotePeer()
	msg, err := protocol.Read(s, peerID, b.roster.PeerAddressMatch)
	if err != nil {
		logger.Fail("failed to read message from stream", "error", err)
		return
	}

	if msg.GetType() == protocol.GhostMessage_TEXT {
		if cmd := b.handlers.Get(b.known.FindString(msg.GetText())); cmd != nil {
			cmd(msg) // command is known, run cmd handler
			return
		}
	}

	// handle other type of messages:
	replyOn := b.handlers.GetReplyFor(msg.GetType())
	if replyOn != nil {
		replyOn(msg)
	}
}

// Database returns the underlying BadgerDB storage.
// Use it for bot needs: task queues, scraped site results, etc.
func (b *Bot) Database() *badger.DB { return b.store.Database() }

func (b *Bot) RunForever(ctx context.Context) {
	b.listenSSEBus()

	b.h.SetStreamHandler(protocol.BotID, b.handleStream)
	b.h.SetStreamHandler(protocol.StreamID, b.handleStream)

	b.kdht, b.rt = node.Announce(ctx, b.h)
	// todo: Announce may return nil rt on DHT init failure; nil-check before
	// KeepAnnouncing/StartSubscribersConnector or they will panic.

	b.KeepAnnouncing(ctx)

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

	// Ack on unsubscribe: // todo: change this to /stop
	if user, err := b.subs.UnsubscribeConfirmation(msg.GetText()); err == nil {
		_, _ = b.im.SendText("You have been unsubscribed, I will not bother you anymore ;(", user)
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
