package bot

import (
	"fmt"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/storage/events"
)

// Help sends the list of bot commands to the message sender.
func (b *Bot) Help(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	_ = Templates.ExecuteTemplate(&buf, "help.txt",
		map[string]any{"Name": b.name, "Commands": b.handlersTemplateContext()})

	_, _ = b.im.SendText(buf.String(), msg.SenderID())
}

// Meet sends a MEET message and the bot manifest to the message sender.
func (b *Bot) Meet(msg *protocol.GhostMessage) {
	b.im.SendMeet(b.name, msg.SenderID())
	b.SendManifest(msg.SenderID())
}

// Subscriptions sends the user's subscriptions to the message sender.
func (b *Bot) Subscriptions(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	subscriptions, err := b.subs.Subscriptions(msg.SenderID())
	if err != nil {
		logger.Fail("failed to load subscriptions", "error", err)
		return
	}

	buf.WriteString("My subscriptions:\n")
	for _, s := range subscriptions {
		fmt.Fprintf(&buf, "- %s\n", s)
	}

	_, _ = b.im.SendText(buf.String(), msg.SenderID())
}

// Start send bot spec to user and add the user to bot roster.
func (b *Bot) Start(msg *protocol.GhostMessage) {
	user := msg.SenderID()
	if err := b.roster.Add(b.roster.PeerID(user), false); err != nil {
		logger.Fail("failed add user to roster", "error", err)
		return
	}
	b.Meet(msg)
}

// Stop removes the sender from the bot roster and unsubscribes them from all topics.
func (b *Bot) Stop(msg *protocol.GhostMessage) {
	user := msg.SenderID()

	b.roster.Delete(user)
	if err := b.subs.DeleteAllSubscriptions(user); err != nil {
		logger.Fail("failed to delete all subscriptions", "user", user, "error", err)
	}

	unsID := b.im.SendUnsubscribe(b.room, user)
	if err := b.subs.RegisterUnsubscribeNotify(unsID, user); err != nil {
		logger.Fail("failed to register unsubscribe notification",
			"user", user, "error", err)
	}
}

// Subscribe subscribes the sender to the topics in the message.
func (b *Bot) Subscribe(msg *protocol.GhostMessage) {
	user := msg.SenderID()
	if !b.roster.Saved(user) { // unknown sender, do nothing
		return
	}

	// prevent load spam the new subscribers, do not sent them all news from db:
	_ = b.pusher.UpdateLastRead(user, events.GenerateID())

	subID, err := b.im.SendSubscribe(b.room, user)
	if err != nil {
		logger.Fail("failed to send subscribe", "user", user, "error", err)
	}
	_ = b.subs.RegisterSubscribeNotify(subID, user)

	topics, ok := strings.CutPrefix(msg.GetText(), "/subscribe")
	if !ok {
		return
	}

	for topic := range strings.SplitSeq(topics, " ") {
		topic = strings.TrimSpace(topic)

		if topic == "" {
			continue // todo: think about wildcard case "*"
		}

		if err := b.subs.Subscribe(msg.SenderID(), topic); err == nil {
			_, _ = b.SendMessage(fmt.Sprintf("You have been subscribed to topic %q!", topic),
				msg.SenderID())
		} else {
			logger.Fail("failed to subscribe", "user", user, "topic", topic, "error", err)
		}
	}
}

// Unsubscribe unsubscribes the sender from the topics in the message.
func (b *Bot) Unsubscribe(msg *protocol.GhostMessage) {
	user := msg.SenderID()
	if !b.roster.Saved(user) {
		return
	}

	topics, ok := strings.CutPrefix(msg.GetText(), "/unsubscribe")
	if !ok {
		return
	}

	for topic := range strings.SplitSeq(topics, " ") {
		topic = strings.TrimSpace(topic)

		if topic == "" {
			continue // todo: think about wildcard case "*"
		}

		if err := b.subs.Unsubscribe(user, topic); err == nil {
			_, _ = b.SendMessage(fmt.Sprintf("You have been unsubscribed from topic %q!", topic),
				msg.SenderID())
		} else {
			logger.Fail("failed to unsubscribe", "user", user, "topic", topic, "error", err)
		}
	}
}
