package news

import (
	"strings"
	"sync"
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
	TrackPush(msgID, eventID string, user types.GhostID) error
	LastRead(user types.GhostID) ([]byte, error)
}

type Service struct {
	events EventsRepository
	subs   SubscriptionsRepository
	sender Sender
	pusher Pusher

	// inflight holds the users whose Fetch is running. StartNews launches a
	// Fetch every minute, and a slow send may outlive the interval; a second
	// Fetch for the same user would start from the same cursor and deliver the
	// same events again.
	inflight sync.Map // types.GhostID -> struct{}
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

// Fetch delivers the user's unread news to them. A Fetch already running for
// the same user makes this call a no-op: both would read the same cursor and
// send the same events.
func (s *Service) Fetch(user types.GhostID) {
	if _, loaded := s.inflight.LoadOrStore(user, struct{}{}); loaded {
		logger.Debug("fetch already in progress", "user", user)
		return
	}
	defer s.inflight.Delete(user)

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

	for _, topic := range topics {
		topic = append(topic, []byte(":")...)
		stophtm := stopper(5) // do not spam users: end maximum 5 html messages in minute
		_ = s.events.IterEvents(htmPrefix, topic, cursorPos, func(eventID []byte, data []byte) bool {
			logger.Debug("iterating", "event_id", string(eventID))
			safeText := htmlpart.ForceOneLine(data)
			msgID, err := s.sender.SendRawHTML(string(safeText), user)

			// A send error leaves delivery unknown: the frame may have been
			// written before the stream failed. Track the push anyway, so an
			// ACK — the only proof of delivery — still advances the read
			// cursor instead of being dropped. Without an ACK the event stays
			// unread and is retried.
			if msgID != "" {
				if trackErr := s.pusher.TrackPush(msgID, string(eventID), user); trackErr != nil {
					logger.Fail("failed to track push", "user", user, "error", trackErr)
				}
			}

			if err != nil {
				logger.Fail("failed to send news", "user", user, "error", err)
				return false
			}
			return stophtm()
		})

		stoptxt := stopper(5) // do not spam users: end maximum 5 text messages in minute
		_ = s.events.IterEvents(txtPrefix, topic, cursorPos, func(eventID []byte, data []byte) bool {
			safeText := strings.ReplaceAll(string(data), "\n", "<br>")
			msgID, err := s.sender.SendText(safeText, user)

			// Same as for HTML: a send error leaves delivery unknown, so
			// register the push and let an ACK, if it comes, move the cursor.
			if msgID != "" {
				if trackErr := s.pusher.TrackPush(msgID, string(eventID), user); trackErr != nil {
					logger.Fail("failed to track push", "user", user, "error", trackErr)
				}
			}

			if err != nil {
				logger.Fail("failed to send news", "user", user, "error", err)
				return false
			}
			return stoptxt()
		})
	}
}
