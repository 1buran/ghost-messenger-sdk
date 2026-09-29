package pusher

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const (
	pushPrefix = "push:" // user pushes
	readPrefix = "read:" // user reads
)

type Repository interface {
	Database() *badger.DB
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// logger is the package logger, scoped with the "pusher" component.
var logger = logging.New("pusher")

func (s *Service) TrackPush(msgID, eventID string, user types.GhostID) error {
	key := pushPrefix + msgID
	val := eventID + ":" + string(user)
	logger.Debug("track push", "key", key, "value", val)
	return dbutil.SaveWithTTL(s.repo.Database(), key, []byte(val), 5*time.Minute)
}

func (s *Service) LastRead(user types.GhostID) ([]byte, error) {
	cursorPos, err := dbutil.Load(s.repo.Database(), readPrefix+string(user))
	if err != nil && !errors.Is(err, badger.ErrKeyNotFound) {
		return nil, err
	}
	return cursorPos, nil
}

func (s *Service) UpdateLastRead(user types.GhostID, pos string) error {
	return dbutil.Save(s.repo.Database(), readPrefix+string(user), []byte(pos))
}

// DeleteLastRead drops the read cursor of the user: the bot calls it when the
// user leaves with /stop, so a subscription of a later visit does not resume
// the cursor of the previous one.
func (s *Service) DeleteLastRead(user types.GhostID) error {
	return dbutil.Delete(s.repo.Database(), readPrefix+string(user))
}

func (s *Service) AckProcessing(ackMessage string) {
	if err := s.repo.Database().Update(func(txn *badger.Txn) error {
		key := []byte(pushPrefix + ackMessage)
		item, err := txn.Get(key)
		if err != nil {
			if errors.Is(err, badger.ErrKeyNotFound) {
				return nil // this was an Ack on other message, not news push
			}
			return err
		}

		logger.Debug("push found", "key", string(key))

		val, _ := item.ValueCopy(nil)
		parts := bytes.Split(val, []byte(":"))
		if len(parts) != 2 { // ubknown format, ignore
			return fmt.Errorf("invalid data format, want: %q, got: %s", "eventID:peerID", val)
		}

		eventID, peerID := parts[0], parts[1]
		k := append([]byte(readPrefix), peerID...)

		logger.Debug("update read cursor", "key", string(k), "event_id", string(eventID))
		if err := txn.Set(k, eventID); err != nil {
			return err
		}
		logger.Debug("delete push", "key", string(key))
		return txn.Delete(key)
	}); err != nil {
		logger.Fail("failed to process ack", "error", err)
	}
}
