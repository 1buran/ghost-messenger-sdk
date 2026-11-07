package pusher

import (
	"bytes"
	"testing"

	"github.com/dgraph-io/badger/v4"
)

type testRepo struct {
	db *badger.DB
}

func (r testRepo) Database() *badger.DB { return r.db }

func newTestDB(t *testing.T) *badger.DB {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestServiceLastReadAndUpdate(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if got, err := svc.LastRead("ghost-1"); err != nil || got != nil {
		t.Fatalf("❌ LastRead = %q, %v, want nil, nil", got, err)
	}

	if err := svc.UpdateLastRead("ghost-1", "cursor-1"); err != nil {
		t.Fatal("❌", err)
	}

	got, err := svc.LastRead("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, []byte("cursor-1")) {
		t.Fatalf("❌ LastRead = %q, want cursor-1", got)
	}
}

func TestServiceAckProcessing(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if err := svc.TrackPush("msg-1", "event-1", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	svc.AckProcessing("msg-1")

	got, err := svc.LastRead("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, []byte("event-1")) {
		t.Fatalf("❌ LastRead = %q, want event-1", got)
	}

	// The push tracking entry must be gone after the Ack.
	svc.AckProcessing("msg-1")
	got, err = svc.LastRead("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, []byte("event-1")) {
		t.Fatalf("❌ LastRead after second Ack = %q, want event-1", got)
	}
}

func TestServiceAckProcessingDoesNotRewindCursor(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	const (
		older  = "1794000000000000001-aaaa"
		newest = "1794000000000000002-bbbb"
	)

	// Every message travels over its own stream, so the ACK of the older
	// message may arrive after the ACK of the newer one.
	if err := svc.TrackPush("msg-new", newest, "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.TrackPush("msg-old", older, "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	svc.AckProcessing("msg-new")
	svc.AckProcessing("msg-old")

	got, err := svc.LastRead("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, []byte(newest)) {
		t.Fatalf("❌ LastRead = %q, want %q: an older Ack must not rewind the cursor", got, newest)
	}
}

func TestServiceAckProcessingUnknownMessageIsNoop(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	svc.AckProcessing("unknown")

	if got, err := svc.LastRead("ghost-1"); err != nil || got != nil {
		t.Fatalf("❌ LastRead = %q, %v, want nil, nil", got, err)
	}
}

func TestServiceDeleteLastRead(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if err := svc.UpdateLastRead("ghost-1", "cursor-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.DeleteLastRead("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	if got, err := svc.LastRead("ghost-1"); err != nil || got != nil {
		t.Fatalf("❌ LastRead after DeleteLastRead = %q, %v, want nil, nil", got, err)
	}
}

func TestServiceDeletePushesDropsOnlyThePushesOfTheUser(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if err := svc.TrackPush("push-1", "event-1", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.TrackPush("push-2", "event-2", "ghost-2"); err != nil {
		t.Fatal("❌", err)
	}

	if err := svc.DeletePushes("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	// the ack of the dropped push must not move the cursor of the user, while
	// the push of the other user is still tracked
	svc.AckProcessing("push-1")
	if got, err := svc.LastRead("ghost-1"); err != nil || got != nil {
		t.Fatalf("❌ LastRead of the dropped user = %q, %v, want nil, nil", got, err)
	}

	svc.AckProcessing("push-2")
	if got, err := svc.LastRead("ghost-2"); err != nil || !bytes.Equal(got, []byte("event-2")) {
		t.Fatalf("❌ LastRead of the other user = %q, %v, want event-2", got, err)
	}
}
