package bot

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// deviceListVersion returns a monotonically new version for a bot-issued list.
// The bot keeps no account history of lists, so the wall clock is enough: a
// later startup always sends a version newer than the previous one.
func deviceListVersion() uint64 {
	return uint64(time.Now().UnixNano())
}

// deviceListMessage builds the signed account device list and its envelope.
func (b *Bot) deviceListMessage() ([]byte, uint64, error) {
	version := deviceListVersion()
	list, err := devicelist.IssueDeviceList(
		b.accountKey, []*protocol.GhostDeviceCert{b.auth.cert}, version,
	)
	if err != nil {
		return nil, 0, err
	}
	payload, err := proto.Marshal(list)
	if err != nil {
		return nil, 0, err
	}
	msg := protocol.NewBlobMessage(b.id, protocol.GhostMessage_DEVICE_LIST, payload, "")
	data, err := proto.Marshal(msg)
	if err != nil {
		return nil, 0, err
	}
	return data, version, nil
}

// broadcastDeviceList sends the bot's signed account device list to every
// known device of every saved contact. This is the missing master half of the
// regular account flow: clients need the bot certificate before they can
// verify replicated bot-origin msglog events.
func (b *Bot) broadcastDeviceList(ctx context.Context) {
	if b.accountKey == nil || b.auth == nil || b.auth.cert == nil {
		return
	}
	data, version, err := b.deviceListMessage()
	if err != nil {
		logger.Fail("failed to build the bot device list", "error", err)
		return
	}
	sent := 0
	for contact := range b.roster.All() {
		sent += b.sendDeviceListToPeers(ctx, b.contactPeers(contact.ID), data)
	}
	if sent > 0 {
		logger.Success("bot device list broadcast", "version", version, "devices", sent)
	}
}

// broadcastDeviceListTo sends the bot list to every known device of one
// contact. It is used when /start adds a new contact.
func (b *Bot) broadcastDeviceListTo(ctx context.Context, contact types.GhostID) {
	if b.accountKey == nil || b.auth == nil || b.auth.cert == nil || contact == "" {
		return
	}
	data, _, err := b.deviceListMessage()
	if err != nil {
		logger.Fail("failed to build the bot device list", "error", err)
		return
	}
	_ = b.sendDeviceListToPeers(ctx, b.contactPeers(contact), data)
}

// sendDeviceListToPeer sends the list to the device that just delivered a
// stream. The transport peer is already connected, so this does not depend on
// the peerstore having any dialable address yet.
func (b *Bot) sendDeviceListToPeer(ctx context.Context, peerID types.PeerID) {
	if b.accountKey == nil || b.auth == nil || b.auth.cert == nil || peerID == "" {
		return
	}
	data, _, err := b.deviceListMessage()
	if err != nil {
		logger.Fail("failed to build the bot device list", "error", err)
		return
	}
	_ = b.sendDeviceListToPeers(ctx, []types.PeerID{peerID}, data)
}

// contactPeers returns every device known for a contact: the roster node and
// the device certificates learned from the contact's account device lists.
func (b *Bot) contactPeers(contact types.GhostID) []types.PeerID {
	seen := make(map[types.PeerID]struct{})
	peers, err := b.roster.PeerIDs(contact)
	if err != nil {
		logger.Warn("failed to load contact devices for the bot list", "contact", contact, "error", err)
	}
	for _, peer := range peers {
		seen[peer] = struct{}{}
	}
	if err := b.store.LoadDevices(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
		body := cert.GetBody()
		if body != nil && body.GetAccountId() == string(contact) {
			seen[id] = struct{}{}
		}
		return true
	}); err != nil {
		logger.Warn("failed to load contact certificates for the bot list", "contact", contact, "error", err)
	}
	result := make([]types.PeerID, 0, len(seen))
	for peer := range seen {
		result = append(result, peer)
	}
	return result
}

func (b *Bot) sendDeviceListToPeers(ctx context.Context, peers []types.PeerID, data []byte) int {
	sent := 0
	for _, peer := range peers {
		if b.deviceListSent != nil {
			if _, ok := b.deviceListSent.Load(peer); ok {
				continue
			}
		}
		sendCtx, cancel := context.WithTimeout(ctx, time.Minute)
		err := b.p2p.Send(sendCtx, data, peer)
		cancel()
		if err != nil {
			logger.Warn("failed to send the bot device list", "peer", peer, "error", err)
			continue
		}
		if b.deviceListSent != nil {
			b.deviceListSent.Store(peer, struct{}{})
		}
		sent++
		logger.Debug("bot device list sent", "peer", peer)
	}
	return sent
}

// watchDeviceListConnections retries the announce for peers that were offline
// or had no addresses yet. Successful peers are skipped by
// sendDeviceListToPeers, so a client ACK can never turn this into a feedback
// loop.
func (b *Bot) watchDeviceListConnections(ctx context.Context) {
	notifiee := &network.NotifyBundle{
		ConnectedF: func(network.Network, network.Conn) {
			go b.broadcastDeviceList(ctx)
		},
	}
	b.h.Network().Notify(notifiee)
	context.AfterFunc(ctx, func() {
		b.h.Network().StopNotify(notifiee)
	})
}
