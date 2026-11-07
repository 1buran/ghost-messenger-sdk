package bot

import (
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/types"
)

// acceptMeet answers a MEET_REQUEST from a client. A bot is a public service,
// so it accepts every request: the client stores the bot as a contact and can
// send /start afterwards. The bot itself records the client only when /start
// arrives (see joinOnStart).
func (b *Bot) acceptMeet(peerID peer.ID) {
	to := types.PeerID(peerID.String())

	if err := b.im.SendMeetAck(to); err != nil {
		logger.Warn("failed to acknowledge the meet request", "peer", peerID, "error", err)
	}
	if err := b.im.SendMeetAccept(b.name, to); err != nil {
		logger.Fail("failed to accept the meet request", "peer", peerID, "error", err)
	}
}
