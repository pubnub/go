package pubnub

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// presenceServer answers subscribe, heartbeat and leave requests. It records the
// subscribe requests and counts the heartbeats. It holds every subscribe request after
// the first one of a loop, as PubNub does while there are no messages.
type presenceServer struct {
	*httptest.Server
	mu         sync.Mutex
	subscribes []*url.URL
	heartbeats int
}

func newPresenceServer(t *testing.T) *presenceServer {
	s := &presenceServer{}
	closing := make(chan struct{})
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/v2/subscribe/"):
			s.mu.Lock()
			s.subscribes = append(s.subscribes, r.URL)
			s.mu.Unlock()
			if r.URL.Query().Get("tt") != "0" {
				select {
				case <-r.Context().Done():
				case <-closing:
				}
				return
			}
			_, _ = w.Write([]byte(`{"t":{"t":"16999999999999999","r":1},"m":[]}`))
		case strings.HasSuffix(r.URL.Path, "/heartbeat"):
			s.mu.Lock()
			s.heartbeats++
			s.mu.Unlock()
			_, _ = w.Write([]byte(`{"status":200,"message":"OK","service":"Presence"}`))
		default:
			_, _ = w.Write([]byte(`{"status":200,"message":"OK","service":"Presence"}`))
		}
	}))
	t.Cleanup(func() {
		close(closing)
		s.Close()
	})
	return s
}

func (s *presenceServer) subscribeRequests() []*url.URL {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*url.URL(nil), s.subscribes...)
}

func (s *presenceServer) heartbeatCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.heartbeats
}

func (s *presenceServer) newClient(configure func(*Config)) *PubNub {
	config := NewConfigWithUserId(UserId(GenerateUUID()))
	config.SubscribeKey = "sub-key"
	config.Origin = strings.TrimPrefix(s.URL, "http://")
	config.Secure = false
	configure(config)
	return NewPubNub(config)
}

// requireDestroyReturns fails the test when Destroy hangs.
func requireDestroyReturns(t *testing.T, pn *PubNub) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		pn.Destroy()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		require.FailNow(t, "Destroy did not return")
	}
}

// requireSubscribeWorks fails the test when a channel that is added now is not subscribed.
func requireSubscribeWorks(t *testing.T, server *presenceServer, pn *PubNub) {
	t.Helper()
	pn.Subscribe().Channels([]string{"added-later"}).Execute()
	require.Eventually(t, func() bool {
		for _, request := range server.subscribeRequests() {
			if strings.Contains(request.Path, "added-later") {
				return true
			}
		}
		return false
	}, 3*time.Second, 10*time.Millisecond, "the added channel was not subscribed")
}

func TestSubscribeWithoutHeartbeatInterval(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		configure func(*Config)
	}{
		{"interval of 0", func(c *Config) { c.SetPresenceTimeoutWithCustomInterval(60, 0) }},
		{"timeout alone", func(c *Config) { c.PresenceTimeout = 60 }},
		{"interval below 0", func(c *Config) { c.SetPresenceTimeoutWithCustomInterval(60, -1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := newPresenceServer(t)
			pn := server.newClient(tc.configure)

			pn.Subscribe().Channels([]string{"ch"}).Execute()
			time.Sleep(1500 * time.Millisecond)

			requests := server.subscribeRequests()
			require.NotEmpty(t, requests)
			for _, request := range requests {
				assert.Equal(t, "60", request.Query().Get("heartbeat"))
			}
			assert.Zero(t, server.heartbeatCount())
			requireDestroyReturns(t, pn)
		})
	}
}

func TestPresenceConnectedWithoutHeartbeatInterval(t *testing.T) {
	t.Parallel()
	server := newPresenceServer(t)
	pn := server.newClient(func(c *Config) { c.SetPresenceTimeoutWithCustomInterval(60, 0) })

	pn.Presence().Connected(true).Channels([]string{"ch"}).Execute()
	time.Sleep(1500 * time.Millisecond)

	assert.Zero(t, server.heartbeatCount())
	assert.Empty(t, server.subscribeRequests())
	requireDestroyReturns(t, pn)
}

func TestHeartbeatsStopWhileIntervalIsCleared(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		start func(*PubNub)
	}{
		{"subscribed", func(pn *PubNub) { pn.Subscribe().Channels([]string{"ch"}).Execute() }},
		{"presence connected", func(pn *PubNub) { pn.Presence().Connected(true).Channels([]string{"ch"}).Execute() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := newPresenceServer(t)
			pn := server.newClient(func(c *Config) { c.SetPresenceTimeoutWithCustomInterval(60, 1) })

			tc.start(pn)
			require.Eventually(t, func() bool { return server.heartbeatCount() >= 2 },
				5*time.Second, 10*time.Millisecond)
			pn.Config.SetPresenceTimeoutWithCustomInterval(60, 0)
			sent := server.heartbeatCount()
			time.Sleep(2500 * time.Millisecond)

			assert.Equal(t, sent, server.heartbeatCount())
			requireSubscribeWorks(t, server, pn)

			pn.Config.SetPresenceTimeoutWithCustomInterval(60, 1)
			require.Eventually(t, func() bool { return server.heartbeatCount() > sent },
				3*time.Second, 10*time.Millisecond, "heartbeats did not resume")
			requireDestroyReturns(t, pn)
		})
	}
}

// After a subscribe request, the heartbeat that is due is put off when the interval is
// above 10 seconds. This clears the interval during that wait.
func TestHeartbeatsStopWhenIntervalIsClearedWhileHeartbeatIsPutOff(t *testing.T) {
	if testing.Short() {
		t.Skip("takes 25 seconds")
	}
	t.Parallel()
	server := newPresenceServer(t)
	pn := server.newClient(func(c *Config) { c.SetPresenceTimeoutWithCustomInterval(60, 12) })

	pn.Subscribe().Channels([]string{"ch"}).Execute()
	time.Sleep(11500 * time.Millisecond)
	pn.Subscribe().Channels([]string{"ch2"}).Execute()
	time.Sleep(2500 * time.Millisecond) // The heartbeat was due after 12 seconds.
	pn.Config.SetPresenceTimeoutWithCustomInterval(60, 0)
	time.Sleep(11 * time.Second) // The wait ends 23 to 24 seconds after the start.

	assert.Zero(t, server.heartbeatCount())
	requireSubscribeWorks(t, server, pn)
	requireDestroyReturns(t, pn)
}
