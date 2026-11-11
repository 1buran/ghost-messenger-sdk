package bot

import (
	"github.com/1buran/ghost-messenger/chat"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// sendEvents is the chat.Notifier of a bot. A bot has no UI, so the events the
// chat service raises for a client — a message was sent, an image was sent, a
// send failed — become log records instead of SSE frames. They stay on the Debug
// level: the failure of a send is already reported by the chat service itself.
type sendEvents struct{}

// sendEvents must satisfy the notifier the chat service takes.
var _ chat.Notifier = sendEvents{}

func (sendEvents) NotifySend(msgID string, text any, to types.GhostID, alias string) {
	logger.Debug("message sent", "id", msgID, "text", text, "to", to, "alias", alias)
}

func (sendEvents) NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	// the base64 image would flood the log, so only its title goes in
	logger.Debug("image sent", "id", msgID, "title", title, "to", to, "alias", alias)
}

func (sendEvents) NotifySendForward(msgID, note string, inner *protocol.GhostMessage, to types.GhostID, alias string) {
	logger.Debug("forward sent", "id", msgID, "note", note, "inner", inner.GetId(), "to", to, "alias", alias)
}

func (sendEvents) NotifyReaction(messageID, from, code string) {
	logger.Debug("reaction event", "id", messageID, "from", from, "code", code)
}

func (sendEvents) NotifyReactionDelete(messageID, from string) {
	logger.Debug("reaction deleted", "id", messageID, "from", from)
}

func (sendEvents) NotifyFailed(msgID string) {
	logger.Debug("message send failed", "id", msgID)
}

func (sendEvents) NotifyAlert(text string) {
	logger.Debug("send alert", "text", text)
}
