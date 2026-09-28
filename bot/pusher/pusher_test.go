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

func TestServiceAckProcessingUnknownMessageIsNoop(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	svc.AckProcessing("unknown")

	if got, err := svc.LastRead("ghost-1"); err != nil || got != nil {
		t.Fatalf("❌ LastRead = %q, %v, want nil, nil", got, err)
	}
}
