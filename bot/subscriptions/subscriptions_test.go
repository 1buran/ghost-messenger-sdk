package subscriptions

import (
	"slices"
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

func TestServiceSubscribeAndList(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if err := svc.Subscribe("ghost-1", "sports"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.Subscribe("ghost-1", "news"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.Subscribe("ghost-2", "news"); err != nil {
		t.Fatal("❌", err)
	}

	got, err := svc.Subscriptions("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 2 {
		t.Fatalf("❌ Subscriptions returned %d topics, want 2", len(got))
	}
	for _, topic := range got {
		if !slices.Contains([]string{"sports", "news"}, string(topic)) {
			t.Fatalf("❌ unexpected topic %q", topic)
		}
	}
}

func TestServiceUnsubscribe(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if err := svc.Subscribe("ghost-1", "sports"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.Unsubscribe("ghost-1", "sports"); err != nil {
		t.Fatal("❌", err)
	}

	got, err := svc.Subscriptions("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 0 {
		t.Fatalf("❌ Subscriptions after Unsubscribe = %q, want empty", got)
	}
}

func TestServiceDeleteAllSubscriptions(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	for _, topic := range []string{"a", "b"} {
		if err := svc.Subscribe("ghost-1", topic); err != nil {
			t.Fatal("❌", err)
		}
	}

	if err := svc.DeleteAllSubscriptions("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	got, err := svc.Subscriptions("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 0 {
		t.Fatalf("❌ Subscriptions after DeleteAll = %q, want empty", got)
	}
}

func TestServiceSubscribeConfirmation(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if err := svc.RegisterSubscribeNotify("sub-1", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	user, err := svc.SubscribeConfirmation("sub-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if user != "ghost-1" {
		t.Fatalf("❌ SubscribeConfirmation = %q, want ghost-1", user)
	}
}

func TestServiceDeleteSubscribeNotifiesDropsOnlyTheNotifiesOfTheUser(t *testing.T) {
	t.Parallel()

	svc := NewService(testRepo{db: newTestDB(t)})

	if err := svc.RegisterSubscribeNotify("sub-1", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := svc.RegisterSubscribeNotify("sub-2", "ghost-2"); err != nil {
		t.Fatal("❌", err)
	}

	if err := svc.DeleteSubscribeNotifies("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	if user, err := svc.SubscribeConfirmation("sub-1"); err == nil {
		t.Fatalf("❌ SubscribeConfirmation of the dropped notify = %q, want an error", user)
	}
	if user, err := svc.SubscribeConfirmation("sub-2"); err != nil || user != "ghost-2" {
		t.Fatalf("❌ SubscribeConfirmation of the other user = %q, %v, want ghost-2, nil", user, err)
	}
}
