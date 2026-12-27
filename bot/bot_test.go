package bot

import (
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node"
	"github.com/1buran/ghost-messenger/node/device"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/types"
)

// newTestBot creates a bot on a temporary storage and registers the stream
// handlers of RunForever, without the DHT announce: a test talks to it over a
// direct connection.
func newTestBot(t *testing.T, name string, admins ...types.GhostID) *Bot {
	t.Helper()

	b, err := NewBot(t.Context(), name, t.TempDir(), admins...)
	if err != nil {
		t.Fatalf("❌ failed to create the bot: %v", err)
	}
	t.Cleanup(func() {
		_ = b.h.Close()
		_ = b.store.Close()
	})

	b.h.SetStreamHandler(protocol.BotProtocolID, b.handleStream)
	b.h.SetStreamHandler(protocol.ChatStreamID, b.handleStream)
	b.h.SetStreamHandler(protocol.DeviceControlStreamID, b.auth.handle)
	b.h.SetStreamHandler(protocol.SyncMessagesStreamID, b.msgProvider.Handle)

	return b
}

// testClient is a peer that talks to a bot: it has its own identity, sends text
// messages and records the answers of the bot.
type testClient struct {
	host    host.Host
	priv    crypto.PrivKey
	id      types.GhostID
	account crypto.PrivKey
	cert    *protocol.GhostDeviceCert
	control *device.Service

	received chan *protocol.GhostMessage
	errs     chan error
}

func newTestClient(t *testing.T) *testClient {
	t.Helper()

	accountPriv, _, err := crypto.GenerateKeyPair(crypto.Ed25519, 0)
	if err != nil {
		t.Fatalf("❌ failed to generate the client account key: %v", err)
	}
	return newTestClientFor(t, accountPriv)
}

// newTestClientFor creates another device of the given account, so a test can
// model a multi-device account. The account key is separate from the device
// key, so the account ID differs from the GhostID the transport peer would
// derive: the bot must verify the device certificate of the sender.
func newTestClientFor(t *testing.T, accountPriv crypto.PrivKey) *testClient {
	t.Helper()

	priv, _, err := crypto.GenerateKeyPair(crypto.Ed25519, 0)
	if err != nil {
		t.Fatalf("❌ failed to generate the client device key: %v", err)
	}

	h, err := node.NewHost(priv, false)
	if err != nil {
		t.Fatalf("❌ failed to create the client host: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	accountID, err := identity.AccountID(accountPriv.GetPublic())
	if err != nil {
		t.Fatalf("❌ failed to derive the client account id: %v", err)
	}

	cert, err := identity.IssueCert(accountPriv, priv.GetPublic(), "test", false, time.Now())
	if err != nil {
		t.Fatalf("❌ failed to issue the client device cert: %v", err)
	}
	control, err := device.NewService(h, cert)
	if err != nil {
		t.Fatalf("❌ failed to create the client device service: %v", err)
	}
	h.SetStreamHandler(protocol.DeviceControlStreamID, control.Handle)

	c := &testClient{
		host:     h,
		priv:     priv,
		id:       accountID,
		account:  accountPriv,
		cert:     cert,
		control:  control,
		received: make(chan *protocol.GhostMessage, 8),
		errs:     make(chan error, 8),
	}

	// the client accepts any sender: it is the bot that is under test here.
	h.SetStreamHandler(protocol.ChatStreamID, func(s network.Stream) {
		defer func() { _ = s.Close() }()

		in, err := protocol.ReadEnvelope(protocol.IdleReader(s), s.Conn().RemotePeer())
		if err != nil {
			c.errs <- err
			return
		}
		if err := protocol.VerifyTransport(in); err != nil {
			c.errs <- err
			return
		}
		c.received <- in.Message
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

// send writes a message to the bot over a direct connection.
func (c *testClient) send(t *testing.T, b *Bot, msg *protocol.GhostMessage) {
	t.Helper()

	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("❌ failed to marshal %q: %v", msg.GetText(), err)
	}

	to := types.PeerID(b.h.ID().String())
	if err := node.NewP2PChannel(c.host, c.priv).Send(t.Context(), data, to); err != nil {
		t.Fatalf("❌ failed to send %q: %v", msg.GetText(), err)
	}
}

func (c *testClient) sendText(t *testing.T, b *Bot, text string) *protocol.GhostMessage {
	t.Helper()

	msg := protocol.NewTextMessage(c.id, protocol.GhostMessage_TEXT, text)
	c.send(t, b, msg)
	return msg
}

// sendBot sends one typed bot protocol frame to the bot.
func (c *testClient) sendBot(t *testing.T, b *Bot, frame *protocol.GhostBot) *protocol.GhostMessage {
	t.Helper()

	msg, err := protocol.NewBotMessage(c.id, frame)
	if err != nil {
		t.Fatalf("❌ failed to build a bot frame: %v", err)
	}
	c.send(t, b, msg)
	return msg
}

// sendAck acknowledges a message the bot sent, like a real client does for
// every text it receives.
func (c *testClient) sendAck(t *testing.T, b *Bot, msgID string) *protocol.GhostMessage {
	t.Helper()

	msg := protocol.NewTextMessage(c.id, protocol.GhostMessage_ACK, msgID)
	c.send(t, b, msg)
	return msg
}

// sendDeviceList issues an account-signed device list and sends it to the bot.
func (c *testClient) sendDeviceList(
	t *testing.T,
	b *Bot,
	version uint64,
	certs ...*protocol.GhostDeviceCert,
) *protocol.GhostMessage {
	t.Helper()

	list, err := devicelist.IssueDeviceList(c.account, certs, version)
	if err != nil {
		t.Fatalf("❌ failed to issue the device list: %v", err)
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		t.Fatalf("❌ failed to marshal the device list: %v", err)
	}
	msg := protocol.NewBlobMessage(c.id, protocol.GhostMessage_DEVICE_LIST, payload, "")
	c.send(t, b, msg)
	return msg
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

// collect reads the answers of the bot for the given duration.
func (c *testClient) collect(t *testing.T, d time.Duration) []*protocol.GhostMessage {
	t.Helper()

	var msgs []*protocol.GhostMessage
	deadline := time.After(d)
	for {
		select {
		case msg := <-c.received:
			msgs = append(msgs, msg)
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-deadline:
			return msgs
		}
	}
}

// waitForText reads the answers of the bot until a text message with the exact
// text arrives.
func (c *testClient) waitForText(t *testing.T, text string) *protocol.GhostMessage {
	t.Helper()

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-c.received:
			if msg.GetType() == protocol.GhostMessage_TEXT && msg.GetText() == text {
				return msg
			}
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-timeout:
			t.Fatalf("❌ the bot did not send %q", text)
		}
	}
}

// waitForTextPrefix reads the answers of the bot until a text message with the
// given prefix arrives.
func (c *testClient) waitForTextPrefix(t *testing.T, prefix string) *protocol.GhostMessage {
	t.Helper()

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-c.received:
			if msg.GetType() == protocol.GhostMessage_TEXT && strings.HasPrefix(msg.GetText(), prefix) {
				return msg
			}
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-timeout:
			t.Fatalf("❌ the bot did not send text with prefix %q", prefix)
		}
	}
}

// waitForAck reads the answers of the bot until an ack of the given message
// arrives. Every send opens its own stream, so the acks of several messages can
// come in any order; this skips the ones of the other messages.
func (c *testClient) waitForAck(t *testing.T, msgID string) *protocol.GhostMessage {
	t.Helper()

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-c.received:
			if msg.GetType() == protocol.GhostMessage_ACK && msg.GetText() == msgID {
				return msg
			}
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-timeout:
			t.Fatalf("❌ the bot did not acknowledge the message %q", msgID)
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

// TestMeetRequestIsAccepted covers the handshake that lets a client add the
// bot: the bot confirms receipt and accepts the request, but does not add the
// client to its own roster — that happens on /start.
func TestMeetRequestIsAccepted(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.send(t, b, protocol.NewTextMessage(c.id, protocol.GhostMessage_MEET_REQUEST, "Alice"))

	acked, accepted := false, false
	for _, msg := range c.collect(t, time.Second) {
		switch msg.GetType() {
		case protocol.GhostMessage_MEET_ACK:
			acked = true
		case protocol.GhostMessage_MEET_ACCEPT:
			accepted = true
			if msg.GetText() != b.name {
				t.Fatalf("❌ MEET_ACCEPT carries %q, want the bot name %q", msg.GetText(), b.name)
			}
		}
	}
	if !acked {
		t.Fatal("❌ the bot did not acknowledge the meet request")
	}
	if !accepted {
		t.Fatal("❌ the bot did not accept the meet request")
	}
	if ids := rosterIDs(b); len(ids) != 0 {
		t.Fatalf("❌ the roster is %q, want it empty before /start", ids)
	}
}

// TestStartSendsTheManifestToAnUnknownClient covers the first contact: a client
// the bot has never seen sends /start, and the bot answers with its spec.
func TestStartSendsTheManifestToAnUnknownClient(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")

	var manifestMsg, deviceListMsg *protocol.GhostMessage
	for _, got := range c.collect(t, time.Second) {
		switch got.GetType() {
		case protocol.GhostMessage_BOT:
			manifestMsg = got
		case protocol.GhostMessage_DEVICE_LIST:
			deviceListMsg = got
		}
	}
	if manifestMsg == nil {
		t.Fatal("❌ the bot did not send its manifest")
	}
	if deviceListMsg == nil {
		t.Fatal("❌ the bot did not send its device list")
	}
	deviceList := new(protocol.GhostDeviceList)
	if err := proto.Unmarshal(deviceListMsg.GetBlob(), deviceList); err != nil {
		t.Fatalf("❌ failed to decode the bot device list: %v", err)
	}
	pub, err := crypto.UnmarshalPublicKey(b.accountPub)
	if err != nil {
		t.Fatalf("❌ failed to decode the bot account key: %v", err)
	}
	entries, err := devicelist.VerifyDeviceList(deviceList, pub)
	if err != nil {
		t.Fatalf("❌ bot device list is invalid: %v", err)
	}
	if len(entries) != 1 || entries[0].DeviceID != types.PeerID(b.h.ID().String()) {
		t.Fatalf("❌ bot device list entries = %+v, want the bot node", entries)
	}

	frame := BotFrame(manifestMsg)
	if frame == nil || frame.GetType() != protocol.GhostBot_MANIFEST {
		t.Fatalf("❌ the bot did not send a manifest frame: %+v", frame)
	}
	if err := protocol.ValidBotManifest(frame.GetManifest()); err != nil {
		t.Fatalf("❌ the manifest is invalid: %v", err)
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
// user, the subscriptions, the read cursor and the pushes that were still
// waiting for an ack. The client is told to leave the room and forget the bot
// before the bot forgets the user: the unsubscribe control is what makes the
// client drop the bot spec from its own memory.
func TestStopForgetsTheUser(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)

	if err := b.subs.Subscribe(c.id, "releases"); err != nil {
		t.Fatalf("❌ failed to subscribe the client: %v", err)
	}
	// the notification of the subscription is still waiting for its ack
	if err := b.subs.RegisterSubscribeNotify("sub-notify-1", c.id); err != nil {
		t.Fatalf("❌ failed to register the subscribe notification: %v", err)
	}
	if err := b.pusher.UpdateLastRead(c.id, "event-1"); err != nil {
		t.Fatalf("❌ failed to move the read cursor: %v", err)
	}
	// a push is on its way to the client and waits for its ack
	const pushID = "push-1"
	if err := b.pusher.TrackPush(pushID, "event-2", c.id); err != nil {
		t.Fatalf("❌ failed to track the push: %v", err)
	}

	c.sendText(t, b, "/stop")

	unsub := c.waitFor(t, protocol.GhostMessage_UNSUBSCRIBE)
	if got := unsub.GetText(); !domain.IsRoomName(got) {
		t.Fatalf("❌ the unsubscribe names %q, the client ignores it: not a room name", got)
	}
	if got := unsub.GetText(); got != b.room {
		t.Fatalf("❌ the unsubscribe names the room %q, want %q", got, b.room)
	}
	c.waitForText(t, unsubscribedFarewell)

	// the cursor is dropped last, so its absence means the whole cleanup of
	// /stop is done: the roster, the subscriptions, the pushes, the cursor
	waitUntil(t, "forget the user", func() bool {
		topics, _ := b.subs.Subscriptions(c.id)
		cursor, _ := b.pusher.LastRead(c.id)
		return !b.roster.Saved(c.id) && len(topics) == 0 && cursor == nil
	})

	if ids := rosterIDs(b); len(ids) != 0 {
		t.Fatalf("❌ the roster is %q, want it empty", ids)
	}
	if topics, err := b.subs.Subscriptions(c.id); err != nil || len(topics) != 0 {
		t.Fatalf("❌ the subscriptions are %q (err %v), want none", topics, err)
	}
	if cursor, err := b.pusher.LastRead(c.id); err != nil || cursor != nil {
		t.Fatalf("❌ the read cursor is %q (err %v), want none", cursor, err)
	}
	if user, err := b.subs.SubscribeConfirmation("sub-notify-1"); err == nil {
		t.Fatalf("❌ the subscribe notification survived /stop: %q", user)
	}

	// the ack of the push that was in flight must not bring the user back
	b.pusher.AckProcessing(pushID)
	if cursor, err := b.pusher.LastRead(c.id); err != nil || cursor != nil {
		t.Fatalf("❌ the ack restored the read cursor %q (err %v), want none", cursor, err)
	}

	// the user may come back: /start records the contact and the address again
	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)
	if !b.roster.Saved(c.id) {
		t.Fatalf("❌ the bot did not record the returning user %q", c.id)
	}
}

// TestThrottleLimitsAStranger covers the throttle of both directions: the bot
// answers a stranger with the greeting at most once per delay, and the notice
// about the throttle goes to the stranger as well, at most once a minute. The
// notice has no address in the roster either, so it travels the same path as
// the greeting.
func TestThrottleLimitsAStranger(t *testing.T) {
	b := newTestBot(t, "Echo")
	if _, err := b.WithThrottle(10, time.Minute); err != nil {
		t.Fatalf("❌ failed to enable the throttle: %v", err)
	}

	c := newTestClient(t)
	c.connect(t, b)

	for range 3 {
		c.sendText(t, b, "hello")
	}

	greetings, notices := 0, 0
	for _, msg := range c.collect(t, time.Second) {
		switch text := msg.GetText(); text {
		case b.hello:
			greetings++
		case throttledNotifyMessage:
			notices++
		default:
			t.Fatalf("❌ the bot answered %q (%s), want the greeting or the notice",
				msg.GetText(), msg.GetType())
		}
	}

	if greetings != 1 {
		t.Fatalf("❌ the bot greeted %d times, want 1: the delay accepts one message", greetings)
	}
	if notices != 1 {
		t.Fatalf("❌ the bot told about the throttle %d times, want 1: the notice is once a minute", notices)
	}
	if ids := rosterIDs(b); len(ids) != 0 {
		t.Fatalf("❌ the roster is %q, want it empty: the bot must not keep strangers", ids)
	}
}

// TestThrottleSkipsClientAcks covers the automatic acknowledgement the client
// sends for every delivered message: it must pass the throttle without
// consuming the delay or triggering the throttle notice, while a real user
// message inside the delay is still refused.
func TestThrottleSkipsClientAcks(t *testing.T) {
	b := newTestBot(t, "Echo")
	if _, err := b.WithThrottle(10, time.Minute); err != nil {
		t.Fatalf("❌ failed to enable the throttle: %v", err)
	}

	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)
	c.collect(t, 200*time.Millisecond)

	c.sendAck(t, b, "00000000-0000-7000-8000-000000000001")
	if msgs := c.collect(t, 200*time.Millisecond); slices.ContainsFunc(msgs,
		func(msg *protocol.GhostMessage) bool { return msg.GetText() == throttledNotifyMessage }) {
		t.Fatal("❌ the bot throttled the client's automatic ack")
	}

	c.sendText(t, b, "hello")
	c.waitForText(t, throttledNotifyMessage)
}

// TestTextOfASavedUserIsAcknowledged covers the answer to a user that started
// the bot: instead of greeting it again, the bot acknowledges the message, so
// the sender sees that the text was delivered.
func TestTextOfASavedUserIsAcknowledged(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)

	sent := c.sendText(t, b, "hello")

	c.waitForAck(t, sent.GetId())
}

// TestDeleteOfASavedUserIsAcknowledged covers DELETE: the bot keeps no incoming
// history, but it acknowledges the control so the sender's queue releases it
// instead of retrying until the TTL expires.
func TestDeleteOfASavedUserIsAcknowledged(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)

	deletion := protocol.NewTextMessage(c.id, protocol.GhostMessage_DELETE, "123e4567-e89b-12d3-a456-426614174000")
	c.send(t, b, deletion)

	c.waitForAck(t, deletion.GetId())
}

// TestEditOfASavedUserIsAcknowledgedWithEditAck covers EDIT_ACK: an EDIT is
// confirmed with EDIT_ACK, not a generic ACK, so the sender releases the queue
// entry and resolves the edit target.
func TestEditOfASavedUserIsAcknowledgedWithEditAck(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)

	edit := protocol.NewEditMessage(c.id, "123e4567-e89b-12d3-a456-426614174000", []byte("payload"))
	c.send(t, b, edit)

	msg := c.waitFor(t, protocol.GhostMessage_EDIT_ACK)
	if msg.GetText() != edit.GetId() {
		t.Fatalf("❌ EDIT_ACK carries %q, want %q", msg.GetText(), edit.GetId())
	}
}

// TestSavedUserTextRunsTheRegisteredReply covers the text handler a bot
// registers with SetReply: it runs first and the bot acknowledges the message
// after it, so the sender gets both the answer and the delivery signal.
func TestSavedUserTextRunsTheRegisteredReply(t *testing.T) {
	b := newTestBot(t, "Echo")
	b.SetReply(protocol.GhostMessage_TEXT, func(msg *protocol.GhostMessage) {
		_, _ = b.SendMessage(msg.GetText(), msg.SenderID())
	})

	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)

	sent := c.sendText(t, b, "hello")

	// the handler sends the echo and the bot then acknowledges the message;
	// every send opens its own stream, so collect both instead of relying on
	// the order they arrive in.
	echoed, acked := false, false
	for _, msg := range c.collect(t, time.Second) {
		switch {
		case msg.GetType() == protocol.GhostMessage_TEXT && msg.GetText() == "hello":
			echoed = true
		case msg.GetType() == protocol.GhostMessage_ACK && msg.GetText() == sent.GetId():
			acked = true
		}
	}
	if !echoed {
		t.Fatal("❌ the registered text handler did not run")
	}
	if !acked {
		t.Fatalf("❌ the bot did not acknowledge the message %q", sent.GetId())
	}

	store, ok := b.store.(*storage.Storage)
	if !ok {
		t.Fatal("❌ the bot store does not expose the message log")
	}
	events, err := store.MsgLog().Load(domain.DirectChatID(b.id, c.id), nil, nil, 100)
	if err != nil {
		t.Fatalf("❌ failed to load the bot msglog: %v", err)
	}
	logged := false
	for _, event := range events {
		msg := new(protocol.GhostMessage)
		if proto.Unmarshal(event.GetPayload(), msg) == nil &&
			msg.GetType() == protocol.GhostMessage_TEXT && msg.GetText() == "hello" {
			logged = true
		}
	}
	if !logged {
		t.Fatal("❌ the bot did not log its outgoing reply")
	}
}

// TestTextOfAStrangerIgnoresTheRegisteredReply covers the split between a
// stranger and a saved user: the registered text handler answers the users of
// the roster only, a stranger gets the greeting that asks for /start.
func TestTextOfAStrangerIgnoresTheRegisteredReply(t *testing.T) {
	b := newTestBot(t, "Echo")

	called := make(chan struct{}, 1)
	b.SetReply(protocol.GhostMessage_TEXT, func(*protocol.GhostMessage) {
		called <- struct{}{}
	})

	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "hello")

	msg := c.waitFor(t, protocol.GhostMessage_TEXT)
	if !strings.Contains(msg.GetText(), startCommand) {
		t.Fatalf("❌ the greeting is %q, want the %s hint", msg.GetText(), startCommand)
	}

	select {
	case <-called:
		t.Fatal("❌ the registered text handler ran for a stranger")
	default:
	}
}

// TestCommandIsAcknowledged covers the commands: a recognized command is text,
// so the bot answers with its reply and acknowledges the command after it.
func TestCommandIsAcknowledged(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	start := c.sendText(t, b, "/start")

	manifest, announced, acked := false, false, false
	for _, msg := range c.collect(t, time.Second) {
		switch {
		case msg.GetType() == protocol.GhostMessage_BOT:
			manifest = true
		case msg.GetType() == protocol.GhostMessage_MEET_UPDATE && msg.GetText() == b.name:
			announced = true
		case msg.GetType() == protocol.GhostMessage_ACK && msg.GetText() == start.GetId():
			acked = true
		}
	}

	if !manifest {
		t.Fatal("❌ the bot did not answer /start with the manifest")
	}
	if !announced {
		t.Fatal("❌ the bot did not announce its name with MEET_UPDATE")
	}
	if !acked {
		t.Fatalf("❌ the bot did not acknowledge the command %q", start.GetId())
	}
}

func TestTypedStartSendsTheTypedManifest(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	start := c.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_START})

	var manifest *protocol.GhostBotManifest
	acked := false
	for _, msg := range c.collect(t, time.Second) {
		switch msg.GetType() {
		case protocol.GhostMessage_BOT:
			if frame := BotFrame(msg); frame.GetType() == protocol.GhostBot_MANIFEST {
				manifest = frame.GetManifest()
			}
		case protocol.GhostMessage_ACK:
			if msg.GetText() == start.GetId() {
				acked = true
			}
		}
	}

	if manifest == nil {
		t.Fatal("❌ the bot did not send the typed manifest")
	}
	if !acked {
		t.Fatalf("❌ the bot did not acknowledge the START frame %q", start.GetId())
	}
	if manifest.GetRoom() != b.room {
		t.Fatalf("❌ manifest room = %q, want %q", manifest.GetRoom(), b.room)
	}

	found := false
	types := make(map[protocol.GhostBot_Type]bool, len(manifest.GetCommands()))
	for _, cmd := range manifest.GetCommands() {
		types[cmd.GetType()] = true
		if cmd.GetName() != startCommand {
			continue
		}
		found = true
		if cmd.GetType() != protocol.GhostBot_START {
			t.Fatalf("❌ /start type = %s, want START", cmd.GetType())
		}
	}
	if !found {
		t.Fatalf("❌ the manifest has no %s command", startCommand)
	}
	for _, typ := range []protocol.GhostBot_Type{
		protocol.GhostBot_START,
		protocol.GhostBot_STOP,
		protocol.GhostBot_SUBSCRIBE,
		protocol.GhostBot_UNSUBSCRIBE,
		protocol.GhostBot_SUBSCRIPTIONS,
		protocol.GhostBot_HELP,
		protocol.GhostBot_UPDATE,
	} {
		if !types[typ] {
			t.Fatalf("❌ the manifest has no %s command", typ)
		}
	}
	if got := b.roster.PeerID(c.id); got == "" {
		t.Fatal("❌ the bot did not record the client on START")
	}
}

func TestTypedCustomCommandIsDispatched(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_START})
	c.waitFor(t, protocol.GhostMessage_BOT)

	got := make(chan []string, 1)
	b.SetCommand("/ping", "ping the bot", "arg", Public, func(msg *protocol.GhostMessage) {
		got <- CommandArgs(msg)
	})

	cmd := c.sendBot(t, b, &protocol.GhostBot{
		Type: protocol.GhostBot_CUSTOM,
		Command: &protocol.GhostBotCommand{
			Name: "/ping",
			Args: []string{"one", "two"},
		},
	})

	select {
	case args := <-got:
		if !slices.Equal(args, []string{"one", "two"}) {
			t.Fatalf("❌ CommandArgs = %v, want [one two]", args)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("❌ the custom command handler was not called")
	}

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-c.received:
			if msg.GetType() == protocol.GhostMessage_ACK && msg.GetText() == cmd.GetId() {
				return
			}
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-timeout:
			t.Fatalf("❌ the bot did not acknowledge the CUSTOM frame %q", cmd.GetId())
		}
	}
}

func TestTypedBaseCommands(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_START})
	c.waitFor(t, protocol.GhostMessage_BOT)

	c.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_HELP})
	c.waitForTextPrefix(t, "Hello! I am Echo bot!")

	c.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_SUBSCRIPTIONS})
	c.waitForText(t, "My subscriptions:\n")

	c.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_UPDATE})
	c.waitFor(t, protocol.GhostMessage_BOT)
}

func TestSubscriptionsCommandIsNotShadowedBySubscribe(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)
	c.sendText(t, b, "/subscriptions")

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-c.received:
			if msg.GetType() != protocol.GhostMessage_TEXT {
				continue
			}
			if strings.HasPrefix(msg.GetText(), "My subscriptions:") {
				return
			}
			if strings.Contains(msg.GetText(), `topic "ions"`) {
				t.Fatalf("❌ /subscriptions was routed to /subscribe: %q", msg.GetText())
			}
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-timeout:
			t.Fatal("❌ the bot did not answer /subscriptions with the list")
		}
	}
}

// TestAckOfAStrangerIsNotGreeted covers the loop the greeting caused: a client
// acknowledges every text it receives, so the acknowledgement of a greeting
// comes back as a message of a stranger. The greeting answers a content message
// only, so the service message of a stranger is left alone.
func TestAckOfAStrangerIsNotGreeted(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendAck(t, b, "00000000-0000-0000-0000-000000000000")

	if sent := c.collect(t, 500*time.Millisecond); len(sent) != 0 {
		t.Fatalf("❌ the bot answered the ack of a stranger with %s, want nothing", sent[0].GetType())
	}
}

// TestHelloOfAStrangerIsThrottled covers the outgoing greeting throttle: a
// stranger that repeats its message gets the greeting once and not on every
// message, even when the bot has no incoming throttle (WithThrottle).
func TestHelloOfAStrangerIsThrottled(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	for range 3 {
		c.sendText(t, b, "hello")
	}

	greetings := 0
	for _, msg := range c.collect(t, 500*time.Millisecond) {
		if msg.GetType() == protocol.GhostMessage_TEXT && msg.GetText() == b.hello {
			greetings++
		}
	}
	if greetings != 1 {
		t.Fatalf("❌ the bot greeted the stranger %d times, want 1", greetings)
	}
}

// TestSenderWithoutDeviceCertIsRejected covers the v2 requirement: a message
// from a peer that cannot present a device certificate is dropped before the
// command runs or the roster changes.
func TestSenderWithoutDeviceCertIsRejected(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.host.RemoveStreamHandler(protocol.DeviceControlStreamID)
	c.connect(t, b)

	c.sendText(t, b, "/start")

	if sent := c.collect(t, 500*time.Millisecond); len(sent) != 0 {
		t.Fatalf("❌ the bot answered an uncertified sender with %s, want nothing", sent[0].GetType())
	}
	if ids := rosterIDs(b); len(ids) != 0 {
		t.Fatalf("❌ the roster is %q, want it empty: the sender is not verified", ids)
	}
}

// TestForgedSenderIDIsRejected covers the account binding: the certificate of
// the client names another account, so a sender ID derived from the transport
// peer is rejected even though the envelope signature is valid.
func TestForgedSenderIDIsRejected(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	forged := types.ShortID(types.PeerID(c.host.ID().String()))
	c.send(t, b, protocol.NewTextMessage(forged, protocol.GhostMessage_TEXT, "/start"))

	if sent := c.collect(t, 500*time.Millisecond); len(sent) != 0 {
		t.Fatalf("❌ the bot answered a forged sender with %s, want nothing", sent[0].GetType())
	}
	if ids := rosterIDs(b); len(ids) != 0 {
		t.Fatalf("❌ the roster is %q, want it empty: the account does not match the cert", ids)
	}
}

// TestDeviceCertIsReused covers the certificate cache: once the device is
// verified, the next message needs no control request.
func TestDeviceCertIsReused(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	start := c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)
	c.waitForAck(t, start.GetId())

	c.host.RemoveStreamHandler(protocol.DeviceControlStreamID)

	sent := c.sendText(t, b, "hello")
	c.waitForAck(t, sent.GetId())
}

// TestDeviceCertIsLoadedFromStorage covers the persisted certificate: an empty
// memory cache must verify the next message from the store without another
// control request.
func TestDeviceCertIsLoadedFromStorage(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	start := c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)
	c.waitForAck(t, start.GetId())

	b.auth.entries = identity.NewRepo()
	c.host.RemoveStreamHandler(protocol.DeviceControlStreamID)

	sent := c.sendText(t, b, "hello")
	c.waitForAck(t, sent.GetId())
}

// TestBotServesItsDeviceCert covers the other direction of the v2 exchange: a
// client can fetch the bot certificate and verify that it belongs to the bot
// node and the same account ID the bot signs messages with.
func TestBotServesItsDeviceCert(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	deviceID := types.PeerID(b.h.ID().String())
	cert, err := c.control.Request(t.Context(), deviceID, b.id)
	if err != nil {
		t.Fatalf("❌ failed to request the bot device cert: %v", err)
	}
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		t.Fatalf("❌ the bot device cert is invalid: %v", err)
	}
	if entry.AccountID != b.id {
		t.Fatalf("❌ the cert account is %q, want %q", entry.AccountID, b.id)
	}
	if entry.DeviceID != deviceID {
		t.Fatalf("❌ the cert device is %q, want %q", entry.DeviceID, deviceID)
	}
}

// TestInviteLink covers the shareable contact link: it is a v2 invite for the
// bot account, reachable through the bot node, and carries the bot name.
func TestInviteLink(t *testing.T) {
	b := newTestBot(t, "Rutor")

	invite, err := identity.ParseInviteLink(b.InviteLink())
	if err != nil {
		t.Fatalf("❌ failed to parse the invite link: %v", err)
	}
	if invite.Version != 2 {
		t.Fatalf("❌ invite version = %d, want 2", invite.Version)
	}
	if invite.AccountID != b.id {
		t.Fatalf("❌ invite account = %q, want %q", invite.AccountID, b.id)
	}
	if invite.Node != types.PeerID(b.h.ID().String()) {
		t.Fatalf("❌ invite node = %q, want %q", invite.Node, b.h.ID())
	}
	if invite.Alias != "Rutor" {
		t.Fatalf("❌ invite alias = %q, want %q", invite.Alias, "Rutor")
	}
}

// TestRevokedDeviceIsRejected covers the account device list: the bot applies
// the signed list, blocks the device that disappeared from it, and rejects that
// device even though the account is a saved contact.
func TestRevokedDeviceIsRejected(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	start := c.sendText(t, b, "/start")
	c.waitFor(t, protocol.GhostMessage_BOT)
	c.waitForAck(t, start.GetId())

	revoked := newTestClientFor(t, c.account)
	revokedID := types.PeerID(revoked.host.ID().String())

	first := c.sendDeviceList(t, b, 1, c.cert, revoked.cert)
	c.waitForAck(t, first.GetId())
	if _, ok, err := b.store.LoadDevice(revokedID); err != nil || !ok {
		t.Fatalf("❌ the bot did not store the listed device: ok=%v, err=%v", ok, err)
	}

	second := c.sendDeviceList(t, b, 2, c.cert)
	c.waitForAck(t, second.GetId())

	blocked, err := b.store.DeviceBlocked(revokedID)
	if err != nil {
		t.Fatalf("❌ failed to read the device block: %v", err)
	}
	if !blocked {
		t.Fatalf("❌ the device %q is not blocked after it left the list", revokedID)
	}
	if _, ok, err := b.store.LoadDevice(revokedID); err != nil || ok {
		t.Fatalf("❌ the revoked certificate is still stored: ok=%v, err=%v", ok, err)
	}

	revoked.connect(t, b)
	revoked.sendText(t, b, "hello")
	if sent := revoked.collect(t, 500*time.Millisecond); len(sent) != 0 {
		t.Fatalf("❌ the bot answered the revoked device with %s", sent[0].GetType())
	}

	// the device that stayed in the list is still authorized
	sent := c.sendText(t, b, "hello")
	c.waitForAck(t, sent.GetId())
}

// TestAckDoesNotTriggerAnotherDeviceList covers the feedback loop where the
// device-list ACK from a client made the bot send the list again.
func TestAckDoesNotTriggerAnotherDeviceList(t *testing.T) {
	b := newTestBot(t, "Echo")
	c := newTestClient(t)
	c.connect(t, b)

	c.sendText(t, b, "/start")
	c.collect(t, 500*time.Millisecond)

	c.sendAck(t, b, "ack-for-the-device-list")
	for _, msg := range c.collect(t, 300*time.Millisecond) {
		if msg.GetType() == protocol.GhostMessage_DEVICE_LIST {
			t.Fatal("❌ an ACK triggered another bot device list")
		}
	}
}

// TestAdminCommandsAreVisibleToAdminsOnly covers the per-recipient manifest:
// an admin gets admin commands marked ADMIN, a regular user does not get them
// at all, and /help hides them from the regular user too.
func TestAdminCommandsAreVisibleToAdminsOnly(t *testing.T) {
	admin := newTestClient(t)
	b := newTestBot(t, "Echo", admin.id)
	b.SetCommand("/ping", "ping the bot", "", Public, func(*protocol.GhostMessage) {})
	b.SetCommand("/ban", "ban a user", "user", Admin, func(*protocol.GhostMessage) {})

	admin.connect(t, b)
	admin.sendText(t, b, "/start")
	adminManifest := waitForManifest(t, admin)
	if cmd := findCommand(adminManifest, "/ban"); cmd == nil || cmd.GetAccess() != protocol.GhostBotManifest_ADMIN {
		t.Fatalf("❌ admin manifest has no ADMIN /ban: %+v", adminManifest.GetCommands())
	}
	if cmd := findCommand(adminManifest, "/ping"); cmd == nil || cmd.GetAccess() != protocol.GhostBotManifest_PUBLIC {
		t.Fatalf("❌ admin manifest has no PUBLIC /ping: %+v", adminManifest.GetCommands())
	}

	admin.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_HELP})
	if help := admin.waitForTextPrefix(t, "Hello! I am Echo bot!"); !strings.Contains(help.GetText(), "/ban") {
		t.Fatalf("❌ admin help = %q, want the admin command", help.GetText())
	}

	user := newTestClient(t)
	user.connect(t, b)
	user.sendText(t, b, "/start")
	userManifest := waitForManifest(t, user)
	if findCommand(userManifest, "/ban") != nil {
		t.Fatalf("❌ regular manifest leaks the admin command: %+v", userManifest.GetCommands())
	}
	if findCommand(userManifest, "/ping") == nil {
		t.Fatalf("❌ regular manifest has no public command: %+v", userManifest.GetCommands())
	}

	user.sendBot(t, b, &protocol.GhostBot{Type: protocol.GhostBot_HELP})
	if help := user.waitForTextPrefix(t, "Hello! I am Echo bot!"); strings.Contains(help.GetText(), "/ban") {
		t.Fatalf("❌ regular help leaks the admin command: %q", help.GetText())
	}
}

// TestAdminCommandRequiresAdmin covers the runtime check on both dispatch
// paths: the admin command is refused for a regular user and runs for an admin.
func TestAdminCommandRequiresAdmin(t *testing.T) {
	admin := newTestClient(t)
	b := newTestBot(t, "Echo", admin.id)
	called := make(chan struct{}, 4)
	b.SetCommand("/ban", "ban a user", "", Admin, func(*protocol.GhostMessage) {
		called <- struct{}{}
	})

	user := newTestClient(t)
	user.connect(t, b)
	user.sendText(t, b, "/start")
	waitForManifest(t, user)

	user.sendBot(t, b, &protocol.GhostBot{
		Type:    protocol.GhostBot_CUSTOM,
		Command: &protocol.GhostBotCommand{Name: "/ban"},
	})
	user.sendText(t, b, "/ban")
	select {
	case <-called:
		t.Fatal("❌ the admin command ran for a regular user")
	case <-time.After(300 * time.Millisecond):
	}

	admin.connect(t, b)
	admin.sendText(t, b, "/start")
	waitForManifest(t, admin)

	admin.sendBot(t, b, &protocol.GhostBot{
		Type:    protocol.GhostBot_CUSTOM,
		Command: &protocol.GhostBotCommand{Name: "/ban"},
	})
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("❌ the admin command did not run for the admin")
	}

	admin.sendText(t, b, "/ban")
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("❌ the admin command did not run for the admin as text")
	}
}

// TestAdminAccountWorksFromAnotherDevice covers the account-level admin list:
// another device of the admin account gets the admin manifest and may run the
// admin command, because the bot keys privileges by the verified account ID.
func TestAdminAccountWorksFromAnotherDevice(t *testing.T) {
	primary := newTestClient(t)
	second := newTestClientFor(t, primary.account)
	b := newTestBot(t, "Echo", primary.id)

	called := make(chan struct{}, 1)
	b.SetCommand("/ban", "ban a user", "", Admin, func(*protocol.GhostMessage) {
		called <- struct{}{}
	})

	second.connect(t, b)
	second.sendText(t, b, "/start")
	manifest := waitForManifest(t, second)
	if cmd := findCommand(manifest, "/ban"); cmd == nil || cmd.GetAccess() != protocol.GhostBotManifest_ADMIN {
		t.Fatalf("❌ another device lost the admin manifest: %+v", manifest.GetCommands())
	}

	second.sendBot(t, b, &protocol.GhostBot{
		Type:    protocol.GhostBot_CUSTOM,
		Command: &protocol.GhostBotCommand{Name: "/ban"},
	})
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("❌ the admin command did not run from another device of the admin account")
	}
}

// waitForManifest reads the answers of the bot until it sends the manifest.
func waitForManifest(t *testing.T, c *testClient) *protocol.GhostBotManifest {
	t.Helper()

	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg := <-c.received:
			if frame := BotFrame(msg); frame != nil && frame.GetType() == protocol.GhostBot_MANIFEST {
				return frame.GetManifest()
			}
		case err := <-c.errs:
			t.Fatalf("❌ the client failed to read the answer of the bot: %v", err)
		case <-timeout:
			t.Fatal("❌ the bot did not send the manifest")
		}
	}
}

// findCommand returns the manifest command with the given name, or nil.
func findCommand(manifest *protocol.GhostBotManifest, name string) *protocol.GhostBotManifest_Command {
	for _, cmd := range manifest.GetCommands() {
		if cmd.GetName() == name {
			return cmd
		}
	}
	return nil
}
