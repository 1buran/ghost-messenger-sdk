package bot

import (
	"fmt"
	"strings"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage/events"
)

// Help sends the list of bot commands to the message sender.
func (b *Bot) Help(msg *protocol.GhostMessage) {
	var buf strings.Builder
	buf.Grow(512)

	_ = Templates.ExecuteTemplate(&buf, "help.txt",
		map[string]any{"Name": b.name, "Commands": b.handlersTemplateContext()})

	_, _ = b.im.SendText(buf.String(), msg.SenderID())
}

// Meet announces the bot name and sends the manifest to the message sender.
func (b *Bot) Meet(msg *protocol.GhostMessage) {
	b.im.SendMeetUpdate(b.name, msg.SenderID())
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

// Start answers the message sender with the bot manifest. The roster knows the
// sender by the time a command runs (see joinOnStart), so the bot can address
// the reply of a client it meets for the first time.
func (b *Bot) Start(msg *protocol.GhostMessage) {
	b.Meet(msg)
}

// Stop removes the sender from the bot roster and drops everything the bot
// holds about the user: the subscriptions and the read cursor of the news. The
// unsubscribe control and the farewell go first: both are addressed through the
// roster, so after the deletion there is nowhere to send them.
func (b *Bot) Stop(msg *protocol.GhostMessage) {
	user := msg.SenderID()

	b.im.SendUnsubscribe(b.room, user)
	if _, err := b.im.SendText(unsubscribedFarewell, user); err != nil {
		logger.Fail("failed to send the farewell", "user", user, "error", err)
	}

	if err := b.roster.Delete(user); err != nil {
		logger.Fail("failed to delete the contact", "user", user, "error", err)
	}
	if err := b.subs.DeleteAllSubscriptions(user); err != nil {
		logger.Fail("failed to delete all subscriptions", "user", user, "error", err)
	}
	if err := b.subs.DeleteSubscribeNotifies(user); err != nil {
		logger.Fail("failed to delete the subscribe notifications", "user", user, "error", err)
	}
	if err := b.pusher.DeletePushes(user); err != nil {
		logger.Fail("failed to delete the pending pushes", "user", user, "error", err)
	}
	// the read cursor goes last, so that it is the marker of "nothing about the
	// user is left" for anyone watching the storage
	if err := b.pusher.DeleteLastRead(user); err != nil {
		logger.Fail("failed to delete the read cursor", "user", user, "error", err)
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
