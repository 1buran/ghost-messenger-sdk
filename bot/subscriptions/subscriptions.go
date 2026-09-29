package subscriptions

import (
	"bytes"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const (
	subscriptionsPrefix = "subscriptions:" // follow topics

	subscribePrefix = "sub:"
)

type Repository interface {
	Database() *badger.DB
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) Subscriptions(user types.GhostID) (subscriptions [][]byte, err error) {
	me := []byte(subscriptionsPrefix + string(user) + ":")
	add := func(key []byte) bool {
		if topic, ok := bytes.CutPrefix(key, me); ok {
			subscriptions = append(subscriptions, topic)
		}
		return true
	}

	err = dbutil.Scan(s.repo.Database(), []byte(subscriptionsPrefix), add)
	return
}

// DeleteAllSubscriptions removes all subscriptions of the user.
func (s *Service) DeleteAllSubscriptions(user types.GhostID) error {
	return dbutil.DeleteAll(s.repo.Database(), []byte(subscriptionsPrefix+user))
}

// RegisterSubscribeNotify stores a pending subscribe notification for msgID.
func (s *Service) RegisterSubscribeNotify(msgID string, user types.GhostID) error {
	return dbutil.Save(s.repo.Database(), subscribePrefix+msgID, []byte(user))
}

// DeleteSubscribeNotifies drops the pending subscribe notifications of the user:
// the bot calls it when the user leaves with /stop, so the records of the users
// that came and went do not pile up in the database. The notifications are keyed
// by the message they answer, not by the user, so this walks the records of the
// prefix; /stop is rare enough for that cost.
func (s *Service) DeleteSubscribeNotifies(user types.GhostID) error {
	var keys [][]byte

	err := s.repo.Database().View(func(txn *badger.Txn) error {
		prefix := []byte(subscribePrefix)
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			val, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			if types.GhostID(val) == user {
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

// Subscribe saves a subscription of the user to the topic.
func (s *Service) Subscribe(user types.GhostID, topic string) error {
	key := subscriptionsPrefix + string(user) + ":" + topic // follow:123Qs...:breaking news!
	return dbutil.Save(s.repo.Database(), key, []byte("1"))
}

// Unsubscribe removes the user's subscription to the topic.
func (s *Service) Unsubscribe(user types.GhostID, topic string) error {
	key := subscriptionsPrefix + string(user) + ":" + topic // follow:123Qs...:breaking news!
	return dbutil.Delete(s.repo.Database(), key)
}

func (s *Service) SubscribeConfirmation(subID string) (user types.GhostID, _ error) {
	data, err := dbutil.Load(s.repo.Database(), subscribePrefix+subID)
	if err != nil {
		return "", err
	}
	return types.GhostID(data), nil
}
