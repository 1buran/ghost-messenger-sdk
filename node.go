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
	"github.com/1buran/ghost-messenger/protocol"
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

	// device certificates and account device lists of the v2 peers
	SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error
	LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error)
	LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error
	DeleteDevice(id types.PeerID) error
	BlockDevice(id types.PeerID) error
	DeviceBlocked(id types.PeerID) (bool, error)
	DeviceListVersion(account types.GhostID) (uint64, error)
	SaveDeviceListVersion(account types.GhostID, version uint64) error

	// SaveRuntime stores a small runtime marker next to the data.
	SaveRuntime(key string, value []byte) error
}

// Roster is the contacts surface exposed to SDK consumers.
type Roster interface {
	PeerID(id types.GhostID) types.PeerID
	PeerIDs(id types.GhostID) ([]types.PeerID, error)
	Alias(id types.GhostID) string
	// AccountPub returns the pinned account key of the contact.
	AccountPub(id types.GhostID) ([]byte, bool, error)
	// PinAccount stores the account key a v2 contact is bound to.
	PinAccount(id types.GhostID, pub []byte) error
	// Add saves node under the explicit account ID. Pin the account key first
	// for a v2 contact: otherwise the node key becomes the account key.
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
