package pubnub

import (
	"fmt"
	"net/http"
	"net/url"
)

var emptySetMembershipResponse *PNDataSyncMembershipResponse

type setMembershipBuilder struct {
	opts *setMembershipOpts
}

func newSetMembershipBuilder(pubnub *PubNub) *setMembershipBuilder {
	return newSetMembershipBuilderWithContext(pubnub, pubnub.ctx)
}

func newSetMembershipOpts(pubnub *PubNub, ctx Context) *setMembershipOpts {
	return &setMembershipOpts{endpointOpts: endpointOpts{pubnub: pubnub, ctx: ctx}}
}

func newSetMembershipBuilderWithContext(pubnub *PubNub, context Context) *setMembershipBuilder {
	return &setMembershipBuilder{opts: newSetMembershipOpts(pubnub, context)}
}

// setMembershipBody is the request envelope sent on PUT /memberships/{id}.
// channelId and userId are omitted unless their setters are called. The class
// is always Global Membership.
type setMembershipBody struct {
	Data setMembershipBodyData `json:"data"`
}

type setMembershipBodyData struct {
	ChannelID                string                 `json:"channelId,omitempty"`
	UserID                   string                 `json:"userId,omitempty"`
	RelationshipClassVersion int                    `json:"relationshipClassVersion"`
	Status                   string                 `json:"status,omitempty"`
	Payload                  map[string]interface{} `json:"payload,omitempty"`
}

// ID sets the required identifier of the membership to create or replace.
func (b *setMembershipBuilder) ID(id string) *setMembershipBuilder {
	b.opts.ID = id
	return b
}

// ChannelID sets the optional linked channel identifier, sent as channelId.
// The server requires it when this PUT creates a missing membership. On
// replacement, a supplied ID must match the stored channel; omitting it makes
// no assertion. The membership class is always Global Membership.
func (b *setMembershipBuilder) ChannelID(channelID string) *setMembershipBuilder {
	b.opts.ChannelID = channelID
	return b
}

// UserID sets the optional linked user identifier, sent as userId. The server
// requires it when this PUT creates a missing membership. On replacement, a
// supplied ID must match the stored user; omitting it makes no assertion.
func (b *setMembershipBuilder) UserID(userID string) *setMembershipBuilder {
	b.opts.UserID = userID
	return b
}

// RelationshipClassVersion sets the required schema version of the Membership
// relationship class (>= 1).
func (b *setMembershipBuilder) RelationshipClassVersion(version int) *setMembershipBuilder {
	b.opts.RelationshipClassVersion = version
	return b
}

// Status sets the optional membership status (e.g. "active").
func (b *setMembershipBuilder) Status(status string) *setMembershipBuilder {
	b.opts.Status = status
	return b
}

// Payload sets the custom membership fields. Under the default PAM projection
// this replaces the entire payload; omitted keys are removed. An empty map is
// sent as {}. Not calling Payload, or passing nil, omits the field so the
// server resets it to default.
func (b *setMembershipBuilder) Payload(payload map[string]interface{}) *setMembershipBuilder {
	b.opts.Payload = payload
	b.opts.setPayload = true
	return b
}

// IfMatchETag sets the ETag for optimistic concurrency control via the If-Match header.
// A nonempty value, including "*", makes this PUT replacement-only.
func (b *setMembershipBuilder) IfMatchETag(eTag string) *setMembershipBuilder {
	b.opts.IfMatchETag = eTag
	b.opts.setIfMatchETag = true
	return b
}

// IfNoneMatchETag sets the If-None-Match header. "*" makes this PUT creation-only.
func (b *setMembershipBuilder) IfNoneMatchETag(eTag string) *setMembershipBuilder {
	b.opts.IfNoneMatchETag = eTag
	b.opts.setIfNoneMatchETag = true
	return b
}

// QueryParam accepts a map, the keys and values of the map are passed as the query string parameters of the URL called by the API.
func (b *setMembershipBuilder) QueryParam(queryParam map[string]string) *setMembershipBuilder {
	b.opts.QueryParam = queryParam
	return b
}

// Transport sets the Transport for the setMembership request.
func (b *setMembershipBuilder) Transport(tr http.RoundTripper) *setMembershipBuilder {
	b.opts.Transport = tr
	return b
}

// GetLogParams returns the user-provided parameters for logging
func (o *setMembershipOpts) GetLogParams() map[string]interface{} {
	params := map[string]interface{}{
		"ID":                       o.ID,
		"RelationshipClassVersion": o.RelationshipClassVersion,
	}
	if o.ChannelID != "" {
		params["ChannelID"] = o.ChannelID
	}
	if o.UserID != "" {
		params["UserID"] = o.UserID
	}
	if o.Status != "" {
		params["Status"] = o.Status
	}
	if o.Payload != nil {
		params["Payload"] = fmt.Sprintf("%v", o.Payload)
	}
	return params
}

// Execute runs the setMembership request.
func (b *setMembershipBuilder) Execute() (*PNDataSyncMembershipResponse, StatusResponse, error) {
	b.opts.pubnub.loggerManager.LogUserInput(PNLogLevelDebug, PNSetDataSyncMembershipOperation, b.opts.GetLogParams(), true)

	rawJSON, status, err := executeRequest(b.opts)
	if err != nil {
		return emptySetMembershipResponse, status, err
	}

	return newPNDataSyncMembershipResponse(rawJSON, status, PNSetDataSyncMembershipOperation, b.opts.pubnub)
}

type setMembershipOpts struct {
	endpointOpts

	ID                       string
	ChannelID                string
	UserID                   string
	RelationshipClassVersion int
	Status                   string
	Payload                  map[string]interface{}
	setPayload               bool
	IfMatchETag              string
	setIfMatchETag           bool
	IfNoneMatchETag          string
	setIfNoneMatchETag       bool
	QueryParam               map[string]string

	Transport http.RoundTripper
}

func (o *setMembershipOpts) validate() error {
	if o.config().SubscribeKey == "" {
		return newValidationError(o, StrMissingSubKey)
	}
	if o.ID == "" {
		return newValidationError(o, StrMissingMembershipID)
	}
	if o.RelationshipClassVersion < 1 {
		return newValidationError(o, StrInvalidRelationshipClassVersion)
	}
	return nil
}

func (o *setMembershipOpts) buildPath() (string, error) {
	return fmt.Sprintf(membershipsIDPath, o.pubnub.Config.SubscribeKey, o.ID), nil
}

func (o *setMembershipOpts) buildQuery() (*url.Values, error) {
	q := defaultQuery(o.pubnub.Config.UUID, o.pubnub.telemetryManager)
	SetQueryParam(q, o.QueryParam)
	return q, nil
}

func (o *setMembershipOpts) buildBody() ([]byte, error) {
	jsonEncBytes, errEnc := marshalDataSyncMembershipSetBody(o.RelationshipClassVersion, o.ChannelID, o.UserID, o.Status, o.Payload, o.setPayload)
	if errEnc != nil {
		o.pubnub.loggerManager.LogError(errEnc, "SetMembershipSerializationFailed", PNSetDataSyncMembershipOperation, true)
		return []byte{}, errEnc
	}
	return jsonEncBytes, nil
}

func (o *setMembershipOpts) buildHeaders() (map[string]string, error) {
	headers := map[string]string{
		"Content-Type": membershipContentType,
	}
	applyDataSyncConditionalHeaders(headers, o.IfMatchETag, o.setIfMatchETag, o.IfNoneMatchETag, o.setIfNoneMatchETag)
	return headers, nil
}

func (o *setMembershipOpts) httpMethod() string {
	return "PUT"
}

func (o *setMembershipOpts) operationType() OperationType {
	return PNSetDataSyncMembershipOperation
}
