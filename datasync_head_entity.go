package pubnub

import (
	"fmt"
	"net/http"
	"net/url"
)

var emptyHeadEntityResponse *PNHeadEntityResponse

type headEntityBuilder struct {
	opts *headEntityOpts
}

func newHeadEntityBuilder(pubnub *PubNub) *headEntityBuilder {
	return newHeadEntityBuilderWithContext(pubnub, pubnub.ctx)
}

func newHeadEntityOpts(pubnub *PubNub, ctx Context) *headEntityOpts {
	return &headEntityOpts{endpointOpts: endpointOpts{pubnub: pubnub, ctx: ctx}}
}

func newHeadEntityBuilderWithContext(pubnub *PubNub, context Context) *headEntityBuilder {
	return &headEntityBuilder{opts: newHeadEntityOpts(pubnub, context)}
}

// ID sets the required identifier of the entity to check.
func (b *headEntityBuilder) ID(id string) *headEntityBuilder {
	b.opts.ID = id
	return b
}

// IfMatchETag sets the ETag for a conditional read via the If-Match header.
func (b *headEntityBuilder) IfMatchETag(eTag string) *headEntityBuilder {
	b.opts.IfMatchETag = eTag
	b.opts.setIfMatchETag = true
	return b
}

// IfNoneMatchETag sets the ETag for a conditional read via the If-None-Match header.
// A matching live record returns 304 with no body.
func (b *headEntityBuilder) IfNoneMatchETag(eTag string) *headEntityBuilder {
	b.opts.IfNoneMatchETag = eTag
	b.opts.setIfNoneMatchETag = true
	return b
}

// QueryParam accepts a map, the keys and values of the map are passed as the query string parameters of the URL called by the API.
func (b *headEntityBuilder) QueryParam(queryParam map[string]string) *headEntityBuilder {
	b.opts.QueryParam = queryParam
	return b
}

// Transport sets the Transport for the headEntity request.
func (b *headEntityBuilder) Transport(tr http.RoundTripper) *headEntityBuilder {
	b.opts.Transport = tr
	return b
}

// GetLogParams returns the user-provided parameters for logging
func (o *headEntityOpts) GetLogParams() map[string]interface{} {
	return map[string]interface{}{
		"ID": o.ID,
	}
}

// Execute runs the headEntity request.
func (b *headEntityBuilder) Execute() (*PNHeadEntityResponse, StatusResponse, error) {
	b.opts.pubnub.loggerManager.LogUserInput(PNLogLevelDebug, PNHeadEntityOperation, b.opts.GetLogParams(), true)

	_, status, err := executeRequest(b.opts)
	if err != nil {
		return emptyHeadEntityResponse, status, err
	}

	return &PNHeadEntityResponse{}, status, nil
}

type headEntityOpts struct {
	endpointOpts

	ID                 string
	IfMatchETag        string
	setIfMatchETag     bool
	IfNoneMatchETag    string
	setIfNoneMatchETag bool
	QueryParam         map[string]string

	Transport http.RoundTripper
}

func (o *headEntityOpts) validate() error {
	if o.config().SubscribeKey == "" {
		return newValidationError(o, StrMissingSubKey)
	}
	if o.ID == "" {
		return newValidationError(o, StrMissingEntityID)
	}
	return nil
}

func (o *headEntityOpts) buildPath() (string, error) {
	return fmt.Sprintf(entitiesIDPath, o.pubnub.Config.SubscribeKey, o.ID), nil
}

func (o *headEntityOpts) buildQuery() (*url.Values, error) {
	q := defaultQuery(o.pubnub.Config.UUID, o.pubnub.telemetryManager)
	SetQueryParam(q, o.QueryParam)
	return q, nil
}

func (o *headEntityOpts) buildHeaders() (map[string]string, error) {
	headers := map[string]string{}
	applyDataSyncConditionalHeaders(headers, o.IfMatchETag, o.setIfMatchETag, o.IfNoneMatchETag, o.setIfNoneMatchETag)
	return headers, nil
}

func (o *headEntityOpts) httpMethod() string {
	return "HEAD"
}

func (o *headEntityOpts) operationType() OperationType {
	return PNHeadEntityOperation
}

// PNHeadEntityResponse is the (empty) response returned by HeadEntity. The
// server returns no body; the struct exists for API symmetry.
type PNHeadEntityResponse struct {
	Status int `json:"status,omitempty"`
}
