package sdk

import (
	"context"
	"iter"
	"time"

	"github.com/dgraph-io/badger/v4"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/node"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/storage/events"
	"github.com/1buran/ghost-messenger/storage/migrations"
	"github.com/1buran/ghost-messenger/types"
)

// Store is the storage surface exposed to SDK consumers.
type Store interface {
	Database() *badger.DB
	Close() error
	TrackEvent(prefix, tag string, data []byte) (id string, err error)
	TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error)
	IterEvents(prefix, tag, afterID []byte, fn events.IterFunc) error
}

// Roster is the contacts surface exposed to SDK consumers.
type Roster interface {
	PeerID(id types.GhostID) types.PeerID
	PeerIDs(id types.GhostID) ([]types.PeerID, error)
	Alias(id types.GhostID) string
	PeerAddressMatch(peerID peer.ID, rawGhostID string) bool
	Add(id types.GhostID, node types.PeerID, bot bool) error
	All() iter.Seq[contacts.Contact]
	Delete(id types.GhostID) error
	Saved(id types.GhostID) bool
}

// Compile-time checks: the concrete implementations must satisfy the public
// SDK contracts.
var (
	_ Store  = (*storage.Storage)(nil)
	_ Roster = (*contacts.Service)(nil)
)

// logger is the package init process logger.
var logger = logging.New("init")

func Init(ctx context.Context, storagePath string) (types.GhostID, crypto.PrivKey, host.Host, Roster, Store, error) {
	// A bot has no UI or history subscribers, so it passes no msglog observer.
	st, err := storage.InitStore(ctx, storagePath, nil)
	if err != nil {
		return "", nil, nil, nil, nil, err
	}
	logger.Success("storage initialized")

	migrations.Run(st)

	priv, err := node.LoadOrCreateKey(st)
	if err != nil {
		return "", nil, nil, nil, nil, err
	}
	logger.Success("key loaded")

	rid, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		return "", nil, nil, nil, nil, err
	}
	logger.Success("peer id extracted")

	id := st.GhostID(types.PeerID(rid.String()))
	roster := contacts.NewService(st)
	roster.SetSelf(id)
	if err := roster.EnsureStates(); err != nil {
		logger.Warn("failed to bootstrap contact sync states", "error", err)
	}

	logger.Success("roster service initialized")

	h, err := node.NewHost(priv, true)
	if err != nil {
		// todo: close the already-opened store before returning, otherwise the
		// caller gets a leaked BadgerDB handle on the error path.
		return "", nil, nil, nil, nil, err
	}
	logger.Success("node started")

	return id, priv, h, roster, st, nil
}
