package bot

import (
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// SendMessage sends a text message to the contact.
func (b *Bot) SendMessage(msg string, to types.GhostID) (string, error) {
	return b.im.SendText(msg, to)
}

// SendAck sends an acknowledgment for the message. The ack goes to the stored
// node of the contact; the stream handler acknowledges to the transport peer
// that actually delivered the message.
func (b *Bot) SendAck(msgID string, to types.GhostID) error {
	return b.im.SendAck(msgID, b.roster.PeerID(to), to)
}

// SendHTML sends an HTML message to the contact.
func (b *Bot) SendHTML(html string, to types.GhostID) (string, error) {
	return b.im.SendRawHTML(html, to)
}

// SendManifest sends the typed command manifest to the contact.
func (b *Bot) SendManifest(to types.GhostID) {
	manifest := b.handlers.Manifest(b.room, b.IsAdmin(to))
	if err := protocol.ValidBotManifest(manifest); err != nil {
		logger.Fail("failed to build the bot manifest", "to", to, "error", err)
		return
	}

	frame := &protocol.GhostBot{
		Type:     protocol.GhostBot_MANIFEST,
		Manifest: manifest,
	}
	if err := b.im.SendBotFrame(frame, to); err != nil {
		logger.Fail("failed to send the bot manifest", "to", to, "error", err)
		return
	}
	logger.Debug("bot manifest sent", "to", to)
}
