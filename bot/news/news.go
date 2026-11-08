package news

import (
	"bytes"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/storage/events"
	"github.com/1buran/ghost-messenger/types"
)

const (
	htmlPrefix = "news:html:" // user news in html format
	textPrefix = "news:text:" // user news in text format
)

type EventsRepository interface {
	IterEvents(prefix, tag, afterID []byte, fn events.IterFunc) error
	TrackEvent(prefix, tag string, data []byte) (id string, err error)
	TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (id string, err error)
}

type SubscriptionsRepository interface {
	Subscriptions(user types.GhostID) (subscriptions [][]byte, err error)
}

type Sender interface {
	SendRawHTML(html string, to types.GhostID) (string, error)
	SendText(text string, to types.GhostID) (string, error)
}

type Pusher interface {
	LastRead(user types.GhostID) ([]byte, error)
	UpdateLastRead(user types.GhostID, pos string) error
}

type Service struct {
	events EventsRepository
	subs   SubscriptionsRepository
	sender Sender
	pusher Pusher
}

func NewService(
	events EventsRepository,
	subs SubscriptionsRepository,
	sender Sender,
	pusher Pusher,
) *Service {
	return &Service{
		events: events,
		subs:   subs,
		sender: sender,
		pusher: pusher,
	}
}

// logger is the package logger, scoped with the "news" component.
var logger = logging.New("news")

func (s *Service) Prefix(html bool) string {
	if html {
		return htmlPrefix
	}
	return textPrefix
}

// Publish saves news to the database and returns its event ID.
// Other goroutines may fetch the news later (see Fetch) and send it to users.
func (s *Service) Publish(topic string, content []byte, html bool) (string, error) {
	return s.events.TrackEvent(s.Prefix(html), topic+":", content)
}

// PublishWithTTL saves news with a time-to-live and returns its event ID.
// A good default TTL is 30 days; keeping all news forever wastes storage space.
func (s *Service) PublishWithTTL(topic string, content []byte, html bool, ttl time.Duration) (id string, err error) {
	return s.events.TrackEventWithTTL(s.Prefix(html), topic+":", content, ttl)
}

// Fetch delivers the user's unread news to them. A successful send advances the
// read cursor at once, so the next Fetch never waits for an ACK that may be
// lost; a send error leaves the event unread and is retried.
func (s *Service) Fetch(user types.GhostID) {
	logger.Debug("fetching news", "user", user)

	cursorPos, err := s.pusher.LastRead(user)
	if err != nil {
		logger.Warn("failed to load read cursor", "user", user, "error", err)
	}
	logger.Debug("read position loaded", "user", user, "cursor", string(cursorPos))

	topics, err := s.subs.Subscriptions(user)
	if err != nil {
		logger.Fail("failed to get subscriptions", "user", user, "error", err)
	}

	htmPrefix := []byte(htmlPrefix)
	txtPrefix := []byte(textPrefix)

	stopper := func(limit int) func() bool {
		var n int
		return func() bool {
			n++
			return n <= limit
		}
	}

	// pos is the last event this Fetch handled. IterEvents seeks by the
	// timestamp part of the cursor, so an event with the same timestamp but an
	// older suffix may still come out; skip it, or it would be sent again on
	// every Fetch.
	pos := bytes.Clone(cursorPos)

	move := func(eventID []byte) bool {
		if err := s.pusher.UpdateLastRead(user, string(eventID)); err != nil {
			logger.Fail("failed to update read cursor", "user", user, "error", err)
			return false
		}
		pos = bytes.Clone(eventID)
		return true
	}

	for _, topic := range topics {
		topic = append(topic, []byte(":")...)
		stophtm := stopper(5) // do not spam users: end maximum 5 html messages in minute
		_ = s.events.IterEvents(htmPrefix, topic, cursorPos, func(eventID []byte, data []byte) bool {
			if bytes.Compare(eventID, pos) <= 0 {
				return true
			}

			logger.Debug("iterating", "event_id", string(eventID))
			safeText := htmlpart.ForceOneLine(data)
			_, err := s.sender.SendRawHTML(string(safeText), user)
			if err != nil {
				logger.Fail("failed to send news", "user", user, "error", err)
				return false
			}

			if !move(eventID) {
				return false
			}
			return stophtm()
		})

		stoptxt := stopper(5) // do not spam users: end maximum 5 text messages in minute
		_ = s.events.IterEvents(txtPrefix, topic, cursorPos, func(eventID []byte, data []byte) bool {
			if bytes.Compare(eventID, pos) <= 0 {
				return true
			}

			safeText := strings.ReplaceAll(string(data), "\n", "<br>")
			_, err := s.sender.SendText(safeText, user)
			if err != nil {
				logger.Fail("failed to send news", "user", user, "error", err)
				return false
			}

			if !move(eventID) {
				return false
			}
			return stoptxt()
		})
	}
}
