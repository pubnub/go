package pubnub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pubnub/go/v10/pnerr"
)

// SubscriptionManager Events:
// - ConnectedCategory - after connection established
// - DisconnectedCategory - when all channels/groups are unsubscribed (graceful disconnect)
// - DisconnectedUnexpectedlyCategory - when network errors cause unexpected disconnection
// Unsubscribe
// When you unsubscribe from channel or channel group the following events
// happens:
// - LoopStopCategory - immediately when no more channels or channel groups left
// to subscribe
// - PNUnsubscribeOperation - after leave request was fulfilled and server is
// notified about unsubscibed items
// Announcement:
// Status, Message and Presence announcement happens in a distinct goroutine.
// It doesn't block subscribe loop.
// Keep in mind that each listener will receive the same pointer to a response
// object. You may wish to create a shallow copy of either the response or the
// response message by you own to not affect the other listeners.
// Heartbeat:
// - Heartbeat is enabled by default.
// - Default presence timeout is 0 seconds.
// - The first Heartbeat request will be scheduled to be executed after
// getHeartbeatInterval() seconds (default - 149).
type SubscriptionManager struct {
	sync.RWMutex
	subscriptionLock    sync.Mutex
	hbDataMutex         sync.RWMutex
	listenerManager     *ListenerManager
	stateManager        *StateManager
	pubnub              *PubNub
	reconnectionManager *ReconnectionManager
	transport           http.RoundTripper
	messages            chan subscribeMessage
	ctx                 Context
	subscribeCancel     func()
	heartbeatCancel     func()

	// Store the latest timetoken to subscribe with, null by default to get the
	// latest timetoken.
	timetoken int64

	// When changing the channel mix, store the timetoken for a later date
	storedTimetoken int64

	region int8

	subscriptionStateAnnounced   bool
	heartbeatStopCalled          bool
	exitSubscriptionManagerMutex sync.RWMutex
	exitSubscriptionManager      chan bool
	queryParam                   map[string]string
	channelsOpen                 bool
	requestSentAt                int64

	// destroyOnce guarantees the teardown in Destroy runs exactly once, even
	// when Destroy is called concurrently from multiple goroutines.
	destroyOnce sync.Once
}

// SubscribeOperation is the type to store the subscribe op params
type SubscribeOperation struct {
	Channels         []string
	ChannelGroups    []string
	PresenceEnabled  bool
	Timetoken        int64
	FilterExpression string
	State            map[string]interface{}
	QueryParam       map[string]string
}

// UnsubscribeOperation is the types to store unsubscribe op params
type UnsubscribeOperation struct {
	Channels      []string
	ChannelGroups []string
	QueryParam    map[string]string
}

// StateOperation is the types to store state op params
type StateOperation struct {
	channels      []string
	channelGroups []string
	state         map[string]interface{}
}

func newSubscriptionManager(pubnub *PubNub, ctx Context) *SubscriptionManager {
	manager := &SubscriptionManager{}

	manager.pubnub = pubnub

	manager.listenerManager = newListenerManager(ctx, pubnub)
	manager.stateManager = newStateManager()

	manager.Lock()
	manager.timetoken = 0
	manager.storedTimetoken = -1
	manager.subscriptionStateAnnounced = false
	manager.ctx, manager.subscribeCancel = contextWithCancel(backgroundContext)
	manager.messages = make(chan subscribeMessage, 1000)
	manager.reconnectionManager = newReconnectionManager(pubnub)
	manager.channelsOpen = true
	manager.Unlock()

	if manager.pubnub.Config.PNReconnectionPolicy != PNNonePolicy {

		manager.reconnectionManager.HandleReconnection(func() {
			go manager.reconnect()

			manager.Lock()
			manager.subscriptionStateAnnounced = true
			manager.Unlock()
			combinedChannels := manager.stateManager.prepareChannelList(true)
			combinedGroups := manager.stateManager.prepareGroupList(true)

			pnStatus := &PNStatus{
				Error:                 false,
				AffectedChannels:      combinedChannels,
				AffectedChannelGroups: combinedGroups,
				Category:              PNReconnectedCategory,
			}

			pubnub.loggerManager.LogSimple(PNLogLevelInfo, "Subscription reconnected", false)

			manager.listenerManager.announceStatus(pnStatus)
		})
	}

	manager.reconnectionManager.HandleOnMaxReconnectionExhaustion(func() {
		combinedChannels := manager.stateManager.prepareChannelList(true)
		combinedGroups := manager.stateManager.prepareGroupList(true)

		pnStatus := &PNStatus{
			Error:                 false,
			AffectedChannels:      combinedChannels,
			AffectedChannelGroups: combinedGroups,
			Category:              PNReconnectionAttemptsExhausted,
		}
		pubnub.loggerManager.LogSimple(PNLogLevelWarn, "Reconnection attempts exhausted", false)

		manager.listenerManager.announceStatus(pnStatus)

		manager.Disconnect()
	})

	// actions:
	// add channel
	// remove channel
	// add listener
	// remove listener
	// unsubscribe all
	// cancel
	// addListeners := func()
	return manager
}

// Destroy closes the subscription manager, listeners and reconnection manager instances.
//
// Destroy is idempotent and safe to call concurrently from multiple goroutines.
func (m *SubscriptionManager) Destroy() {
	m.destroyOnce.Do(func() {
		// Read subscribeCancel and flip channelsOpen under the write lock: both
		// fields are mutated elsewhere (stopSubscribeLoop, subscribeMessageWorker)
		// under the same lock, so a bare read here would be a data race.
		m.Lock()
		cancel := m.subscribeCancel
		m.channelsOpen = false
		m.Unlock()

		if cancel != nil {
			cancel()
		}

		// exitSubscriptionManager is lazily created and recreated by
		// subscribeMessageWorker under exitSubscriptionManagerMutex, so its close
		// must hold that mutex. Nil it out to prevent a late worker from sending
		// on a closed channel.
		m.exitSubscriptionManagerMutex.Lock()
		if m.exitSubscriptionManager != nil {
			close(m.exitSubscriptionManager)
			m.exitSubscriptionManager = nil
		}
		m.exitSubscriptionManagerMutex.Unlock()

		if m.listenerManager.exitListener != nil {
			close(m.listenerManager.exitListener)
		}
		if m.listenerManager.exitListenerAnnounce != nil {
			close(m.listenerManager.exitListenerAnnounce)
		}

		// Stop the reconnection loop before closing its exit channel so the
		// non-blocking send in stopHeartbeatTimer can never target a closed
		// channel.
		m.reconnectionManager.stopHeartbeatTimer()
		if m.reconnectionManager.exitReconnectionManager != nil {
			close(m.reconnectionManager.exitReconnectionManager)
		}
	})
}

func (m *SubscriptionManager) adaptState(stateOperation StateOperation) {
	m.stateManager.adaptStateOperation(stateOperation)
}

func (m *SubscriptionManager) adaptSubscribe(
	subscribeOperation *SubscribeOperation) {
	m.stateManager.adaptSubscribeOperation(subscribeOperation)
	m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, fmt.Sprintf("Adapting subscription: channels=%v, presence=%v", subscribeOperation.Channels, subscribeOperation.PresenceEnabled), false)

	m.Lock()

	m.subscriptionStateAnnounced = false
	m.queryParam = subscribeOperation.QueryParam

	if subscribeOperation.Timetoken != 0 {
		m.timetoken = subscribeOperation.Timetoken
	}

	if m.timetoken != 0 {
		m.storedTimetoken = m.timetoken
	}

	m.timetoken = 0

	m.Unlock()

	m.reconnect()
}

func (m *SubscriptionManager) adaptUnsubscribe(
	unsubscribeOperation *UnsubscribeOperation) {
	m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, fmt.Sprintf("Unsubscribing: channels=%v, groups=%v", unsubscribeOperation.Channels, unsubscribeOperation.ChannelGroups), false)
	m.stateManager.adaptUnsubscribeOperation(unsubscribeOperation)

	m.Lock()
	m.subscriptionStateAnnounced = false
	m.Unlock()

	go func() {
		announceAck := false
		if !m.pubnub.Config.SuppressLeaveEvents {
			_, err := m.pubnub.Leave().Channels(unsubscribeOperation.Channels).
				ChannelGroups(unsubscribeOperation.ChannelGroups).QueryParam(unsubscribeOperation.QueryParam).Execute()

			if err != nil {
				pnStatus := &PNStatus{
					Category:              PNBadRequestCategory,
					ErrorData:             err,
					Error:                 true,
					Operation:             PNUnsubscribeOperation,
					AffectedChannels:      unsubscribeOperation.Channels,
					AffectedChannelGroups: unsubscribeOperation.ChannelGroups,
				}
				m.pubnub.loggerManager.LogError(err, "LeaveFailed", PNUnsubscribeOperation, true)
				m.listenerManager.announceStatus(pnStatus)
			} else {
				announceAck = true
			}
		} else {
			announceAck = true
		}

		if announceAck {
			pnStatus := &PNStatus{
				Category:              PNAcknowledgmentCategory,
				StatusCode:            200,
				Operation:             PNUnsubscribeOperation,
				UUID:                  m.pubnub.Config.UUID,
				AffectedChannels:      unsubscribeOperation.Channels,
				AffectedChannelGroups: unsubscribeOperation.ChannelGroups,
			}
			m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Leave acknowledged", false)
			m.listenerManager.announceStatus(pnStatus)
		}
	}()
	m.Lock()
	if m.stateManager.isEmpty() {
		m.region = 0
		m.storedTimetoken = -1
		m.timetoken = 0
	} else {
		m.storedTimetoken = m.timetoken
		m.timetoken = 0
	}
	m.Unlock()

	m.reconnect()
}

func (m *SubscriptionManager) startSubscribeLoop() {
	m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Starting subscribe loop", false)
	go subscribeMessageWorker(m)

	go m.reconnectionManager.startPolling()

	for {
		combinedChannels := m.stateManager.prepareChannelList(true)
		combinedGroups := m.stateManager.prepareGroupList(true)

		if len(combinedChannels) == 0 && len(combinedGroups) == 0 {
			m.pubnub.loggerManager.LogSimple(PNLogLevelInfo, "No channels left to subscribe, disconnecting", false)
			m.listenerManager.announceStatus(&PNStatus{
				Category: PNDisconnectedCategory,
			})

			m.reconnectionManager.stopHeartbeatTimer()

			break
		}

		m.Lock()
		tt := m.timetoken
		ctx := m.ctx
		tr := m.region
		m.Unlock()

		opts := newSubscribeOpts(m.pubnub, ctx)
		opts.Channels = combinedChannels
		opts.ChannelGroups = combinedGroups
		opts.Timetoken = tt
		opts.Region = strconv.Itoa(int(tr))
		opts.Heartbeat = m.pubnub.Config.PresenceTimeout
		opts.FilterExpression = m.pubnub.Config.FilterExpression
		opts.QueryParam = m.queryParam

		if s := m.stateManager.createStatePayload(); len(s) > 0 {
			opts.State = s
		}
		m.hbDataMutex.Lock()
		m.requestSentAt = time.Now().Unix()
		m.hbDataMutex.Unlock()

		res, _, err := executeRequest(opts)
		if err != nil {
			m.pubnub.loggerManager.LogError(err, "SubscribeRequestFailed", PNSubscribeOperation, true)

			category := subscribeFailureCategory(err, opts.Timetoken)
			m.listenerManager.announceStatus(&PNStatus{Category: category})

			switch category {
			case PNTimeoutCategory:
				continue
			case PNCancelledCategory:
				m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Subscribe context canceled", false)
			case PNAccessDeniedCategory:
				m.pubnub.loggerManager.LogSimple(PNLogLevelError, "Subscribe: Access denied (403)", false)
				m.unsubscribeAll()
			case PNBadRequestCategory:
				m.pubnub.loggerManager.LogSimple(PNLogLevelError, "Subscribe: Bad request (400)", false)
				m.unsubscribeAll()
			case PNNoStubMatchedCategory:
				m.pubnub.loggerManager.LogSimple(PNLogLevelError, "Subscribe: No stub matched (530)", false)
				m.unsubscribeAll()
			case PNDisconnectedUnexpectedlyCategory:
				m.pubnub.loggerManager.LogSimple(PNLogLevelError, "Subscribe: Disconnected unexpectedly (5xx)", false)
			default:
				m.pubnub.loggerManager.LogSimple(PNLogLevelError, "Subscribe: Unknown error", false)
			}
			break
		}

		m.Lock()
		announced := m.subscriptionStateAnnounced

		if announced == false {

			m.listenerManager.announceStatus(&PNStatus{
				Category: PNConnectedCategory,
			})
			m.subscriptionStateAnnounced = true
		}
		m.Unlock()

		var envelope subscribeEnvelope
		err = json.Unmarshal(res, &envelope)
		if err != nil {
			pnStatus := &PNStatus{
				Category:              PNBadRequestCategory,
				ErrorData:             err,
				Error:                 true,
				Operation:             PNSubscribeOperation,
				AffectedChannels:      combinedChannels,
				AffectedChannelGroups: combinedGroups,
			}
			m.pubnub.loggerManager.LogError(err, "SubscribeUnmarshalFailed", PNSubscribeOperation, true)

			m.listenerManager.announceStatus(pnStatus)
		}
		messageCount := len(envelope.Messages)
		if messageCount > 0 {
			if messageCount > m.pubnub.Config.MessageQueueOverflowCount {
				pnStatus := &PNStatus{
					Error:                 false,
					AffectedChannels:      combinedChannels,
					AffectedChannelGroups: combinedGroups,
					Category:              PNRequestMessageCountExceededCategory,
				}
				m.pubnub.loggerManager.LogSimple(PNLogLevelWarn, fmt.Sprintf("Message queue overflow: %d messages exceed limit of %d", messageCount, m.pubnub.Config.MessageQueueOverflowCount), false)

				m.listenerManager.announceStatus(pnStatus)
			}
			for _, message := range envelope.Messages {
				m.messages <- message
			}
		}

		m.Lock()
		if m.storedTimetoken != -1 {

			m.timetoken = m.storedTimetoken
			m.storedTimetoken = -1
		} else {
			tt, err := strconv.ParseInt(envelope.Metadata.Timetoken, 10, 64)
			if err != nil {

				pnStatus := &PNStatus{
					Category:              PNBadRequestCategory,
					ErrorData:             err,
					Error:                 true,
					Operation:             PNSubscribeOperation,
					AffectedChannels:      combinedChannels,
					AffectedChannelGroups: combinedGroups,
				}
				m.pubnub.loggerManager.LogError(err, "TimetokenParseIntFailed", PNSubscribeOperation, true)
				m.listenerManager.announceStatus(pnStatus)
			}

			m.timetoken = tt
		}

		m.region = envelope.Metadata.Region
		m.Unlock()
	}
}

// subscribeFailureCategory tells what kind of failure ended a subscribe request. It goes by the
// status of the answer, or by the type of the error when there is none. It never goes by the text
// of the error, which has the address of the request in it, and so whatever the app calls its
// users and channels, or the body of the answer.
func subscribeFailureCategory(err error, timetoken int64) StatusCategory {
	connectionLost := PNUnknownCategory
	if timetoken > 0 {
		connectionLost = PNDisconnectedUnexpectedlyCategory
	}

	var serverErr *pnerr.ServerError
	var validationErr *pnerr.ValidationError
	var connectionErr *pnerr.ConnectionError
	var parsingErr *pnerr.ResponseParsingError

	switch {
	case errors.As(err, &serverErr):
		switch serverErr.StatusCode {
		case 400:
			return PNBadRequestCategory
		case 403:
			return PNAccessDeniedCategory
		case 530:
			return PNNoStubMatchedCategory
		case 500, 502, 503, 504:
			return connectionLost
		}
	case errors.As(err, &validationErr):
		return PNBadRequestCategory
	case errors.As(err, &connectionErr):
		return transportErrorCategory(connectionErr.OrigError, connectionLost)
	case errors.As(err, &parsingErr):
		return transportErrorCategory(parsingErr.OrigError, PNUnknownCategory)
	}
	return PNUnknownCategory
}

// transportErrorCategory recognizes a request that was cancelled or took too long, and returns
// otherwise for any other error of the HTTP client.
func transportErrorCategory(err error, otherwise StatusCategory) StatusCategory {
	switch {
	case errors.Is(err, context.Canceled):
		return PNCancelledCategory
	case isTimeout(err):
		return PNTimeoutCategory
	}
	return otherwise
}

// isTimeout asks the error and every error that it wraps. A url.Error only passes the question on
// to the error directly below it, and the transport of the app's own client may have wrapped that.
func isTimeout(err error) bool {
	if t, ok := err.(interface{ Timeout() bool }); ok && t.Timeout() {
		return true
	}
	switch e := err.(type) {
	case interface{ Unwrap() error }:
		return isTimeout(e.Unwrap())
	case interface{ Unwrap() []error }:
		return slices.ContainsFunc(e.Unwrap(), isTimeout)
	}
	return false
}

type subscribeEnvelope struct {
	Messages []subscribeMessage `json:"m"`
	Metadata struct {
		Timetoken string `json:"t"`
		Region    int8   `json:"r"`
	} `json:"t"`
}

type subscribeMessage struct {
	Shard             string        `json:"a"`
	SubscriptionMatch string        `json:"b"`
	Channel           string        `json:"c"`
	IssuingClientID   string        `json:"i"`
	SubscribeKey      string        `json:"k"`
	Flags             int           `json:"f"`
	Payload           interface{}   `json:"d"`
	UserMetadata      interface{}   `json:"u"`
	MessageType       PNMessageType `json:"e"`
	SequenceNumber    int           `json:"s"`
	CustomMessageType string        `json:"ctm"`

	PublishMetaData publishMetadata `json:"p"`
}

type presenceEnvelope struct {
	Action    string
	UUID      string
	Occupancy int
	Timestamp int64
	Data      interface{}
}

type publishMetadata struct {
	PublishTimetoken string `json:"t"`
	Region           int    `json:"r"`
}

type originationMetadata struct {
	Timetoken int64 `json:"t"`
	Region    int   `json:"r"`
}

func subscribeMessageWorker(m *SubscriptionManager) {
	defer func() {
		if rec := recover(); rec != nil {
			err := fmt.Errorf("subscribeMessageWorker panic: %v", rec)
			m.pubnub.loggerManager.LogError(err, "SubscribeMessageWorkerPanic", PNSubscribeOperation, true)
		}
	}()

	m.Lock()
	if m.ctx == nil && m.subscribeCancel == nil {
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, "subscribeMessageWorker: setting context", false)
		m.ctx, m.subscribeCancel = contextWithCancel(backgroundContext)
	}

	m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, "subscribeMessageWorker: started", false)

	m.Unlock()
	m.exitSubscriptionManagerMutex.Lock()
	if m.exitSubscriptionManager != nil {
		m.exitSubscriptionManager <- true
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, "subscribeMessageWorker: signaled old worker to exit", false)
	}
	m.exitSubscriptionManager = make(chan bool)
	// Snapshot the channel under the mutex; the select loop below reads this
	// local instead of the shared field so it never races with Destroy niling
	// the field. Close on the underlying channel still unblocks this receive.
	exitCh := m.exitSubscriptionManager
	m.exitSubscriptionManagerMutex.Unlock()

SubscribeMessageWorkerLabel:
	for {
		combinedChannels := m.stateManager.prepareChannelList(true)
		combinedGroups := m.stateManager.prepareGroupList(true)

		if len(combinedChannels) == 0 && len(combinedGroups) == 0 {
			m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, "subscribeMessageWorker: all channels unsubscribed", false)
			break
		}
		select {
		case <-exitCh:
			m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, "subscribeMessageWorker: exit signal received", false)
			break SubscribeMessageWorkerLabel
		case message := <-m.messages:
			m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, "subscribeMessageWorker: processing message", false)
			safeProcessSubscribePayload(m, message)
		}
	}
	m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, "subscribeMessageWorker: exited", false)

}

func announceSubscribePayloadParsingError(m *SubscriptionManager, channel, message string) {
	err := errors.New(message)
	m.pubnub.loggerManager.LogError(err, "SubscribePayloadParsingFailed", PNSubscribeOperation, true)
	m.listenerManager.announceStatus(&PNStatus{
		Category:         PNUnknownCategory,
		ErrorData:        err,
		Error:            true,
		Operation:        PNSubscribeOperation,
		AffectedChannels: []string{channel},
	})
}

func safeProcessSubscribePayload(m *SubscriptionManager, payload subscribeMessage) {
	defer func() {
		if rec := recover(); rec != nil {
			err := fmt.Errorf("Subscribe payload processing panic: %v", rec)
			m.pubnub.loggerManager.LogError(err, "SubscribePayloadProcessingPanic", PNSubscribeOperation, true)
			m.listenerManager.announceStatus(&PNStatus{
				Category:         PNUnknownCategory,
				ErrorData:        err,
				Error:            true,
				Operation:        PNSubscribeOperation,
				AffectedChannels: []string{payload.Channel},
			})
		}
	}()

	processSubscribePayload(m, payload)
}

func subscribePayloadMap(value interface{}) (map[string]interface{}, bool) {
	payload, ok := value.(map[string]interface{})
	if !ok {
		return nil, false
	}

	return payload, true
}

func subscribePayloadRequiredString(payload map[string]interface{}, field string) (string, bool) {
	value, ok := payload[field]
	if !ok {
		return "", false
	}

	str, ok := value.(string)
	if !ok {
		return "", false
	}

	return str, true
}

func subscribePayloadOptionalString(payload map[string]interface{}, field string) (string, bool) {
	value, ok := payload[field]
	if !ok {
		return "", true
	}

	str, ok := value.(string)
	if !ok {
		return "", false
	}

	return str, true
}

func subscribePayloadOptionalMap(payload map[string]interface{}, field string) (map[string]interface{}, bool) {
	value, ok := payload[field]
	if !ok {
		return nil, true
	}

	return subscribePayloadMap(value)
}

// subscribePayloadOptionalInt reads an optional numeric field. JSON numbers are
// typically float64 after encoding/json; int/int64 are accepted as well.
func subscribePayloadOptionalInt(payload map[string]interface{}, field string) (int, bool) {
	value, ok := payload[field]
	if !ok {
		return 0, true
	}

	switch v := value.(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	case json.Number:
		i, err := v.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	default:
		return 0, false
	}
}

func processPresencePayload(m *SubscriptionManager, payload subscribeMessage, channel, subscriptionMatch string, publishMeta publishMetadata) {
	var presencePayload map[string]interface{}
	var action, uuid, actualChannel, subscribedChannel string
	var occupancy int
	var timestamp int64
	var data interface{}
	var ok, hereNowRefresh bool

	if presencePayload, ok = payload.Payload.(map[string]interface{}); !ok {
		announceSubscribePayloadParsingError(m, channel, "Presence response parsing error")
		return
	}

	action, _ = presencePayload["action"].(string)
	uuid, _ = presencePayload["uuid"].(string)
	if presencePayload["occupancy"] != nil {
		occupancyFromJSON, _ := presencePayload["occupancy"].(float64)
		occupancy = int(occupancyFromJSON)
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Presence occupancy: %d", occupancy), false)
	}
	if presencePayload["timestamp"] != nil {
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Presence timestamp type: %v", reflect.TypeOf(presencePayload["timestamp"]).Kind()), false)
		switch presencePayload["timestamp"].(type) {
		case int:
			timestamp = int64(presencePayload["timestamp"].(int))
		case int64:
			timestamp = presencePayload["timestamp"].(int64)
		case float64:
			timestamp = int64(presencePayload["timestamp"].(float64))
		}

	}

	data = presencePayload["data"]
	if presencePayload["here_now_refresh"] != nil {
		hereNowRefresh, ok = presencePayload["here_now_refresh"].(bool)
		if !ok {
			announceSubscribePayloadParsingError(m, channel, "Presence response parsing error: invalid here_now_refresh")
			return
		}
	}
	timetoken, _ := strconv.ParseInt(publishMeta.PublishTimetoken, 10, 64)

	strippedPresenceChannel := ""
	strippedPresenceSubscription := ""

	if channel != "" {
		strippedPresenceChannel = strings.Replace(channel, "-pnpres", "", -1)
	}

	if subscriptionMatch != "" {
		actualChannel = channel
		subscribedChannel = subscriptionMatch
		strippedPresenceSubscription = strings.Replace(subscriptionMatch, "-pnpres", "", -1)
	} else {
		subscribedChannel = channel
	}

	pnPresenceResult := &PNPresence{
		Event:             action,
		ActualChannel:     actualChannel,
		SubscribedChannel: subscribedChannel,
		Channel:           strippedPresenceChannel,
		Subscription:      strippedPresenceSubscription,
		State:             data,
		Timetoken:         timetoken,
		Occupancy:         occupancy,
		UUID:              uuid,
		Timestamp:         timestamp,
		HereNowRefresh:    hereNowRefresh,
	}
	m.listenerManager.announcePresence(pnPresenceResult)
}

func processNonPresencePayload(m *SubscriptionManager, payload subscribeMessage, channel, subscriptionMatch string, publishMeta publishMetadata) bool {
	actualCh := ""
	subscribedCh := channel
	timetoken, _ := strconv.ParseInt(publishMeta.PublishTimetoken, 10, 64)

	if subscriptionMatch != "" {
		actualCh = channel
		subscribedCh = subscriptionMatch
	}
	var messagePayload interface{}

	switch payload.MessageType {
	case PNMessageTypeSignal:
		pnMessageResult := createPNMessageResult(payload.Payload, actualCh, subscribedCh, channel, subscriptionMatch, payload.IssuingClientID, payload.UserMetadata, timetoken, payload.CustomMessageType /*no error*/, nil)
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Announcing signal: channel=%s", channel), false)
		m.listenerManager.announceSignal(pnMessageResult)
		return true
	case PNMessageTypeObjects:
		pnUUIDEvent, pnChannelEvent, pnMembershipEvent, eventType, ok := createPNObjectsResult(payload.Payload, m, actualCh, subscribedCh, channel, subscriptionMatch)
		if !ok {
			return true
		}
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Announcing objects event: type=%v, channel=%s", eventType, channel), false)
		switch eventType {
		case PNObjectsUUIDEvent:
			m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("UUID event: %s", pnUUIDEvent.UUID), false)
			m.listenerManager.announceUUIDEvent(pnUUIDEvent)
		case PNObjectsChannelEvent:
			m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Channel event: %s", pnChannelEvent.ChannelID), false)
			m.listenerManager.announceChannelEvent(pnChannelEvent)
		case PNObjectsMembershipEvent:
			m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Membership event: %s", pnMembershipEvent.UUID), false)
			m.listenerManager.announceMembershipEvent(pnMembershipEvent)
		}
		return true
	case PNMessageTypeMessageActions:
		pnMessageActionsEvent, ok := createPNMessageActionsEventResult(payload.Payload, m, actualCh, subscribedCh, channel, subscriptionMatch, payload.IssuingClientID)
		if !ok {
			return true
		}
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Announcing message actions event: channel=%s", channel), false)
		m.listenerManager.announceMessageActionsEvent(pnMessageActionsEvent)
		return true
	case PNMessageTypeFile:
		var err error
		messagePayload, err = parseCipherInterface(payload.Payload, m.pubnub)
		if err != nil {
			m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, fmt.Sprintf("Crypto: decryption of file message failed due to %v", err), false)
			// Surface only a generic error to customers; the specific reason is kept at Debug level to avoid leaking a decryption failure oracle.
			err = errors.New("file message decryption failed")
			m.pubnub.loggerManager.LogError(err, "FileMessageDecryptFailed", PNSubscribeOperation, true)
			pnStatus := &PNStatus{
				Category:         PNBadRequestCategory,
				ErrorData:        err,
				Error:            true,
				Operation:        PNSubscribeOperation,
				AffectedChannels: []string{channel},
			}
			m.listenerManager.announceStatus(pnStatus)

		}

		pnFilesEvent, ok := createPNFilesEvent(messagePayload, m, actualCh, subscribedCh, channel, subscriptionMatch, payload.IssuingClientID, payload.UserMetadata, timetoken, err)
		if !ok {
			return true
		}
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Announcing file event: channel=%s", channel), false)
		m.listenerManager.announceFile(pnFilesEvent)
		return true
	case PNMessageTypeDataSync:
		pnDataSyncEvent, ok := createPNDataSyncEventResult(payload.Payload, m, actualCh, subscribedCh, channel, subscriptionMatch, timetoken)
		if !ok {
			return true
		}
		if pnDataSyncEvent == nil {
			return true
		}
		m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Announcing DataSync event: type=%s, event=%s, channel=%s", pnDataSyncEvent.Type, pnDataSyncEvent.Event, channel), false)
		m.listenerManager.announceDataSyncEvent(pnDataSyncEvent)
		return true
	default:
		return false
	}
}

func processMessagePayload(m *SubscriptionManager, payload subscribeMessage, channel, subscriptionMatch string, publishMeta publishMetadata) {
	actualCh := ""
	subscribedCh := channel
	timetoken, _ := strconv.ParseInt(publishMeta.PublishTimetoken, 10, 64)

	if subscriptionMatch != "" {
		actualCh = channel
		subscribedCh = subscriptionMatch
	}

	messagePayload, err := parseCipherInterface(payload.Payload, m.pubnub)
	if err != nil {
		m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, fmt.Sprintf("Crypto: decryption of message failed due to %v", err), false)
		// Surface only a generic error to customers; the specific reason is kept at Debug level to avoid leaking a decryption failure oracle.
		err = errors.New("message decryption failed")
		m.pubnub.loggerManager.LogError(err, "MessageDecryptFailed", PNSubscribeOperation, true)
		pnStatus := &PNStatus{
			Category:         PNBadRequestCategory,
			ErrorData:        err,
			Error:            true,
			Operation:        PNSubscribeOperation,
			AffectedChannels: []string{channel},
		}
		m.listenerManager.announceStatus(pnStatus)
	}

	pnMessageResult := createPNMessageResult(messagePayload, actualCh, subscribedCh, channel, subscriptionMatch, payload.IssuingClientID, payload.UserMetadata, timetoken, payload.CustomMessageType, err)
	m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Announcing message: channel=%s", channel), false)
	m.listenerManager.announceMessage(pnMessageResult)
}

func isPresenceSubscribeChannel(name string) bool {
	return strings.Contains(name, "-pnpres")
}

func processSubscribePayload(m *SubscriptionManager, payload subscribeMessage) {
	channel := payload.Channel
	subscriptionMatch := payload.SubscriptionMatch
	publishMetadata := payload.PublishMetaData

	if channel != "" && channel == subscriptionMatch {
		subscriptionMatch = ""
	}

	// Identify event type from `e` first so newer server event types are not
	// misclassified as message or presence. Unknown `e` values are ignored.
	if payload.MessageType != 0 {
		if !processNonPresencePayload(m, payload, channel, subscriptionMatch, publishMetadata) {
			m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, fmt.Sprintf("Unknown event type (%d) has been received", payload.MessageType), false)
		}
		return
	}

	if isPresenceSubscribeChannel(channel) || isPresenceSubscribeChannel(subscriptionMatch) {
		processPresencePayload(m, payload, channel, subscriptionMatch, publishMetadata)
		return
	}

	processMessagePayload(m, payload, channel, subscriptionMatch, publishMetadata)
}

func createPNFilesEvent(filePayload interface{}, m *SubscriptionManager, actualCh, subscribedCh, channel, subscriptionMatch, issuingClientID string, userMetadata interface{}, timetoken int64, err error) (*PNFilesEvent, bool) {
	var filesPayload map[string]interface{}
	var ok bool
	if filesPayload, ok = filePayload.(map[string]interface{}); !ok {
		announceSubscribePayloadParsingError(m, channel, "Files response parsing error")
		return nil, false
	}

	resp := PNFileMessageAndDetails{}
	resp.PNFile, resp.PNMessage = ParseFileInfo(filesPayload)
	resGetFile, _, _ := m.pubnub.GetFileURL().Channel(channel).ID(resp.PNFile.ID).Name(resp.PNFile.Name).Execute()

	if resGetFile != nil {
		resp.PNFile.URL = resGetFile.URL
	}

	pnFilesEvent := &PNFilesEvent{
		File:              resp,
		ActualChannel:     actualCh,
		SubscribedChannel: subscribedCh,
		Channel:           channel,
		Subscription:      subscriptionMatch,
		Timetoken:         timetoken,
		Publisher:         issuingClientID,
		UserMetadata:      userMetadata,
		Error:             err,
	}
	return pnFilesEvent, true
}

func createPNMessageActionsEventResult(maPayload interface{}, m *SubscriptionManager, actualCh, subscribedCh, channel, subscriptionMatch, issuingClientID string) (*PNMessageActionsEvent, bool) {
	var messageActionsPayload map[string]interface{}
	var ok bool
	if messageActionsPayload, ok = maPayload.(map[string]interface{}); !ok {
		announceSubscribePayloadParsingError(m, channel, "Message Actions response parsing error")
		return nil, false
	}
	event, ok := subscribePayloadRequiredString(messageActionsPayload, "event")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "Message Actions response parsing error: invalid event")
		return nil, false
	}
	eventType := PNMessageActionsEventType(event)
	var data map[string]interface{}
	resp := PNMessageActionsResponse{}

	if o, ok := messageActionsPayload["data"]; ok {
		data, ok = subscribePayloadMap(o)
		if !ok {
			announceSubscribePayloadParsingError(m, channel, "Message Actions response parsing error: invalid data")
			return nil, false
		}
		if d, ok := data["type"]; ok {
			resp.ActionType, ok = d.(string)
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Message Actions response parsing error: invalid type")
				return nil, false
			}
		}
		if d, ok := data["value"]; ok {
			resp.ActionValue, ok = d.(string)
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Message Actions response parsing error: invalid value")
				return nil, false
			}
		}
		if d, ok := data["actionTimetoken"]; ok {
			resp.ActionTimetoken, ok = d.(string)
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Message Actions response parsing error: invalid actionTimetoken")
				return nil, false
			}
		}
		if d, ok := data["messageTimetoken"]; ok {
			resp.MessageTimetoken, ok = d.(string)
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Message Actions response parsing error: invalid messageTimetoken")
				return nil, false
			}
		}
		resp.UUID = issuingClientID
	}

	pnMessageActionsEvent := &PNMessageActionsEvent{
		Event:             eventType,
		Data:              resp,
		ActualChannel:     actualCh,
		SubscribedChannel: subscribedCh,
		Channel:           channel,
		Subscription:      subscriptionMatch,
	}

	return pnMessageActionsEvent, true
}

func createPNObjectsResult(objPayload interface{}, m *SubscriptionManager, actualCh, subscribedCh, channel, subscriptionMatch string) (*PNUUIDEvent, *PNChannelEvent, *PNMembershipEvent, PNObjectsEventType, bool) {
	var objectsPayload map[string]interface{}
	var ok bool
	if objectsPayload, ok = objPayload.(map[string]interface{}); !ok {
		announceSubscribePayloadParsingError(m, channel, "Objects response parsing error")
		return nil, nil, nil, PNObjectsNoneEvent, false
	}
	eventTypeString, ok := subscribePayloadRequiredString(objectsPayload, "type")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid type")
		return nil, nil, nil, PNObjectsNoneEvent, false
	}
	eventString, ok := subscribePayloadRequiredString(objectsPayload, "event")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid event")
		return nil, nil, nil, PNObjectsNoneEvent, false
	}
	eventType := PNObjectsEventType(eventTypeString)
	event := PNObjectsEvent(eventString)
	version := ""
	if d, ok := objectsPayload["version"]; ok {
		version, ok = d.(string)
		if !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid version")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if version == "1.0" {
			m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Ignoring objects event version 1.0", false)
			return &PNUUIDEvent{}, &PNChannelEvent{}, &PNMembershipEvent{}, PNObjectsNoneEvent, true
		}
	} else {
		m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Ignoring non-versioned objects event", false)
		return &PNUUIDEvent{}, &PNChannelEvent{}, &PNMembershipEvent{}, PNObjectsNoneEvent, true
	}
	var id, UUID, channelID, description, timestamp, updated, eTag, name, externalID, profileURL, email, status, objectType string
	var custom, data map[string]interface{}
	if o, ok := objectsPayload["data"]; ok {
		data, ok = subscribePayloadMap(o)
		if !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid data")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if d, ok := data["uuid"]; ok {
			u, ok := subscribePayloadMap(d)
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid uuid")
				return nil, nil, nil, PNObjectsNoneEvent, false
			}
			UUID, ok = subscribePayloadRequiredString(u, "id")
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid uuid.id")
				return nil, nil, nil, PNObjectsNoneEvent, false
			}
		}
		if d, ok := data["id"]; ok {
			id, ok = d.(string)
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid id")
				return nil, nil, nil, PNObjectsNoneEvent, false
			}
		}
		if d, ok := data["channel"]; ok {
			ch, ok := subscribePayloadMap(d)
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid channel")
				return nil, nil, nil, PNObjectsNoneEvent, false
			}
			channelID, ok = subscribePayloadRequiredString(ch, "id")
			if !ok {
				announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid channel.id")
				return nil, nil, nil, PNObjectsNoneEvent, false
			}
		}
		if name, ok = subscribePayloadOptionalString(data, "name"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid name")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if externalID, ok = subscribePayloadOptionalString(data, "externalId"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid externalId")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if profileURL, ok = subscribePayloadOptionalString(data, "profileUrl"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid profileUrl")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if email, ok = subscribePayloadOptionalString(data, "email"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid email")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if description, ok = subscribePayloadOptionalString(data, "description"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid description")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if timestamp, ok = subscribePayloadOptionalString(data, "timestamp"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid timestamp")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if updated, ok = subscribePayloadOptionalString(data, "updated"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid updated")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if eTag, ok = subscribePayloadOptionalString(data, "eTag"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid eTag")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if custom, ok = subscribePayloadOptionalMap(data, "custom"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid custom")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if status, ok = subscribePayloadOptionalString(data, "status"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid status")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}
		if objectType, ok = subscribePayloadOptionalString(data, "type"); !ok {
			announceSubscribePayloadParsingError(m, channel, "Objects response parsing error: invalid object type")
			return nil, nil, nil, PNObjectsNoneEvent, false
		}

	}

	pnObjectsResult := &PNObjectsResponse{
		Event:       event,
		EventType:   eventType,
		ID:          id,
		Channel:     channel,
		Description: description,
		Timestamp:   timestamp,
		Updated:     updated,
		ETag:        eTag,
		Custom:      custom,
		Status:      status,
		Type:        objectType,
		Data:        data,
		Name:        name,
		ExternalID:  externalID,
		ProfileURL:  profileURL,
		Email:       email,
	}

	pnChannelEvent := &PNChannelEvent{
		Event:             pnObjectsResult.Event,
		ChannelID:         id,
		Description:       pnObjectsResult.Description,
		Timestamp:         pnObjectsResult.Timestamp,
		Name:              pnObjectsResult.Name,
		Updated:           pnObjectsResult.Updated,
		ETag:              pnObjectsResult.ETag,
		Custom:            pnObjectsResult.Custom,
		Status:            status,
		Type:              objectType,
		ActualChannel:     actualCh,
		SubscribedChannel: subscribedCh,
		Channel:           channel,
		Subscription:      subscriptionMatch,
	}

	pnUUIDEvent := &PNUUIDEvent{
		Event:             pnObjectsResult.Event,
		UUID:              id,
		Timestamp:         pnObjectsResult.Timestamp,
		Updated:           pnObjectsResult.Updated,
		ETag:              pnObjectsResult.ETag,
		Custom:            pnObjectsResult.Custom,
		Status:            status,
		Type:              objectType,
		Name:              pnObjectsResult.Name,
		ExternalID:        pnObjectsResult.ExternalID,
		ProfileURL:        pnObjectsResult.ProfileURL,
		Email:             pnObjectsResult.Email,
		ActualChannel:     actualCh,
		SubscribedChannel: subscribedCh,
		Channel:           channel,
		Subscription:      subscriptionMatch,
	}

	pnMembershipEvent := &PNMembershipEvent{
		Event:             pnObjectsResult.Event,
		UUID:              UUID,
		ChannelID:         channelID,
		Description:       pnObjectsResult.Description,
		Timestamp:         pnObjectsResult.Timestamp,
		Custom:            pnObjectsResult.Custom,
		Status:            status,
		Type:              objectType,
		ActualChannel:     actualCh,
		SubscribedChannel: subscribedCh,
		Channel:           pnObjectsResult.Channel,
		Subscription:      subscriptionMatch,
	}

	return pnUUIDEvent, pnChannelEvent, pnMembershipEvent, eventType, true
}

// createPNDataSyncEventResult parses a DataSync internal-publish payload
// (messageType = 5). Returns (nil, true) when the event should be ignored
// (unsupported version). Returns (nil, false) on parse errors that announce
// an unknown status.
func createPNDataSyncEventResult(objPayload interface{}, m *SubscriptionManager, actualCh, subscribedCh, channel, subscriptionMatch string, timetoken int64) (*PNDataSyncEventResult, bool) {
	payload, ok := subscribePayloadMap(objPayload)
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error")
		return nil, false
	}

	version, ok := subscribePayloadOptionalString(payload, "version")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid version")
		return nil, false
	}
	if version == "" {
		m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Ignoring non-versioned DataSync event", false)
		return nil, true
	}
	if version != "1.0" {
		m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, fmt.Sprintf("Ignoring DataSync event version %s", version), false)
		return nil, true
	}

	metadata, ok := subscribePayloadOptionalMap(payload, "metadata")
	if !ok || metadata == nil {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid metadata")
		return nil, false
	}

	source, ok := subscribePayloadRequiredString(metadata, "source")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid source")
		return nil, false
	}
	if source != "data-sync" {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: unexpected source")
		return nil, false
	}

	eventString, ok := subscribePayloadRequiredString(metadata, "event")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid event")
		return nil, false
	}
	typeString, ok := subscribePayloadRequiredString(metadata, "type")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid type")
		return nil, false
	}

	className, ok := subscribePayloadOptionalString(metadata, "className")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid className")
		return nil, false
	}
	classLevelString, ok := subscribePayloadOptionalString(metadata, "classLevel")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid classLevel")
		return nil, false
	}
	classVersion, ok := subscribePayloadOptionalInt(metadata, "classVersion")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid classVersion")
		return nil, false
	}

	data, ok := subscribePayloadOptionalMap(payload, "data")
	if !ok || data == nil {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid data")
		return nil, false
	}

	classLevel := PNEntityClassLevel(classLevelString)
	result := &PNDataSyncEventResult{
		Version:           version,
		Event:             PNDataSyncEvent(eventString),
		Source:            source,
		Type:              PNDataSyncEventType(typeString),
		ClassName:         className,
		ClassLevel:        classLevel,
		ClassVersion:      classVersion,
		Timetoken:         timetoken,
		ActualChannel:     actualCh,
		SubscribedChannel: subscribedCh,
		Channel:           channel,
		Subscription:      subscriptionMatch,
	}

	event := result.Event
	eventType := result.Type

	if event == PNDataSyncEventDelete {
		id, ok := subscribePayloadRequiredString(data, "id")
		if !ok {
			announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid id")
			return nil, false
		}
		deletedAt, ok := subscribePayloadOptionalString(data, "deletedAt")
		if !ok {
			announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid deletedAt")
			return nil, false
		}
		result.ID = id
		result.DeletedAt = deletedAt
		switch eventType {
		case PNDataSyncEventTypeRelationship:
			result.EntityAID = parseDataSyncDeleteEventLinkedID(data, "entityAId", m, channel)
			result.EntityBID = parseDataSyncDeleteEventLinkedID(data, "entityBId", m, channel)
		case PNDataSyncEventTypeMembership:
			result.ChannelID = parseDataSyncDeleteEventLinkedID(data, "channelId", m, channel)
			result.UserID = parseDataSyncDeleteEventLinkedID(data, "userId", m, channel)
		}
		return result, true
	}

	switch eventType {
	case PNDataSyncEventTypeEntity, PNDataSyncEventTypeUser, PNDataSyncEventTypeChannel:
		entity, ok := parseDataSyncEntityFromEventData(data, className, classVersion, classLevel, m, channel)
		if !ok {
			return nil, false
		}
		result.Entity = entity
	case PNDataSyncEventTypeRelationship:
		relationship, ok := parseDataSyncRelationshipFromEventData(data, className, classVersion, m, channel)
		if !ok {
			return nil, false
		}
		result.Relationship = relationship
	case PNDataSyncEventTypeMembership:
		membership, ok := parseDataSyncMembershipFromEventData(data, className, classVersion, m, channel)
		if !ok {
			return nil, false
		}
		result.Membership = membership
	default:
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: unsupported type")
		return nil, false
	}

	return result, true
}

// parseDataSyncDeleteEventLinkedID reads the ID of a resource linked by a
// deleted relationship or membership. The server always sends these IDs, so a
// missing or non-string value is logged as an error and returned empty rather
// than dropping the delete event.
func parseDataSyncDeleteEventLinkedID(data map[string]interface{}, field string, m *SubscriptionManager, channel string) string {
	id, ok := subscribePayloadRequiredString(data, field)
	if !ok {
		m.pubnub.loggerManager.LogSimple(PNLogLevelError, fmt.Sprintf("DataSync response parsing error: invalid %s in delete event on channel %s", field, channel), false)
	}
	return id
}

// dataSyncEventObjectFields holds the system fields shared by entity,
// relationship, and membership create/update event payloads.
type dataSyncEventObjectFields struct {
	id        string
	status    string
	createdAt string
	updatedAt string
	eTag      string
	expiresAt string
	payload   map[string]interface{}
}

func parseDataSyncEventObjectFields(data map[string]interface{}, m *SubscriptionManager, channel string) (dataSyncEventObjectFields, bool) {
	id, ok := subscribePayloadRequiredString(data, "id")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid id")
		return dataSyncEventObjectFields{}, false
	}
	status, ok := subscribePayloadOptionalString(data, "status")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid status")
		return dataSyncEventObjectFields{}, false
	}
	createdAt, ok := subscribePayloadOptionalString(data, "createdAt")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid createdAt")
		return dataSyncEventObjectFields{}, false
	}
	updatedAt, ok := subscribePayloadOptionalString(data, "updatedAt")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid updatedAt")
		return dataSyncEventObjectFields{}, false
	}
	eTag, ok := subscribePayloadOptionalString(data, "eTag")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid eTag")
		return dataSyncEventObjectFields{}, false
	}
	expiresAt, ok := subscribePayloadOptionalString(data, "expiresAt")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid expiresAt")
		return dataSyncEventObjectFields{}, false
	}
	payloadBag, ok := subscribePayloadOptionalMap(data, "payload")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid payload")
		return dataSyncEventObjectFields{}, false
	}

	return dataSyncEventObjectFields{
		id:        id,
		status:    status,
		createdAt: createdAt,
		updatedAt: updatedAt,
		eTag:      eTag,
		expiresAt: expiresAt,
		payload:   payloadBag,
	}, true
}

func parseDataSyncEntityFromEventData(data map[string]interface{}, className string, classVersion int, classLevel PNEntityClassLevel, m *SubscriptionManager, channel string) (*PNEntity, bool) {
	fields, ok := parseDataSyncEventObjectFields(data, m, channel)
	if !ok {
		return nil, false
	}

	return &PNEntity{
		ID:                 fields.id,
		Status:             fields.status,
		EntityClass:        className,
		EntityClassVersion: classVersion,
		EntityClassLevel:   classLevel,
		Payload:            fields.payload,
		CreatedAt:          fields.createdAt,
		UpdatedAt:          fields.updatedAt,
		ETag:               fields.eTag,
		ExpiresAt:          fields.expiresAt,
	}, true
}

func parseDataSyncRelationshipFromEventData(data map[string]interface{}, className string, classVersion int, m *SubscriptionManager, channel string) (*PNRelationship, bool) {
	entityAID, ok := subscribePayloadRequiredString(data, "entityAId")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid entityAId")
		return nil, false
	}
	entityBID, ok := subscribePayloadRequiredString(data, "entityBId")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid entityBId")
		return nil, false
	}
	fields, ok := parseDataSyncEventObjectFields(data, m, channel)
	if !ok {
		return nil, false
	}

	return &PNRelationship{
		ID:                       fields.id,
		EntityAID:                entityAID,
		EntityBID:                entityBID,
		Status:                   fields.status,
		RelationshipClass:        className,
		RelationshipClassVersion: classVersion,
		Payload:                  fields.payload,
		CreatedAt:                fields.createdAt,
		UpdatedAt:                fields.updatedAt,
		ETag:                     fields.eTag,
		ExpiresAt:                fields.expiresAt,
	}, true
}

func parseDataSyncMembershipFromEventData(data map[string]interface{}, className string, classVersion int, m *SubscriptionManager, channel string) (*PNDataSyncMembership, bool) {
	channelID, ok := subscribePayloadRequiredString(data, "channelId")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid channelId")
		return nil, false
	}
	userID, ok := subscribePayloadRequiredString(data, "userId")
	if !ok {
		announceSubscribePayloadParsingError(m, channel, "DataSync response parsing error: invalid userId")
		return nil, false
	}
	fields, ok := parseDataSyncEventObjectFields(data, m, channel)
	if !ok {
		return nil, false
	}

	return &PNDataSyncMembership{
		ID:                       fields.id,
		ChannelID:                channelID,
		UserID:                   userID,
		Status:                   fields.status,
		RelationshipClass:        className,
		RelationshipClassVersion: classVersion,
		Payload:                  fields.payload,
		CreatedAt:                fields.createdAt,
		UpdatedAt:                fields.updatedAt,
		ETag:                     fields.eTag,
		ExpiresAt:                fields.expiresAt,
	}, true
}

func createPNMessageResult(messagePayload interface{}, actualCh, subscribedCh, channel, subscriptionMatch, issuingClientID string, userMetadata interface{}, timetoken int64, CustomMessageType string, error error) *PNMessage {

	pnMessageResult := &PNMessage{
		Message:           messagePayload,
		ActualChannel:     actualCh,
		SubscribedChannel: subscribedCh,
		Channel:           channel,
		Subscription:      subscriptionMatch,
		Timetoken:         timetoken,
		Publisher:         issuingClientID,
		UserMetadata:      userMetadata,
		CustomMessageType: CustomMessageType,
		Error:             error,
	}

	return pnMessageResult
}

// parseCipherInterface handles the decryption in case a cipher key is used
// in case of error it returns data as is.
//
// parameters
// data: the data to decrypt as interface.
// pubnub: PubNub instance for accessing config, crypto module, and logger.
//
// returns the decrypted data as interface and error.
func parseCipherInterface(data interface{}, pubnub *PubNub) (interface{}, error) {
	module := pubnub.getCryptoModule()
	if module != nil {
		pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Crypto: decrypting data, type=%v", reflect.TypeOf(data).Kind()), false)
		switch v := data.(type) {
		case map[string]interface{}:

			if !pubnub.Config.DisablePNOtherProcessing {
				//decrypt pn_other only
				msg, ok := v["pn_other"].(string)
				if ok {
					decrypted, errDecryption := decryptString(module, msg, pubnub.loggerManager)
					if errDecryption != nil {

						return v, errDecryption
					} else {
						var intf interface{}
						err := json.Unmarshal([]byte(decrypted.(string)), &intf)
						if err != nil {
							pubnub.loggerManager.LogSimple(PNLogLevelWarn, fmt.Sprintf("Serialization: JSON unmarshal error after decryption: %v", err), false)
							return intf, err
						}
						v["pn_other"] = intf
						return v, nil
					}
				}
				return v, nil
			}
			pubnub.loggerManager.LogSimple(PNLogLevelTrace, "Crypto: DisablePNOtherProcessing is true, returning as is", false)
			return v, nil
		case string:
			var intf interface{}
			decrypted, errDecryption := decryptString(module, data.(string), pubnub.loggerManager)
			if errDecryption != nil {

				intf = data
				return intf, errDecryption
			}
			err := json.Unmarshal([]byte(decrypted.(string)), &intf)
			if err != nil {
				pubnub.loggerManager.LogSimple(PNLogLevelWarn, fmt.Sprintf("Serialization: JSON unmarshal error after decryption: %v", err), false)
				return intf, err
			}

			return intf, nil
		default:
			pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Crypto: unsupported type for decryption, returning as is: %v", reflect.TypeOf(v).Kind()), false)
			return v, nil
		}
	} else {
		pubnub.loggerManager.LogSimple(PNLogLevelTrace, "Crypto: no crypto module, returning data as is", false)
		return data, nil
	}
}

// AddListener adds a new listener.
func (m *SubscriptionManager) AddListener(listener *Listener) {
	m.listenerManager.addListener(listener)
}

// RemoveListener removes the listener.
func (m *SubscriptionManager) RemoveListener(listener *Listener) {
	m.listenerManager.removeListener(listener)
}

// RemoveAllListeners removes all the listeners.
func (m *SubscriptionManager) RemoveAllListeners() {
	m.listenerManager.removeAllListeners()
}

// GetListeners gets all the listeners.
func (m *SubscriptionManager) GetListeners() map[*Listener]bool {
	listn := m.listenerManager.listeners
	return listn
}

func (m *SubscriptionManager) reconnect() {
	m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Subscription manager reconnecting", false)
	m.reconnectionManager.stopHeartbeatTimer()
	m.stopSubscribeLoop()

	m.pubnub.invalidateManagedHTTPClientsAfterSubscribeReconnect()

	combinedChannels := m.stateManager.prepareChannelList(true)
	combinedGroups := m.stateManager.prepareGroupList(true)

	if len(combinedChannels) == 0 && len(combinedGroups) == 0 {
		m.pubnub.loggerManager.LogSimple(PNLogLevelDebug, "Reconnect aborted: all channels or channel groups unsubscribed", false)
	} else {
		go m.startSubscribeLoop()
		go m.pubnub.heartbeatManager.startHeartbeatTimer(false)
	}
}

// Disconnect stops all open subscribe requests, timers, heartbeats and unsubscribes from all channels
func (m *SubscriptionManager) Disconnect() {
	m.pubnub.loggerManager.LogSimple(PNLogLevelInfo, "Disconnecting subscription manager", false)

	// Signal the worker to exit under the mutex so this read/send never races
	// with Destroy closing and niling the field.
	m.exitSubscriptionManagerMutex.Lock()
	if m.exitSubscriptionManager != nil {
		m.exitSubscriptionManager <- true
	}
	m.exitSubscriptionManagerMutex.Unlock()
	m.reconnectionManager.stopHeartbeatTimer()

	m.pubnub.heartbeatManager.stopHeartbeat(false, false)
	m.unsubscribeAll()
	m.stopSubscribeLoop()

}

func (m *SubscriptionManager) stopSubscribeLoop() {
	m.log("loop stop")

	m.Lock()
	if m.ctx != nil && m.subscribeCancel != nil {
		m.subscribeCancel()
		m.ctx = nil
		m.subscribeCancel = nil
	}
	m.Unlock()

}

func (m *SubscriptionManager) getSubscribedChannels() []string {
	return m.stateManager.prepareChannelList(false)
}

func (m *SubscriptionManager) getSubscribedGroups() []string {
	return m.stateManager.prepareGroupList(false)
}

func (m *SubscriptionManager) unsubscribeAll() {
	m.adaptUnsubscribe(&UnsubscribeOperation{
		Channels:      m.stateManager.prepareChannelList(true),
		ChannelGroups: m.stateManager.prepareGroupList(true),
	})
}

func (m *SubscriptionManager) log(message string) {
	m.pubnub.loggerManager.LogSimple(PNLogLevelTrace, fmt.Sprintf("Subscribe %s: UUID=%s, channels=%v, groups=%v", message, m.pubnub.Config.UUID, m.stateManager.prepareChannelList(true), m.stateManager.prepareGroupList(true)), false)
}
