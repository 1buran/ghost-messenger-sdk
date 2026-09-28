package bot

import (
	"context"
	"time"

	"github.com/1buran/ghost-messenger/ghost/node"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/p2p/discovery/util"
)

func (b *Bot) StartSubscribersConnector() {
	logger.Success("started subscribers connector")

	go func() {
		// note: do not use context timeout!
		// todo: context.Background is never cancelled, so this goroutine leaks
		// past bot shutdown; pass the bot ctx (or a derived ctx) here.
		ctx := context.Background()
		for {
			// notify only subscribers
			peers, err := b.rt.FindPeers(ctx, b.room)
			if err != nil {
				logger.Warn("failed to find peers, retrying in 10s", "error", err)
				time.Sleep(10 * time.Second)
				continue
			}
			for p := range peers {
				// ignore self
				if p.ID == b.h.ID() {
					continue
				}

				// ignore already connected
				if b.h.Network().Connectedness(p.ID) == network.Connected {
					continue
				}

				if err := b.h.Connect(ctx, p); err != nil {
					logger.Warn("failed to connect",
						"peer", p.ID, "addrs", p.Addrs, "error", err)
				} else {
					logger.Success("connected to", "peer", p.ID, "addrs", p.Addrs)
				}
			}
			time.Sleep(time.Minute)
		}
	}()
}

func (b *Bot) KeepAnnouncing(ctx context.Context) {
	// todo: advertises only once; periodically re-advertise while the bot runs.
	logger.Success("bot entered", "bot-name", b.name,
		"rooms", []string{node.GlobalRoom, b.room})

	util.Advertise(ctx, b.rt, node.GlobalRoom)
	util.Advertise(ctx, b.rt, b.room)
}
