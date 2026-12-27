package bot

import (
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"

	"github.com/1buran/ghost-messenger-sdk/bot/handlers"
)

// GhostMessage is the message a command or a reply handler receives. It is the
// protocol message of the core, so its accessors are available to the bot:
// GetText, GetId, SenderID, and the rest.
type GhostMessage = protocol.GhostMessage

// GhostMessageType is the type of a message: it decides which reply handler a
// message is routed to. Pass the constants below to SetReply.
type GhostMessageType = protocol.GhostMessage_Type

// GhostBot is one frame of the typed bot protocol.
type GhostBot = protocol.GhostBot

// GhostBotType is the type of a typed bot frame or manifest command.
type GhostBotType = protocol.GhostBot_Type

// BotManifest is the typed command menu of a bot.
type BotManifest = protocol.GhostBotManifest

// BotCommand is a bot-specific command invocation.
type BotCommand = protocol.GhostBotCommand

// BotAccess is the visibility level of a bot command in the manifest.
type BotAccess = handlers.Access

// The command access levels: public commands are available to every saved
// user, admin commands only to the bot admins.
const (
	Public = handlers.Public
	Admin  = handlers.Admin
)

// The message types a bot can react to with SetReply.
const (
	GhostMessageText        = protocol.GhostMessage_TEXT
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
	// GhostMessageBot is the typed bot frame handled by the bot runtime.
	GhostMessageBot = protocol.GhostMessage_BOT
)

// The typed bot frame and manifest command types.
const (
	GhostBotManifest      = protocol.GhostBot_MANIFEST
	GhostBotStart         = protocol.GhostBot_START
	GhostBotStop          = protocol.GhostBot_STOP
	GhostBotSubscribe     = protocol.GhostBot_SUBSCRIBE
	GhostBotUnsubscribe   = protocol.GhostBot_UNSUBSCRIBE
	GhostBotCustom        = protocol.GhostBot_CUSTOM
	GhostBotSubscriptions = protocol.GhostBot_SUBSCRIPTIONS
	GhostBotHelp          = protocol.GhostBot_HELP
	GhostBotUpdate        = protocol.GhostBot_UPDATE
)

// BotFrame returns the typed bot frame carried in blob, or nil when msg is not
// a valid BOT frame.
func BotFrame(msg *GhostMessage) *GhostBot {
	if msg == nil || msg.GetType() != protocol.GhostMessage_BOT {
		return nil
	}
	frame := new(GhostBot)
	if err := proto.Unmarshal(msg.GetBlob(), frame); err != nil {
		return nil
	}
	return frame
}

// CommandArgs returns the arguments of a command message. A typed bot frame
// carries them in the frame; a legacy text command carries them as the
// whitespace-separated fields after the command name.
func CommandArgs(msg *GhostMessage) []string {
	if msg == nil {
		return nil
	}

	if msg.GetType() == protocol.GhostMessage_BOT {
		frame := BotFrame(msg)
		if frame == nil {
			return nil
		}
		switch frame.GetType() {
		case protocol.GhostBot_SUBSCRIBE, protocol.GhostBot_UNSUBSCRIBE:
			return frame.GetTopics()
		case protocol.GhostBot_CUSTOM:
			return frame.GetCommand().GetArgs()
		default:
			return nil
		}
	}

	text := msg.GetText()
	if !strings.HasPrefix(text, "/") {
		return nil
	}
	fields := strings.Fields(text)
	if len(fields) < 2 {
		return nil
	}
	return fields[1:]
}
