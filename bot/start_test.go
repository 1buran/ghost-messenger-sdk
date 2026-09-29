package bot

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/node"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage/peers"
	"github.com/1buran/ghost-messenger/types"
)

// newTestBot creates a bot on a temporary storage and registers the stream
// handlers of RunForever, without the DHT announce: a test talks to it over a
// direct connection.
func newTestBot(t *testing.T, name string) *Bot {
	t.Helper()

	b, err := NewBot(t.Context(), name, t.TempDir())
	if err != nil {
		t.Fatalf("❌ failed to create the bot: %v", err)
	}
	t.Cleanup(func() {
		_ = b.h.Close()
		_ = b.store.Close()
	})

	b.h.SetStreamHandler(protocol.BotID, b.handleStream)
	b.h.SetStreamHandler(protocol.StreamID, b.handleStream)

	return b
}

// testClient is a peer that talks to a bot: it has its own identity, sends text
// messages and records the answers of the bot.
type testClient struct {
	host host.Host
	priv crypto.PrivKey
	id   types.GhostID

	received chan *protocol.GhostMessage
	errs     chan error
}

func newTestClient(t *testing.T) *testClient {
	t.Helper()

	priv, _, err := crypto.GenerateKeyPair(crypto.Ed25519, 0)
	if err != nil {
		t.Fatalf("❌ failed to generate the client key: %v", err)
	}

	h, err := node.NewHost(priv, false)
	if err != nil {
		t.Fatalf("❌ failed to create the client host: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	c := &testClient{
		host:     h,
		priv:     priv,
		id:       peers.EncryptPeerID(types.PeerID(h.ID().String())),
		received: make(chan *protocol.GhostMessage, 8),
		errs:     make(chan error, 8),
	}

	// the client accepts any sender: it is the bot that is under test here.
	h.SetStreamHandler(protocol.StreamID, func(s network.Stream) {
		defer func() { _ = s.Close() }()

		msg, err := protocol.Read(s, s.Conn().RemotePeer(),
			func(peer.ID, string) bool { return true })
		if err != nil {
			c.errs <- err
			return
		}
		c.received <- msg
	})

	return c
}

func (c *testClient) connect(t *testing.T, b *Bot) {
	t.Helper()

	info := peer.AddrInfo{ID: b.h.ID(), Addrs: b.h.Addrs()}
	if err := c.host.Connect(t.Context(), info); err != nil {
		t.Fatalf("❌ failed to connect the client to the bot: %v", err)
	}
}

func (c *testClient) sendText(t *testing.T, b *Bot, text string) {
	t.Helper()

	msg := protocol.NewTextMessage(c.id, protocol.GhostMessage_TEXT, text)
	to := types.PeerID(b.h.ID().String())
	if err := node.NewP2PChannel(c.host, c.priv).Send(t.Context(), msg, to); err != nil {
		t.Fatalf("❌ failed to send %q: %v", text, err)
	}
}

func (c *testClient) waitFor(t *testing.T, typ protocol.GhostMessage_Type) *protocol.GhostMessage {
	t.Helper()

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-c.received:
			if msg.GetType() == typ {
				return msg
			}
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-timeout:
			t.Fatalf("❌ the bot did not send a %s message", typ)
		}
	}
}

// rosterIDs returns the contacts of the bot, for assertions.
func rosterIDs(b *Bot) []types.GhostID {
	var ids []types.GhostID
	for contact := range b.roster.All() {
		ids = append(ids, contact.ID)
	}
	return ids
}

// waitUntil polls a condition of the bot: the stream handler runs in its own
// goroutine, so a test cannot read the result right after the client sends.
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("❌ the bot did not %s", what)
}

// TestStartSendsTheManifestToAnUnknownClient covers the first contact: a client
// the bot has never seen sends /start, and the bot answers with its spec.
func TestStartSendsTheManifestToAnUnknownClient(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")

	msg := c.waitFor(t, protocol.GhostMessage_SPEC)

	spec, err := base64.StdEncoding.DecodeString(msg.GetText())
	if err != nil {
		t.Fatalf("❌ the manifest is not base64: %v", err)
	}
	if !domain.IsSpec(spec) {
		t.Fatalf("❌ the manifest is not a valid spec: %q", spec)
	}

	if got, want := b.roster.PeerID(c.id), types.PeerID(c.host.ID().String()); got != want {
		t.Fatalf("❌ the bot did not record the address of the client: got %q, want %q", got, want)
	}

	// the roster holds the client only: the bot used to save the peer id it
	// could not resolve, and the hash of the empty string is a contact too.
	if ids := rosterIDs(b); len(ids) != 1 || ids[0] != c.id {
		t.Fatalf("❌ the roster is %q, want the client %q alone", ids, c.id)
	}
}

// TestTextOfAStrangerIsGreetedAndNotSaved covers the difference between a bot
// and a client: the client keeps every peer it meets, the bot remembers only
// the users that asked it to start with /start. A stranger gets the greeting
// that asks for /start, delivered to the peer of the message that came in, and
// is not stored.
func TestTextOfAStrangerIsGreetedAndNotSaved(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "hello")

	msg := c.waitFor(t, protocol.GhostMessage_TEXT)
	if !strings.Contains(msg.GetText(), startCommand) {
		t.Fatalf("❌ the greeting is %q, want the %s hint", msg.GetText(), startCommand)
	}

	if ids := rosterIDs(b); len(ids) != 0 {
		t.Fatalf("❌ the roster is %q, want it empty: the bot must not keep strangers", ids)
	}
}

// TestStopForgetsTheUser covers the other end: /stop takes the contact of the
// user and the rest of the data about the user with it.
func TestStopForgetsTheUser(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_SPEC)

	if err := b.subs.Subscribe(c.id, "releases"); err != nil {
		t.Fatalf("❌ failed to subscribe the client: %v", err)
	}
	if err := b.pusher.UpdateLastRead(c.id, "event-1"); err != nil {
		t.Fatalf("❌ failed to move the read cursor: %v", err)
	}

	c.sendText(t, b, "/stop")

	waitUntil(t, "forget the user", func() bool { return !b.roster.Saved(c.id) })

	if ids := rosterIDs(b); len(ids) != 0 {
		t.Fatalf("❌ the roster is %q, want it empty", ids)
	}
	if topics, err := b.subs.Subscriptions(c.id); err != nil || len(topics) != 0 {
		t.Fatalf("❌ the subscriptions are %q (err %v), want none", topics, err)
	}
	if cursor, err := b.pusher.LastRead(c.id); err != nil || cursor != nil {
		t.Fatalf("❌ the read cursor is %q (err %v), want none", cursor, err)
	}

	// the user may come back: /start records the contact and the address again
	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_SPEC)
	if !b.roster.Saved(c.id) {
		t.Fatalf("❌ the bot did not record the returning user %q", c.id)
	}
}
