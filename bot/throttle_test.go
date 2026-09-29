package bot

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// newTestThrottler builds the throttler inside the synctest bubble: the stop
// channel has to belong to the bubble too, otherwise its goroutine is not
// durably blocked and the fake clock never moves.
func newTestThrottler(t *testing.T, stop <-chan struct{}, maxUsers int, delay time.Duration) *throttler {
	t.Helper()

	th, err := newThrottler(stop, maxUsers, delay)
	if err != nil {
		t.Fatal("❌", err)
	}
	return th
}

func TestNewThrottlerRejectsBadParams(t *testing.T) {
	t.Parallel()

	stop := make(chan struct{})
	defer close(stop)

	if _, err := newThrottler(stop, 0, time.Second); !errors.Is(err, errBadThrottleParams) {
		t.Fatalf("❌ error = %v, want errBadThrottleParams for zero maxUsers", err)
	}
	if _, err := newThrottler(stop, 1, 0); !errors.Is(err, errBadThrottleParams) {
		t.Fatalf("❌ error = %v, want errBadThrottleParams for zero delay", err)
	}
}

func TestThrottleAllowsTheFirstMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stop := make(chan struct{})
		defer close(stop)

		th := newTestThrottler(t, stop, 10, time.Second)

		if !th.Allowed("ghost-1") {
			t.Fatal("❌ the first message of a user was not allowed")
		}
	})
}

func TestThrottleCountsTheDelayFromTheAllowedMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stop := make(chan struct{})
		defer close(stop)

		th := newTestThrottler(t, stop, 10, 10*time.Second)

		if err := th.Allow("ghost-1"); err != nil {
			t.Fatal("❌", err)
		}

		// the refused message must not move the window forward: the next message
		// is allowed ten seconds after the allowed one, not ten seconds after the
		// last attempt, so a user who keeps retrying still gets through.
		time.Sleep(9 * time.Second)
		if err := th.Allow("ghost-1"); !errors.Is(err, errUserThrottled) {
			t.Fatalf("❌ error = %v, want errUserThrottled before the delay", err)
		}

		time.Sleep(1100 * time.Millisecond)
		if err := th.Allow("ghost-1"); err != nil {
			t.Fatalf("❌ error = %v, want nil after the delay since the allowed message", err)
		}
	})
}

func TestThrottleRefusesAtTheDelayBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stop := make(chan struct{})
		defer close(stop)

		th := newTestThrottler(t, stop, 10, time.Second)

		if err := th.Allow("ghost-1"); err != nil {
			t.Fatal("❌", err)
		}

		// the boundary belongs to the refusal: exactly delay after the allowed
		// message is still too early, the next nanosecond is not.
		time.Sleep(time.Second)
		if err := th.Allow("ghost-1"); !errors.Is(err, errUserThrottled) {
			t.Fatalf("❌ error = %v, want errUserThrottled at the boundary", err)
		}

		time.Sleep(time.Nanosecond)
		if err := th.Allow("ghost-1"); err != nil {
			t.Fatalf("❌ error = %v, want nil just past the boundary", err)
		}
	})
}

func TestThrottleCountsOnlyNewUsersAgainstMaxUsers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stop := make(chan struct{})
		defer close(stop)

		th := newTestThrottler(t, stop, 2, time.Second)

		if err := th.Allow("ghost-1"); err != nil {
			t.Fatal("❌", err)
		}
		if err := th.Allow("ghost-2"); err != nil {
			t.Fatal("❌", err)
		}

		if err := th.Allow("ghost-3"); !errors.Is(err, errMaxUsers) {
			t.Fatalf("❌ error = %v, want errMaxUsers for a new user on a full map", err)
		}

		// a known user inside its delay is throttled, not refused by the cap
		if err := th.Allow("ghost-1"); !errors.Is(err, errUserThrottled) {
			t.Fatalf("❌ error = %v, want errUserThrottled for a known user", err)
		}

		// and it is served once the delay passes, however full the map is
		time.Sleep(time.Second + time.Nanosecond)
		if err := th.Allow("ghost-1"); err != nil {
			t.Fatalf("❌ known user refused after its delay: %v", err)
		}
	})
}

func TestThrottleSweeperFreesTheSlotOfAStoppedUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stop := make(chan struct{})
		defer close(stop)

		// one user only, so the freed slot is visible through the cap
		th := newTestThrottler(t, stop, 1, time.Second)

		if err := th.Allow("ghost-1"); err != nil {
			t.Fatal("❌", err)
		}

		if err := th.Allow("ghost-2"); !errors.Is(err, errMaxUsers) {
			t.Fatalf("❌ error = %v, want errMaxUsers while the slot is taken", err)
		}

		// ttl is ten delays and the sweeper ticks once per ttl: the record of the
		// user that stopped is dropped, and the slot is free for a new user.
		time.Sleep(10*time.Second + time.Millisecond)
		synctest.Wait()

		if err := th.Allow("ghost-2"); err != nil {
			t.Fatalf("❌ error = %v, want the slot to be freed by the sweeper", err)
		}
	})
}
