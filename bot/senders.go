package bot

import (
	"bytes"
	"encoding/base64"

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

// SendManifest sends the bot command manifest to the contact.
func (b *Bot) SendManifest(to types.GhostID) {
	var manifest bytes.Buffer
	manifest.Grow(512)

	if err := Templates.ExecuteTemplate(
		&manifest, "commands.txt", b.handlersTemplateContext()); err != nil {
		logger.Fail("failed to get manifest", "error", err)
		return
	}

	encoded := base64.StdEncoding.EncodeToString(manifest.Bytes())
	b.im.SendBotManifest(encoded, to)
	logger.Debug("bot manifest sent", "to", to)
}
