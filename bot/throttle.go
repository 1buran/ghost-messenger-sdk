package bot

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/types"
)

// throttler allows an action at most once per delay: while the user is inside
// delay after the last allowed action, the next one is refused. Records of the
// users that stopped are dropped after ttl, which is ten delays, so the map
// stays bounded by maxUsers and a user who comes back later starts from scratch.
type throttler struct {
	mu       sync.Mutex
	users    map[types.GhostID]time.Time // userID -> the time of the last allowed action
	delay    time.Duration               // the minimum interval between allowed actions
	ttl      time.Duration               // a record idle for ttl is dropped
	maxUsers int                         // the max number of records kept at once
	stop     <-chan struct{}
}

var (
	errUserThrottled     = errors.New("user is throttled")
	errMaxUsers          = errors.New("max users is reached")
	errBadThrottleParams = errors.New("bad throttle params")
)

// newThrottler starts the throttler and the goroutine that drops the stale
// records every ttl; the stop channel ends that goroutine.
func newThrottler(stop <-chan struct{}, maxUsers int, delay time.Duration) (*throttler, error) {
	var err error
	if delay <= 0 {
		err = errors.Join(err, fmt.Errorf("bad delay: %s", delay))
	}
	if maxUsers <= 0 {
		err = errors.Join(err, fmt.Errorf("bad max users: %d", maxUsers))
	}
	if err != nil {
		return nil, errors.Join(errBadThrottleParams, err)
	}

	t := &throttler{
		stop:     stop,
		users:    make(map[types.GhostID]time.Time),
		delay:    delay,
		ttl:      10 * delay,
		maxUsers: maxUsers,
	}

	go t.sweeper()

	return t, nil
}

func (t *throttler) sweeper() {
	ticker := time.NewTicker(t.ttl)
	defer ticker.Stop()

	for {
		select {
		case <-t.stop:
			return
		case <-ticker.C:
			t.delExpired()
		}
	}
}

// Allow reports whether the user may act now: nil error means yes, errUserThrottled
// means the user is inside delay after the previous action, and errMaxUsers
// means no new records can be tracked.
func (t *throttler) Allow(userID types.GhostID) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()

	last, ok := t.users[userID]
	if ok && now.Sub(last) <= t.delay {
		return errUserThrottled
	}

	// The sweeper frees the slots of the users that stopped, so maxUsers caps
	// the number of users seen within the last ttl.
	if !ok && len(t.users) >= t.maxUsers {
		return errMaxUsers
	}

	t.users[userID] = now
	return nil
}

// Allowed reports whether the user may act now, regardless of the reason.
func (t *throttler) Allowed(userID types.GhostID) bool {
	return t.Allow(userID) == nil
}

func (t *throttler) delExpired() {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	for id, last := range t.users {
		if now.Sub(last) >= t.ttl {
			delete(t.users, id)
		}
	}
}
