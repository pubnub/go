package pubnub

import (
	"fmt"
	"net/http"
	"net/url"
)

var emptyHeadChannelResponse *PNHeadChannelResponse

// PNHeadChannelResponse is the (empty) response returned by HeadChannel.
type PNHeadChannelResponse = PNHeadEntityResponse

type headChannelBuilder struct {
	opts *headChannelOpts
}

func newHeadChannelBuilder(pubnub *PubNub) *headChannelBuilder {
	return newHeadChannelBuilderWithContext(pubnub, pubnub.ctx)
}

func newHeadChannelOpts(pubnub *PubNub, ctx Context) *headChannelOpts {
	return &headChannelOpts{endpointOpts: endpointOpts{pubnub: pubnub, ctx: ctx}}
}

func newHeadChannelBuilderWithContext(pubnub *PubNub, context Context) *headChannelBuilder {
	return &headChannelBuilder{opts: newHeadChannelOpts(pubnub, context)}
}

// ID sets the required identifier of the channel to check.
func (b *headChannelBuilder) ID(id string) *headChannelBuilder {
	b.opts.ID = id
	return b
}

// IfMatchETag sets the ETag for a conditional read via the If-Match header.
func (b *headChannelBuilder) IfMatchETag(eTag string) *headChannelBuilder {
	b.opts.IfMatchETag = eTag
	b.opts.setIfMatchETag = true
	return b
}

// IfNoneMatchETag sets the ETag for a conditional read via the If-None-Match header.
// A matching live record returns 304 with no body.
func (b *headChannelBuilder) IfNoneMatchETag(eTag string) *headChannelBuilder {
	b.opts.IfNoneMatchETag = eTag
	b.opts.setIfNoneMatchETag = true
	return b
}

// QueryParam accepts a map, the keys and values of the map are passed as the query string parameters of the URL called by the API.
func (b *headChannelBuilder) QueryParam(queryParam map[string]string) *headChannelBuilder {
	b.opts.QueryParam = queryParam
	return b
}

// Transport sets the Transport for the headChannel request.
func (b *headChannelBuilder) Transport(tr http.RoundTripper) *headChannelBuilder {
	b.opts.Transport = tr
	return b
}

// GetLogParams returns the user-provided parameters for logging
func (o *headChannelOpts) GetLogParams() map[string]interface{} {
	return map[string]interface{}{
		"ID": o.ID,
	}
}

// Execute runs the headChannel request.
func (b *headChannelBuilder) Execute() (*PNHeadChannelResponse, StatusResponse, error) {
	b.opts.pubnub.loggerManager.LogUserInput(PNLogLevelDebug, PNHeadDataSyncChannelOperation, b.opts.GetLogParams(), true)

	_, status, err := executeRequest(b.opts)
	if err != nil {
		return emptyHeadChannelResponse, status, err
	}

	return &PNHeadChannelResponse{}, status, nil
}

type headChannelOpts struct {
	endpointOpts

	ID                 string
	IfMatchETag        string
	setIfMatchETag     bool
	IfNoneMatchETag    string
	setIfNoneMatchETag bool
	QueryParam         map[string]string

	Transport http.RoundTripper
}

func (o *headChannelOpts) validate() error {
	if o.config().SubscribeKey == "" {
		return newValidationError(o, StrMissingSubKey)
	}
	if o.ID == "" {
		return newValidationError(o, StrMissingChannelID)
	}
	return nil
}

func (o *headChannelOpts) buildPath() (string, error) {
	return fmt.Sprintf(channelsIDPath, o.pubnub.Config.SubscribeKey, o.ID), nil
}

func (o *headChannelOpts) buildQuery() (*url.Values, error) {
	q := defaultQuery(o.pubnub.Config.UUID, o.pubnub.telemetryManager)
	SetQueryParam(q, o.QueryParam)
	return q, nil
}

func (o *headChannelOpts) buildHeaders() (map[string]string, error) {
	headers := map[string]string{}
	applyDataSyncConditionalHeaders(headers, o.IfMatchETag, o.setIfMatchETag, o.IfNoneMatchETag, o.setIfNoneMatchETag)
	return headers, nil
}

func (o *headChannelOpts) httpMethod() string {
	return "HEAD"
}

func (o *headChannelOpts) operationType() OperationType {
	return PNHeadDataSyncChannelOperation
}
