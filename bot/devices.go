package bot

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/device"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"

	sdk "github.com/1buran/ghost-messenger-sdk"
)

// deviceName names the bot's own device certificate.
const deviceName = "bot"

// deviceAuth verifies the device behind an incoming message. A bot has no
// separate account key: its node key is both the account and the device key, so
// the self-issued certificate keeps the GhostID the bot had in v1.
type deviceAuth struct {
	control *device.Service
	cert    *protocol.GhostDeviceCert
	store   sdk.Store
	roster  sdk.Roster
	entries *identity.Repo
}

// newDeviceAuth issues the bot certificate and returns the cert-on-demand
// receive path for client devices.
func newDeviceAuth(
	priv crypto.PrivKey,
	h host.Host,
	store sdk.Store,
	roster sdk.Roster,
) (*deviceAuth, error) {
	cert, err := identity.IssueCert(priv, priv.GetPublic(), deviceName, false, time.Now())
	if err != nil {
		return nil, fmt.Errorf("failed to issue the bot device cert: %w", err)
	}
	control, err := device.NewService(h, cert)
	if err != nil {
		return nil, fmt.Errorf("failed to create the device control service: %w", err)
	}
	return &deviceAuth{
		control: control,
		cert:    cert,
		store:   store,
		roster:  roster,
		entries: identity.NewRepo(),
	}, nil
}

// handle serves one device control stream of the bot.
func (a *deviceAuth) handle(s network.Stream) { a.control.Handle(s) }

// verify checks that in was signed by a certified device of its account. A
// known certificate comes from the memory cache or the store; an unknown one is
// requested from the sender and persisted after verification.
func (a *deviceAuth) verify(in *protocol.Incoming) error {
	accountID := in.Message.SenderID()
	peerID := types.PeerID(in.Peer.String())

	// A revoked device is blocked forever: reject it before the cache and the
	// stored certificate, so a stale certificate cannot bring it back.
	switch blocked, err := a.store.DeviceBlocked(peerID); {
	case err != nil:
		return fmt.Errorf("failed to check the device block: %w", err)
	case blocked:
		return device.ErrDeviceRevoked
	}

	entry, ok := a.entries.Get(accountID, peerID)
	if ok {
		if err := a.pin(entry); err != nil {
			return err
		}
		return identity.VerifyEntry(in, entry)
	}

	entry, ok, err := a.load(peerID, accountID)
	if err != nil {
		return err
	}
	if !ok {
		if entry, err = a.request(context.Background(), peerID, accountID); err != nil {
			return err
		}
	}
	a.entries.Save(entry)
	return identity.VerifyEntry(in, entry)
}

// load returns the verified entry of a certificate stored earlier.
func (a *deviceAuth) load(peerID types.PeerID, accountID types.GhostID) (identity.Entry, bool, error) {
	cert, ok, err := a.store.LoadDevice(peerID)
	if err != nil {
		return identity.Entry{}, false, fmt.Errorf("failed to load the device cert: %w", err)
	}
	if !ok {
		return identity.Entry{}, false, nil
	}
	entry, err := a.accept(cert, peerID, accountID)
	if err != nil {
		return identity.Entry{}, false, err
	}
	return entry, true, nil
}

// RequestCert implements msgsync.CertRequester for the bot message provider.
func (a *deviceAuth) RequestCert(
	ctx context.Context,
	peerID types.PeerID,
	accountID types.GhostID,
) (identity.Entry, error) {
	entry, err := a.request(ctx, peerID, accountID)
	if err != nil {
		return identity.Entry{}, err
	}
	a.entries.Save(entry)
	return entry, nil
}

// request asks the transport peer for its certificate for accountID. The
// device service bounds the request with its own timeout.
func (a *deviceAuth) request(
	ctx context.Context,
	peerID types.PeerID,
	accountID types.GhostID,
) (identity.Entry, error) {
	cert, err := a.control.Request(ctx, peerID, accountID)
	if err != nil {
		return identity.Entry{}, fmt.Errorf("failed to request the device cert: %w", err)
	}
	entry, err := a.accept(cert, peerID, accountID)
	if err != nil {
		return identity.Entry{}, err
	}
	if err := a.store.SaveDevice(peerID, cert); err != nil {
		logger.Warn("failed to save the device cert", "device", peerID, "error", err)
	}
	return entry, nil
}

// accept verifies cert against the claimed account and the transport peer, and
// checks that the account key is the pinned one.
func (a *deviceAuth) accept(
	cert *protocol.GhostDeviceCert,
	peerID types.PeerID,
	accountID types.GhostID,
) (identity.Entry, error) {
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return identity.Entry{}, err
	}
	if entry.AccountID != accountID {
		return identity.Entry{}, identity.ErrAccountMismatch
	}
	if entry.DeviceID != peerID {
		return identity.Entry{}, identity.ErrTransportMismatch
	}
	if err := a.pin(entry); err != nil {
		return identity.Entry{}, err
	}
	return entry, nil
}

// pin compares the account key of the certificate with the saved one. An
// unknown account is pinned on first use (TOFU), like the core does.
func (a *deviceAuth) pin(entry identity.Entry) error {
	pinned, ok, err := a.roster.AccountPub(entry.AccountID)
	if err != nil {
		return fmt.Errorf("failed to load the contact account key: %w", err)
	}
	pub, err := crypto.MarshalPublicKey(entry.AccountPub)
	if err != nil {
		return fmt.Errorf("failed to marshal the device account key: %w", err)
	}
	if ok {
		if !bytes.Equal(pinned, pub) {
			return identity.ErrAccountMismatch
		}
		return nil
	}
	if err := a.roster.PinAccount(entry.AccountID, pub); err != nil {
		return fmt.Errorf("failed to pin the contact account key: %w", err)
	}
	return nil
}
