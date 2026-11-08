package pusher

import (
	"bytes"
	"errors"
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

// UpdateLastRead moves the read cursor forward. A position older than the
// current cursor is ignored: events may be sent out of order across topics,
// and the cursor must never move backward.
func (s *Service) UpdateLastRead(user types.GhostID, pos string) error {
	return s.repo.Database().Update(func(txn *badger.Txn) error {
		return moveCursor(txn, []byte(user), []byte(pos))
	})
}

// moveCursor moves the read cursor of user forward to pos. An older pos is
// ignored.
func moveCursor(txn *badger.Txn, user, pos []byte) error {
	key := append([]byte(readPrefix), user...)

	if cursor, err := txn.Get(key); err == nil {
		read, err := cursor.ValueCopy(nil)
		if err != nil {
			return err
		}
		if bytes.Compare(pos, read) <= 0 {
			return nil
		}
	} else if !errors.Is(err, badger.ErrKeyNotFound) {
		return err
	}

	return txn.Set(key, pos)
}

// DeleteLastRead drops the read cursor of the user: the bot calls it when the
// user leaves with /stop, so a subscription of a later visit does not resume
// the cursor of the previous one.
func (s *Service) DeleteLastRead(user types.GhostID) error {
	return dbutil.Delete(s.repo.Database(), readPrefix+string(user))
}

// DeletePushes drops the pushes of the user that are still waiting for an ack:
// the bot calls it when the user leaves with /stop, so an ack that arrives
// later does not restore the read cursor of a user the bot has forgotten.
func (s *Service) DeletePushes(user types.GhostID) error {
	suffix := []byte(":" + user)

	var keys [][]byte
	err := s.repo.Database().View(func(txn *badger.Txn) error {
		prefix := []byte(pushPrefix)
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			val, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			if bytes.HasSuffix(val, suffix) {
				keys = append(keys, item.KeyCopy(nil)) // note: the key is reused by the iterator
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if len(keys) == 0 {
		return nil
	}

	return s.repo.Database().Update(func(txn *badger.Txn) error {
		for _, key := range keys {
			if err := txn.Delete(key); err != nil {
				return err
			}
		}
		return nil
	})
}

// AckProcessing drops the push record of an acknowledged message. The read
// cursor is moved by a successful send, not by an ACK: a lost or out-of-order
// ACK must not cause the same event to be sent again.
func (s *Service) AckProcessing(ackMessage string) {
	if err := dbutil.Delete(s.repo.Database(), pushPrefix+ackMessage); err != nil {
		logger.Fail("failed to process ack", "error", err)
	}
}
