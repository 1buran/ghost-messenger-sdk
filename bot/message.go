package bot

import "github.com/1buran/ghost-messenger/protocol"

// GhostMessage is the message a command or a reply handler receives. It is the
// protocol message of the core, so its accessors are available to the bot:
// GetText, GetId, SenderID, and the rest.
type GhostMessage = protocol.GhostMessage

// GhostMessageType is the kind of a message: it decides which reply handler a
// message is routed to. Pass the constants below to SetReply.
type GhostMessageType = protocol.GhostMessage_Type

// The message types a bot can react to with SetReply.
const (
	GhostMessageText = protocol.GhostMessage_TEXT
	// GhostMessageMeet is the legacy MEET signal. New clients use the explicit
	// MEET_REQUEST, MEET_ACCEPT, MEET_DECLINE and MEET_UPDATE types below.
	//
	// Deprecated: use the explicit MEET message types.
	GhostMessageMeet        = protocol.GhostMessage_MEET
	GhostMessageMeetRequest = protocol.GhostMessage_MEET_REQUEST
	GhostMessageMeetAccept  = protocol.GhostMessage_MEET_ACCEPT
	GhostMessageMeetDecline = protocol.GhostMessage_MEET_DECLINE
	GhostMessageMeetUpdate  = protocol.GhostMessage_MEET_UPDATE
	GhostMessageMeetAck     = protocol.GhostMessage_MEET_ACK
	GhostMessageImage       = protocol.GhostMessage_IMAGE
	GhostMessageHTML        = protocol.GhostMessage_HTML
	GhostMessageAck         = protocol.GhostMessage_ACK
	GhostMessageSubscribe   = protocol.GhostMessage_SUBSCRIBE
	GhostMessageUnsubscribe = protocol.GhostMessage_UNSUBSCRIBE
	GhostMessageSpec        = protocol.GhostMessage_SPEC
)
