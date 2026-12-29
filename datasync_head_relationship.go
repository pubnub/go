package pubnub

import (
	"fmt"
	"net/http"
	"net/url"
)

var emptyHeadRelationshipResponse *PNHeadRelationshipResponse

type headRelationshipBuilder struct {
	opts *headRelationshipOpts
}

func newHeadRelationshipBuilder(pubnub *PubNub) *headRelationshipBuilder {
	return newHeadRelationshipBuilderWithContext(pubnub, pubnub.ctx)
}

func newHeadRelationshipOpts(pubnub *PubNub, ctx Context) *headRelationshipOpts {
	return &headRelationshipOpts{endpointOpts: endpointOpts{pubnub: pubnub, ctx: ctx}}
}

func newHeadRelationshipBuilderWithContext(pubnub *PubNub, context Context) *headRelationshipBuilder {
	return &headRelationshipBuilder{opts: newHeadRelationshipOpts(pubnub, context)}
}

// ID sets the required identifier of the relationship to check.
func (b *headRelationshipBuilder) ID(id string) *headRelationshipBuilder {
	b.opts.ID = id
	return b
}

// IfMatchETag sets the ETag for a conditional read via the If-Match header.
func (b *headRelationshipBuilder) IfMatchETag(eTag string) *headRelationshipBuilder {
	b.opts.IfMatchETag = eTag
	b.opts.setIfMatchETag = true
	return b
}

// IfNoneMatchETag sets the ETag for a conditional read via the If-None-Match header.
// A matching live record returns 304 with no body.
func (b *headRelationshipBuilder) IfNoneMatchETag(eTag string) *headRelationshipBuilder {
	b.opts.IfNoneMatchETag = eTag
	b.opts.setIfNoneMatchETag = true
	return b
}

// QueryParam accepts a map, the keys and values of the map are passed as the query string parameters of the URL called by the API.
func (b *headRelationshipBuilder) QueryParam(queryParam map[string]string) *headRelationshipBuilder {
	b.opts.QueryParam = queryParam
	return b
}

// Transport sets the Transport for the headRelationship request.
func (b *headRelationshipBuilder) Transport(tr http.RoundTripper) *headRelationshipBuilder {
	b.opts.Transport = tr
	return b
}

// GetLogParams returns the user-provided parameters for logging
func (o *headRelationshipOpts) GetLogParams() map[string]interface{} {
	return map[string]interface{}{
		"ID": o.ID,
	}
}

// Execute runs the headRelationship request.
func (b *headRelationshipBuilder) Execute() (*PNHeadRelationshipResponse, StatusResponse, error) {
	b.opts.pubnub.loggerManager.LogUserInput(PNLogLevelDebug, PNHeadRelationshipOperation, b.opts.GetLogParams(), true)

	_, status, err := executeRequest(b.opts)
	if err != nil {
		return emptyHeadRelationshipResponse, status, err
	}

	return &PNHeadRelationshipResponse{}, status, nil
}

type headRelationshipOpts struct {
	endpointOpts

	ID                 string
	IfMatchETag        string
	setIfMatchETag     bool
	IfNoneMatchETag    string
	setIfNoneMatchETag bool
	QueryParam         map[string]string

	Transport http.RoundTripper
}

func (o *headRelationshipOpts) validate() error {
	if o.config().SubscribeKey == "" {
		return newValidationError(o, StrMissingSubKey)
	}
	if o.ID == "" {
		return newValidationError(o, StrMissingRelationshipID)
	}
	return nil
}

func (o *headRelationshipOpts) buildPath() (string, error) {
	return fmt.Sprintf(relationshipsIDPath, o.pubnub.Config.SubscribeKey, o.ID), nil
}

func (o *headRelationshipOpts) buildQuery() (*url.Values, error) {
	q := defaultQuery(o.pubnub.Config.UUID, o.pubnub.telemetryManager)
	SetQueryParam(q, o.QueryParam)
	return q, nil
}

func (o *headRelationshipOpts) buildHeaders() (map[string]string, error) {
	headers := map[string]string{}
	applyDataSyncConditionalHeaders(headers, o.IfMatchETag, o.setIfMatchETag, o.IfNoneMatchETag, o.setIfNoneMatchETag)
	return headers, nil
}

func (o *headRelationshipOpts) httpMethod() string {
	return "HEAD"
}

func (o *headRelationshipOpts) operationType() OperationType {
	return PNHeadRelationshipOperation
}

// PNHeadRelationshipResponse is the (empty) response returned by HeadRelationship.
// The server returns no body; the struct exists for API symmetry.
type PNHeadRelationshipResponse struct {
	Status int `json:"status,omitempty"`
}
