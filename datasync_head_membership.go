package pubnub

import (
	"fmt"
	"net/http"
	"net/url"
)

var emptyHeadMembershipResponse *PNHeadMembershipResponse

type headMembershipBuilder struct {
	opts *headMembershipOpts
}

func newHeadMembershipBuilder(pubnub *PubNub) *headMembershipBuilder {
	return newHeadMembershipBuilderWithContext(pubnub, pubnub.ctx)
}

func newHeadMembershipOpts(pubnub *PubNub, ctx Context) *headMembershipOpts {
	return &headMembershipOpts{endpointOpts: endpointOpts{pubnub: pubnub, ctx: ctx}}
}

func newHeadMembershipBuilderWithContext(pubnub *PubNub, context Context) *headMembershipBuilder {
	return &headMembershipBuilder{opts: newHeadMembershipOpts(pubnub, context)}
}

// ID sets the required identifier of the membership to check.
func (b *headMembershipBuilder) ID(id string) *headMembershipBuilder {
	b.opts.ID = id
	return b
}

// IfMatchETag sets the ETag for a conditional read via the If-Match header.
func (b *headMembershipBuilder) IfMatchETag(eTag string) *headMembershipBuilder {
	b.opts.IfMatchETag = eTag
	b.opts.setIfMatchETag = true
	return b
}

// IfNoneMatchETag sets the ETag for a conditional read via the If-None-Match header.
// A matching live record returns 304 with no body, unless include is non-empty.
func (b *headMembershipBuilder) IfNoneMatchETag(eTag string) *headMembershipBuilder {
	b.opts.IfNoneMatchETag = eTag
	b.opts.setIfNoneMatchETag = true
	return b
}

// QueryParam accepts a map, the keys and values of the map are passed as the query string parameters of the URL called by the API.
func (b *headMembershipBuilder) QueryParam(queryParam map[string]string) *headMembershipBuilder {
	b.opts.QueryParam = queryParam
	return b
}

// Transport sets the Transport for the headMembership request.
func (b *headMembershipBuilder) Transport(tr http.RoundTripper) *headMembershipBuilder {
	b.opts.Transport = tr
	return b
}

// GetLogParams returns the user-provided parameters for logging
func (o *headMembershipOpts) GetLogParams() map[string]interface{} {
	return map[string]interface{}{
		"ID": o.ID,
	}
}

// Execute runs the headMembership request.
func (b *headMembershipBuilder) Execute() (*PNHeadMembershipResponse, StatusResponse, error) {
	b.opts.pubnub.loggerManager.LogUserInput(PNLogLevelDebug, PNHeadDataSyncMembershipOperation, b.opts.GetLogParams(), true)

	_, status, err := executeRequest(b.opts)
	if err != nil {
		return emptyHeadMembershipResponse, status, err
	}

	return &PNHeadMembershipResponse{}, status, nil
}

type headMembershipOpts struct {
	endpointOpts

	ID                 string
	IfMatchETag        string
	setIfMatchETag     bool
	IfNoneMatchETag    string
	setIfNoneMatchETag bool
	QueryParam         map[string]string

	Transport http.RoundTripper
}

func (o *headMembershipOpts) validate() error {
	if o.config().SubscribeKey == "" {
		return newValidationError(o, StrMissingSubKey)
	}
	if o.ID == "" {
		return newValidationError(o, StrMissingMembershipID)
	}
	return nil
}

func (o *headMembershipOpts) buildPath() (string, error) {
	return fmt.Sprintf(membershipsIDPath, o.pubnub.Config.SubscribeKey, o.ID), nil
}

func (o *headMembershipOpts) buildQuery() (*url.Values, error) {
	q := defaultQuery(o.pubnub.Config.UUID, o.pubnub.telemetryManager)
	SetQueryParam(q, o.QueryParam)
	return q, nil
}

func (o *headMembershipOpts) buildHeaders() (map[string]string, error) {
	headers := map[string]string{}
	applyDataSyncConditionalHeaders(headers, o.IfMatchETag, o.setIfMatchETag, o.IfNoneMatchETag, o.setIfNoneMatchETag)
	return headers, nil
}

func (o *headMembershipOpts) httpMethod() string {
	return "HEAD"
}

func (o *headMembershipOpts) operationType() OperationType {
	return PNHeadDataSyncMembershipOperation
}

// PNHeadMembershipResponse is the (empty) response returned by HeadMembership.
// The server returns no body; the struct exists for API symmetry.
type PNHeadMembershipResponse struct {
	Status int `json:"status,omitempty"`
}
