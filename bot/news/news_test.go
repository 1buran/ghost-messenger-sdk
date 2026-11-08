package news

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/storage/events"
	"github.com/1buran/ghost-messenger/types"
)

type fakeEvents struct {
	trackedPrefix string
	trackedTag    string
	trackedData   []byte
	trackedTTL    time.Duration
	trackID       string

	events []struct {
		key  []byte
		id   []byte
		data []byte
	}
}

func (f *fakeEvents) TrackEvent(prefix, tag string, data []byte) (string, error) {
	f.trackedPrefix, f.trackedTag, f.trackedData = prefix, tag, data
	f.trackID = prefix + tag + "id-1"
	return f.trackID, nil
}

func (f *fakeEvents) TrackEventWithTTL(prefix, tag string, data []byte, ttl time.Duration) (string, error) {
	f.trackedPrefix, f.trackedTag, f.trackedData, f.trackedTTL = prefix, tag, data, ttl
	f.trackID = prefix + tag + "id-1"
	return f.trackID, nil
}

func (f *fakeEvents) IterEvents(prefix, tag, afterID []byte, fn events.IterFunc) error {
	keyPrefix := append(append([]byte{}, prefix...), tag...)
	for _, e := range f.events {
		if !bytes.HasPrefix(e.key, keyPrefix) {
			continue
		}
		if afterID != nil && bytes.Equal(e.id, afterID) {
			continue
		}
		if !fn(e.id, e.data) {
			break
		}
	}
	return nil
}

type fakeSubs struct {
	topics [][]byte
}

func (f *fakeSubs) Subscriptions(types.GhostID) ([][]byte, error) {
	return f.topics, nil
}

type fakeSender struct {
	htmlID    string
	htmlText  string
	htmlTo    types.GhostID
	textID    string
	textText  string
	textTo    types.GhostID
	sendError error
}

func (f *fakeSender) SendRawHTML(html string, to types.GhostID) (string, error) {
	f.htmlID, f.htmlText, f.htmlTo = "html-1", html, to
	return f.htmlID, f.sendError
}

func (f *fakeSender) SendText(text string, to types.GhostID) (string, error) {
	f.textID, f.textText, f.textTo = "text-1", text, to
	return f.textID, f.sendError
}

type fakePusher struct {
	lastRead        []byte
	updatedEventIDs []string
}

func (f *fakePusher) LastRead(types.GhostID) ([]byte, error) {
	return f.lastRead, nil
}

func (f *fakePusher) UpdateLastRead(_ types.GhostID, pos string) error {
	f.updatedEventIDs = append(f.updatedEventIDs, pos)
	return nil
}

func TestPrefix(t *testing.T) {
	t.Parallel()

	s := NewService(&fakeEvents{}, &fakeSubs{}, &fakeSender{}, &fakePusher{})

	if got := s.Prefix(true); got != "news:html:" {
		t.Fatalf("❌ Prefix(true) = %q, want news:html:", got)
	}
	if got := s.Prefix(false); got != "news:text:" {
		t.Fatalf("❌ Prefix(false) = %q, want news:text:", got)
	}
}

func TestPublish(t *testing.T) {
	t.Parallel()

	events := &fakeEvents{}
	s := NewService(events, &fakeSubs{}, &fakeSender{}, &fakePusher{})

	id, err := s.Publish("topic", []byte("content"), true)
	if err != nil {
		t.Fatal("❌", err)
	}
	if id != "news:html:topic:id-1" {
		t.Fatalf("❌ Publish id = %q, want news:html:topic:id-1", id)
	}
	if events.trackedPrefix != "news:html:" || events.trackedTag != "topic:" {
		t.Fatalf("❌ TrackEvent(%q, %q), want (news:html:, topic:)", events.trackedPrefix, events.trackedTag)
	}
	if string(events.trackedData) != "content" {
		t.Fatalf("❌ TrackEvent data = %q, want content", events.trackedData)
	}
}

func TestPublishWithTTL(t *testing.T) {
	t.Parallel()

	events := &fakeEvents{}
	s := NewService(events, &fakeSubs{}, &fakeSender{}, &fakePusher{})

	_, err := s.PublishWithTTL("topic", []byte("content"), false, time.Hour)
	if err != nil {
		t.Fatal("❌", err)
	}
	if events.trackedPrefix != "news:text:" || events.trackedTTL != time.Hour {
		t.Fatalf("❌ TrackEventWithTTL(%q, %v), want (news:text:, 1h0m0s)",
			events.trackedPrefix, events.trackedTTL)
	}
}

func TestFetchSendsUnreadNews(t *testing.T) {
	t.Parallel()

	events := &fakeEvents{events: []struct {
		key  []byte
		id   []byte
		data []byte
	}{
		{key: []byte("news:html:topic:id-1"), id: []byte("id-1"), data: []byte("<b>  html</b>")},
		{key: []byte("news:text:topic:id-2"), id: []byte("id-2"), data: []byte("plain\ntext")},
		{key: []byte("news:html:other:id-3"), id: []byte("id-3"), data: []byte("skip me")},
	}}
	subs := &fakeSubs{topics: [][]byte{[]byte("topic")}}
	sender := &fakeSender{}
	pusher := &fakePusher{lastRead: []byte("id-0")}

	s := NewService(events, subs, sender, pusher)
	s.Fetch("ghost-1")

	if sender.htmlTo != "ghost-1" || sender.htmlText != "<b> html</b>" {
		t.Fatalf("❌ SendRawHTML(%q, %q), want (ghost-1, <b> html</b>)", sender.htmlTo, sender.htmlText)
	}
	if sender.textTo != "ghost-1" || sender.textText != "plain<br>text" {
		t.Fatalf("❌ SendText(%q, %q), want (ghost-1, plain<br>text)", sender.textTo, sender.textText)
	}
	if want := []string{"id-1", "id-2"}; !slices.Equal(pusher.updatedEventIDs, want) {
		t.Fatalf("❌ UpdateLastRead calls = %v, want %v: every sent event must advance the cursor",
			pusher.updatedEventIDs, want)
	}
}

func TestFetchSkipsEventsBeforeCursor(t *testing.T) {
	t.Parallel()

	events := &fakeEvents{events: []struct {
		key  []byte
		id   []byte
		data []byte
	}{
		{key: []byte("news:html:topic:id-1"), id: []byte("id-1"), data: []byte("old")},
		{key: []byte("news:html:topic:id-3"), id: []byte("id-3"), data: []byte("new")},
	}}

	sender := &fakeSender{}
	pusher := &fakePusher{lastRead: []byte("id-2")}

	s := NewService(events, &fakeSubs{topics: [][]byte{[]byte("topic")}}, sender, pusher)
	s.Fetch("ghost-1")

	// id-1 sorts before the cursor: the event iterator may still yield it after
	// seeking by the timestamp, but Fetch must not send it again.
	if sender.htmlText != "new" {
		t.Fatalf("❌ SendRawHTML(%q), want the event after the cursor", sender.htmlText)
	}
	if want := []string{"id-3"}; !slices.Equal(pusher.updatedEventIDs, want) {
		t.Fatalf("❌ UpdateLastRead calls = %v, want %v", pusher.updatedEventIDs, want)
	}
}

func TestFetchDoesNotAdvanceOnSendError(t *testing.T) {
	t.Parallel()

	events := &fakeEvents{events: []struct {
		key  []byte
		id   []byte
		data []byte
	}{
		{key: []byte("news:html:topic:id-1"), id: []byte("id-1"), data: []byte("html")},
	}}

	sender := &fakeSender{sendError: errors.New("stream failed after the write")}
	pusher := &fakePusher{}

	s := NewService(events, &fakeSubs{topics: [][]byte{[]byte("topic")}}, sender, pusher)
	s.Fetch("ghost-1")

	if len(pusher.updatedEventIDs) != 0 {
		t.Fatalf("❌ UpdateLastRead calls = %v, want none: a failed send must stay unread",
			pusher.updatedEventIDs)
	}
}
