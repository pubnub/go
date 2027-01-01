package pubnub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// subscribeCursor is where a subscribe request asks to start: its query parameters tt and tr. The
// client leaves out tt when it is zero.
type subscribeCursor struct{ timetoken, region string }

var (
	fromZero        = subscribeCursor{"", "0"}
	fromFirstAnswer = subscribeCursor{"17000000000000001", "1"}
)

// subscribeCursorServer notes the cursor of each subscribe request. It answers each request without
// a timetoken with a newer one, in another region, and holds the requests that have a timetoken
// until there is a message for them.
type subscribeCursorServer struct {
	mu             sync.Mutex
	cursors        []subscribeCursor
	answered       int
	publishedAfter int              // how many were answered when the message was published, or 0
	refusal        int              // the status that refuses subscribe requests, or 0
	time           http.HandlerFunc // optional, answers the requests for the time
}

func (s *subscribeCursorServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/time/") && s.time != nil {
		s.time(w, r)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/v2/subscribe/") {
		fmt.Fprint(w, `{"status":200}`)
		return
	}

	query := r.URL.Query()
	cursor := subscribeCursor{query.Get("tt"), query.Get("tr")}
	s.mu.Lock()
	s.cursors = append(s.cursors, cursor)
	s.mu.Unlock()
	for !s.answer(w, cursor) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(time.Millisecond):
		}
	}
}

// answer returns false when there is nothing to answer yet.
func (s *subscribeCursorServer) answer(w http.ResponseWriter, cursor subscribeCursor) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.refusal != 0:
		w.WriteHeader(s.refusal)
	case cursor.timetoken == "":
		s.answered++
		fmt.Fprintf(w, `{"t":{"t":"%s","r":%d},"m":[]}`, answerTimetoken(s.answered), s.answered)
	case s.publishedAfter > 0 && cursor.timetoken <= answerTimetoken(s.publishedAfter):
		fmt.Fprint(w, `{"t":{"t":"17000000000000009","r":1},"m":[{"c":"first","d":"published"}]}`)
	default:
		return false
	}
	return true
}

func answerTimetoken(answer int) string {
	return fmt.Sprintf("1700000000000000%d", answer)
}

func (s *subscribeCursorServer) publish() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publishedAfter = s.answered
}

// refuse has each subscribe request answered with this status, also those that are held, until it
// is called with 0.
func (s *subscribeCursorServer) refuse(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusal = status
}

// waitForCursors returns the cursors of the first n subscribe requests, once there are that many.
func (s *subscribeCursorServer) waitForCursors(t *testing.T, n int) []subscribeCursor {
	t.Helper()
	var cursors []subscribeCursor
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		cursors = append([]subscribeCursor{}, s.cursors...)
		return len(cursors) >= n
	}, 5*time.Second, 5*time.Millisecond, "fewer than %d subscribe requests", n)
	return cursors[:n]
}

func newSubscribeCursorClient(t *testing.T) (*PubNub, *subscribeCursorServer) {
	server := &subscribeCursorServer{}
	pn := NewPubNub(server.start(t))
	t.Cleanup(pn.Destroy)
	return pn, server
}

// start returns the configuration of a client that uses this server.
func (s *subscribeCursorServer) start(t *testing.T) *Config {
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	cfg := NewConfigWithUserId(UserId("user"))
	cfg.SubscribeKey = "sub-key"
	cfg.Origin = strings.TrimPrefix(srv.URL, "http://")
	cfg.Secure = false
	return cfg
}

// waitForSavedTimetoken returns the timetoken that the client goes on from after its first change of
// subscriptions. It first asks without a timetoken again, and then goes on from the saved one, with
// the region of that latest answer.
func (s *subscribeCursorServer) waitForSavedTimetoken(t *testing.T) string {
	t.Helper()
	return s.waitForCursors(t, 4)[3].timetoken
}

func subscribeToFirst(pn *PubNub) {
	pn.Subscribe().Channels([]string{"first"}).Execute()
}

// subscribeToAllKinds subscribes to channels and a group, and to the presence of each.
func subscribeToAllKinds(pn *PubNub) {
	pn.Subscribe().Channels([]string{"first", "second"}).ChannelGroups([]string{"group"}).WithPresence(true).Execute()
}

func unsubscribeFromFirst(pn *PubNub) {
	pn.Unsubscribe().Channels([]string{"first"}).Execute()
}

func TestSubscribeAfterUnsubscribingFromEverythingStartsFromZero(t *testing.T) {
	for _, tc := range []struct {
		name        string
		subscribe   func(*PubNub)
		unsubscribe func(*PubNub)
		next        string
	}{
		{"UnsubscribeAll, then the same channel", subscribeToFirst, (*PubNub).UnsubscribeAll, "first"},
		{"UnsubscribeAll, then another channel", subscribeToFirst, (*PubNub).UnsubscribeAll, "another"},
		{"UnsubscribeAll with groups and presence", subscribeToAllKinds, (*PubNub).UnsubscribeAll, "first"},
		{"the last channel by name", subscribeToFirst, unsubscribeFromFirst, "another"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pn, server := newSubscribeCursorClient(t)
			tc.subscribe(pn)
			require.Equal(t, []subscribeCursor{fromZero, fromFirstAnswer}, server.waitForCursors(t, 2))

			tc.unsubscribe(pn)
			pn.Subscribe().Channels([]string{tc.next}).Execute()

			fromSecondAnswer := subscribeCursor{"17000000000000002", "2"}
			assert.Equal(t, []subscribeCursor{fromZero, fromSecondAnswer}, server.waitForCursors(t, 4)[2:])
		})
	}
}

func TestSubscribeAfterUnsubscribingFromEverythingUsesTheTimetokenOfTheApp(t *testing.T) {
	pn, server := newSubscribeCursorClient(t)
	subscribeToFirst(pn)
	server.waitForCursors(t, 2)

	pn.UnsubscribeAll()
	pn.Subscribe().Channels([]string{"first"}).Timetoken(16000000000000000).Execute()

	assert.Equal(t, "16000000000000000", server.waitForSavedTimetoken(t))
}

func TestUnsubscribeKeepsTheTimetokenWhileAnythingIsSubscribed(t *testing.T) {
	for _, tc := range []struct {
		name        string
		subscribe   func(*PubNub)
		unsubscribe func(*PubNub)
	}{
		{"a channel, without groups", func(pn *PubNub) {
			pn.Subscribe().Channels([]string{"first", "second"}).Execute()
		}, unsubscribeFromFirst},
		{"channels, a group and the presence of both", subscribeToAllKinds, unsubscribeFromFirst},
		{"only a group", func(pn *PubNub) {
			pn.Subscribe().Channels([]string{"first"}).ChannelGroups([]string{"group"}).Execute()
		}, unsubscribeFromFirst},
		{"only the presence of a channel", func(pn *PubNub) {
			pn.Subscribe().Channels([]string{"first"}).WithPresence(true).Execute()
		}, unsubscribeFromFirst},
		{"only the presence of a group", func(pn *PubNub) {
			pn.Subscribe().ChannelGroups([]string{"group"}).WithPresence(true).Execute()
		}, func(pn *PubNub) {
			pn.Unsubscribe().ChannelGroups([]string{"group"}).Execute()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pn, server := newSubscribeCursorClient(t)
			tc.subscribe(pn)
			require.Equal(t, []subscribeCursor{fromZero, fromFirstAnswer}, server.waitForCursors(t, 2))

			tc.unsubscribe(pn)

			assert.Equal(t, fromFirstAnswer.timetoken, server.waitForSavedTimetoken(t))
		})
	}
}

func TestSubscribeAfterARefusalGoesOnFromTheOldTimetoken(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		refusals int
	}{
		{"403", 403, 1},
		{"400", 400, 1},
		{"530", 530, 1},
		{"403, and again for the next subscribe", 403, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pn, server := newSubscribeCursorClient(t)
			messages := listenForMessages(t, pn)
			subscribeToFirst(pn)
			server.waitForCursors(t, 2)

			server.refuse(tc.status)
			waitUntilUnsubscribed(t, pn)
			for range tc.refusals - 1 {
				subscribeToFirst(pn)
				waitUntilUnsubscribed(t, pn)
			}
			server.refuse(0)
			server.publish()
			subscribeToFirst(pn)

			select {
			case message := <-messages:
				assert.Equal(t, "published", message)
			case <-time.After(5 * time.Second):
				assert.Fail(t, "the message that was published in between was not delivered")
			}
		})
	}
}

func TestSubscribeAfterTheLastReconnectionAttemptGoesOnFromTheOldTimetoken(t *testing.T) {
	server := &subscribeCursorServer{}
	var attempts atomic.Int32
	server.time = func(w http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) == 1 {
			server.waitForCursors(t, 2)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, `[17000000000000000]`)
	}
	cfg := server.start(t)
	cfg.PNReconnectionPolicy = PNLinearPolicy
	cfg.MaximumReconnectionRetries = 1
	pn := NewPubNub(cfg)
	t.Cleanup(pn.UnsubscribeAll) // Destroy can block after the last attempt

	subscribeToFirst(pn)
	server.waitForCursors(t, 2)
	waitUntilUnsubscribed(t, pn)
	subscribeToFirst(pn)

	assert.Equal(t, fromFirstAnswer.timetoken, server.waitForSavedTimetoken(t))
}

func listenForMessages(t *testing.T, pn *PubNub) <-chan interface{} {
	listener := NewListener()
	pn.AddListener(listener)
	messages := make(chan interface{}, 10)
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case <-listener.Status:
			case message := <-listener.Message:
				messages <- message.Message
			case <-done:
				return
			}
		}
	}()
	return messages
}

// waitUntilUnsubscribed waits for the client to unsubscribe from everything by itself.
func waitUntilUnsubscribed(t *testing.T, pn *PubNub) {
	t.Helper()
	require.Eventually(t, func() bool { return len(pn.GetSubscribedChannels()) == 0 }, 5*time.Second, time.Millisecond,
		"still subscribed")
	time.Sleep(50 * time.Millisecond) // until the subscribe loop has ended too
}
