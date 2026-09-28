package subscriptions

import (
	"bytes"

	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
	"github.com/1buran/ghost-messenger/ghost/types"
	"github.com/dgraph-io/badger/v4"
)

const (
	subscriptionsPrefix = "subscriptions:" // follow topics

	subscribePrefix   = "sub:"
	unsubscribePrefix = "uns:"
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

// RegisterUnsubscribeNotify stores a pending unsubscribe notification for msgID.
func (s *Service) RegisterUnsubscribeNotify(msgID string, user types.GhostID) error {
	return dbutil.Save(s.repo.Database(), unsubscribePrefix+msgID, []byte(user))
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

func (s *Service) UnsubscribeConfirmation(subID string) (user types.GhostID, _ error) {
	data, err := dbutil.Load(s.repo.Database(), unsubscribePrefix+subID)
	if err != nil {
		return "", err
	}
	return types.GhostID(data), nil
}
