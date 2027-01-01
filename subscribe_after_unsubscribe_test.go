package pubnub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
// a timetoken with a newer one, in another region, and holds the requests that have a timetoken.
type subscribeCursorServer struct {
	mu       sync.Mutex
	cursors  []subscribeCursor
	answered int
}

func (s *subscribeCursorServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/v2/subscribe/") {
		fmt.Fprint(w, `{"status":200}`)
		return
	}

	query := r.URL.Query()
	cursor := subscribeCursor{query.Get("tt"), query.Get("tr")}
	s.mu.Lock()
	s.cursors = append(s.cursors, cursor)
	if cursor.timetoken == "" {
		s.answered++
	}
	answered := s.answered
	s.mu.Unlock()

	if cursor.timetoken != "" {
		<-r.Context().Done()
		return
	}
	fmt.Fprintf(w, `{"t":{"t":"1700000000000000%d","r":%d},"m":[]}`, answered, answered)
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
	srv := httptest.NewServer(server)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	cfg := NewConfigWithUserId(UserId("user"))
	cfg.SubscribeKey = "sub-key"
	cfg.Origin = strings.TrimPrefix(srv.URL, "http://")
	cfg.Secure = false
	pn := NewPubNub(cfg)
	t.Cleanup(pn.Destroy)
	return pn, server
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
