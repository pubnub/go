package pubnub

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const plainTimetoken = "17988111111111111"

// failingSubscribe is a client that subscribes against a local server. The server answers the
// first request with a timetoken, and the requests that carry it with longPoll.
type failingSubscribe struct {
	timetoken string
	userID    string
	channel   string
	longPoll  http.HandlerFunc

	// Optional.
	firstRequest http.HandlerFunc // answers the first request instead
	configure    func(*Config)
	transport    http.RoundTripper // of the subscribe client

	pn         *PubNub
	mu         sync.Mutex
	categories []StatusCategory
	timetokens []string
	leaves     int
}

func (s *failingSubscribe) start(t *testing.T) {
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	cfg := NewConfigWithUserId(UserId(s.userID))
	cfg.SubscribeKey = "sub-key"
	cfg.PublishKey = "pub-key"
	cfg.Origin = strings.TrimPrefix(srv.URL, "http://")
	cfg.Secure = false
	if s.configure != nil {
		s.configure(cfg)
	}
	s.pn = NewPubNub(cfg)
	if s.transport != nil {
		s.pn.SetSubscribeClient(&http.Client{Transport: s.transport})
	}

	listener := NewListener()
	s.pn.AddListener(listener)
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case status := <-listener.Status:
				s.mu.Lock()
				s.categories = append(s.categories, status.Category)
				s.mu.Unlock()
			case <-done:
				return
			}
		}
	}()

	s.pn.Subscribe().Channels([]string{s.channel}).Execute()
	t.Cleanup(s.pn.UnsubscribeAll)
}

func (s *failingSubscribe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/leave") {
		s.mu.Lock()
		s.leaves++
		s.mu.Unlock()
		fmt.Fprint(w, `{"status":200}`)
		return
	}

	timetoken := r.URL.Query().Get("tt") // the first request has none
	s.mu.Lock()
	s.timetokens = append(s.timetokens, timetoken)
	s.mu.Unlock()
	if timetoken == "" && s.firstRequest != nil {
		s.firstRequest(w, r)
		return
	}
	if timetoken == "" {
		fmt.Fprintf(w, `{"t":{"t":"%s","r":1},"m":[]}`, s.timetoken)
		return
	}
	s.longPoll(w, r)
}

// firstFailure waits for the first status other than "connected".
func (s *failingSubscribe) firstFailure(t *testing.T) StatusCategory {
	var failure StatusCategory
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, category := range s.categories {
			if category != PNConnectedCategory {
				failure = category
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond, "no status reports the failed request")
	return failure
}

func (s *failingSubscribe) leaveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.leaves
}

// requestedTimetokens has the timetoken of each subscribe request so far.
func (s *failingSubscribe) requestedTimetokens() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.timetokens...)
}

func (s *failingSubscribe) assertStillSubscribed(t *testing.T) {
	assert.Never(t, func() bool { return s.leaveCount() > 0 }, 200*time.Millisecond, 20*time.Millisecond,
		"a leave was sent")
	assert.Equal(t, []string{s.channel}, s.pn.GetSubscribedChannels())
}

func (s *failingSubscribe) assertUnsubscribed(t *testing.T) {
	assert.Eventually(t, func() bool { return s.leaveCount() > 0 }, 5*time.Second, 5*time.Millisecond,
		"no leave was sent")
	assert.Empty(t, s.pn.GetSubscribedChannels())
}

func cutConnection(http.ResponseWriter, *http.Request) {
	panic(http.ErrAbortHandler)
}

// holdRequest gives no answer for as long as the client waits.
func holdRequest(_ http.ResponseWriter, r *http.Request) {
	<-r.Context().Done()
}

// holdBody sends the start of an answer, and no more of it for as long as the client waits.
func holdBody(w http.ResponseWriter, r *http.Request) {
	startBody(w)
	<-r.Context().Done()
}

func cutBody(w http.ResponseWriter, _ *http.Request) {
	startBody(w)
	panic(http.ErrAbortHandler)
}

func startBody(w http.ResponseWriter) {
	w.Header().Set("Content-Length", "500")
	fmt.Fprint(w, `{"t":`)
	w.(http.Flusher).Flush()
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

func TestSubscribeCutConnectionKeepsSubscriptionsWhateverTheAddressContains(t *testing.T) {
	for _, tc := range []struct{ name, timetoken, userID, channel string }{
		{"nothing special", plainTimetoken, "user", "channel"},
		{"403 in the timetoken", "17988140311111111", "user", "channel"},
		{"400 in the timetoken", "17988140011111111", "user", "channel"},
		{"530 in the timetoken", "17988153011111111", "user", "channel"},
		{"403 in the user ID", plainTimetoken, "user-403", "channel"},
		{"400 in the user ID", plainTimetoken, "user-400", "channel"},
		{"530 in the user ID", plainTimetoken, "user-530", "channel"},
		{"403 in the channel", plainTimetoken, "user", "room-403"},
		{"400 in the channel", plainTimetoken, "user", "room-400"},
		{"530 in the channel", plainTimetoken, "user", "room-530"},
		{"channel named Forbidden", plainTimetoken, "user", "Forbidden"},
		{"channel named timeout", plainTimetoken, "user", "timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &failingSubscribe{timetoken: tc.timetoken, userID: tc.userID, channel: tc.channel, longPoll: cutConnection}
			s.start(t)

			assert.Equal(t, PNDisconnectedUnexpectedlyCategory, s.firstFailure(t))
			s.assertStillSubscribed(t)
		})
	}
}

func TestSubscribeRefusedByTheServerUnsubscribesFromEverything(t *testing.T) {
	for _, tc := range []struct {
		status   int
		category StatusCategory
	}{
		{403, PNAccessDeniedCategory},
		{400, PNBadRequestCategory},
		{530, PNNoStubMatchedCategory},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			s := &failingSubscribe{timetoken: plainTimetoken, userID: "user", channel: "channel", longPoll: answer(tc.status, "")}
			s.start(t)

			assert.Equal(t, tc.category, s.firstFailure(t))
			s.assertUnsubscribed(t)
		})
	}
}

func TestSubscribeOtherServerErrorsKeepSubscriptionsWhateverTheBodyContains(t *testing.T) {
	for _, tc := range []struct {
		status   int
		body     string
		category StatusCategory
	}{
		{500, "", PNDisconnectedUnexpectedlyCategory},
		{502, "", PNDisconnectedUnexpectedlyCategory},
		{503, "", PNDisconnectedUnexpectedlyCategory},
		{504, "", PNDisconnectedUnexpectedlyCategory},
		{429, "", PNUnknownCategory},
		{500, "request 14031 failed", PNDisconnectedUnexpectedlyCategory},
		{503, "upstream timeout", PNDisconnectedUnexpectedlyCategory},
		{429, "limit is 500", PNUnknownCategory},
	} {
		t.Run(fmt.Sprintf("%d %s", tc.status, tc.body), func(t *testing.T) {
			s := &failingSubscribe{timetoken: plainTimetoken, userID: "user", channel: "channel", longPoll: answer(tc.status, tc.body)}
			s.start(t)

			assert.Equal(t, tc.category, s.firstFailure(t))
			s.assertStillSubscribed(t)
			assert.Equal(t, []string{"", plainTimetoken}, s.requestedTimetokens(), "the loop went on")
		})
	}
}

func TestSubscribeRequestTimeoutIsReportedAndRetried(t *testing.T) {
	for name, longPoll := range map[string]http.HandlerFunc{
		"before the answer": holdRequest,
		"within the answer": holdBody,
	} {
		t.Run(name, func(t *testing.T) {
			s := &failingSubscribe{timetoken: plainTimetoken, userID: "user", channel: "channel", longPoll: longPoll,
				configure: func(cfg *Config) { cfg.SubscribeRequestTimeout = 1 }}
			s.start(t)

			assert.Equal(t, PNTimeoutCategory, s.firstFailure(t))
			require.Eventually(t, func() bool { return len(s.requestedTimetokens()) > 2 }, 5*time.Second, 5*time.Millisecond,
				"the request was not sent again")
			assert.Equal(t, []string{"", plainTimetoken, plainTimetoken}, s.requestedTimetokens()[:3])
			s.assertStillSubscribed(t)
		})
	}
}

func TestSubscribeRequestCancelledByTheClient(t *testing.T) {
	for name, longPoll := range map[string]http.HandlerFunc{
		"before the answer": holdRequest,
		"within the answer": holdBody,
	} {
		t.Run(name, func(t *testing.T) {
			s := &failingSubscribe{timetoken: plainTimetoken, userID: "user", channel: "channel", longPoll: longPoll}
			s.start(t)
			require.Eventually(t, func() bool { return len(s.requestedTimetokens()) == 2 }, 5*time.Second, 5*time.Millisecond)
			time.Sleep(50 * time.Millisecond) // until the start of the answer has arrived

			s.pn.Subscribe().Channels([]string{"another channel"}).Execute()

			assert.Equal(t, PNCancelledCategory, s.firstFailure(t))
			assert.ElementsMatch(t, []string{"channel", "another channel"}, s.pn.GetSubscribedChannels())
		})
	}
}

func TestSubscribeAnswerThatBreaksOff(t *testing.T) {
	s := &failingSubscribe{timetoken: plainTimetoken, userID: "user", channel: "channel", longPoll: cutBody}
	s.start(t)

	assert.Equal(t, PNUnknownCategory, s.firstFailure(t))
	s.assertStillSubscribed(t)
}

func TestSubscribeFirstRequestFails(t *testing.T) {
	for name, firstRequest := range map[string]http.HandlerFunc{
		"cut connection": cutConnection,
		"500":            answer(500, ""),
	} {
		t.Run(name, func(t *testing.T) {
			s := &failingSubscribe{userID: "user-403", channel: "channel", firstRequest: firstRequest}
			s.start(t)

			assert.Equal(t, PNUnknownCategory, s.firstFailure(t))
			s.assertStillSubscribed(t)
		})
	}
}

func TestSubscribeWithoutSubscribeKeyIsABadRequest(t *testing.T) {
	s := &failingSubscribe{userID: "user", channel: "channel", configure: func(cfg *Config) { cfg.SubscribeKey = "" }}
	s.start(t)

	assert.Equal(t, PNBadRequestCategory, s.firstFailure(t))
	assert.Eventually(t, func() bool { return len(s.pn.GetSubscribedChannels()) == 0 }, 5*time.Second, 5*time.Millisecond,
		"still subscribed")
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSubscribeTimeoutWrappedByTheTransportOfTheApp(t *testing.T) {
	for name, wrapped := range map[string]error{
		"alone":              fmt.Errorf("proxy: %w", os.ErrDeadlineExceeded),
		"with another error": fmt.Errorf("%w: %w", errors.New("proxy"), os.ErrDeadlineExceeded),
	} {
		t.Run(name, func(t *testing.T) {
			s := &failingSubscribe{timetoken: plainTimetoken, userID: "user", channel: "channel"}
			s.transport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Query().Get("tt") == "" {
					return http.DefaultTransport.RoundTrip(r)
				}
				time.Sleep(10 * time.Millisecond)
				return nil, wrapped
			})
			s.start(t)

			assert.Equal(t, PNTimeoutCategory, s.firstFailure(t))
			s.assertStillSubscribed(t)
		})
	}
}
