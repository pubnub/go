package pubnub

import (
	"fmt"
	"net/http"
	"net/url"
)

var emptyHeadUserResponse *PNHeadUserResponse

// PNHeadUserResponse is the (empty) response returned by HeadUser.
type PNHeadUserResponse = PNHeadEntityResponse

type headUserBuilder struct {
	opts *headUserOpts
}

func newHeadUserBuilder(pubnub *PubNub) *headUserBuilder {
	return newHeadUserBuilderWithContext(pubnub, pubnub.ctx)
}

func newHeadUserOpts(pubnub *PubNub, ctx Context) *headUserOpts {
	return &headUserOpts{endpointOpts: endpointOpts{pubnub: pubnub, ctx: ctx}}
}

func newHeadUserBuilderWithContext(pubnub *PubNub, context Context) *headUserBuilder {
	return &headUserBuilder{opts: newHeadUserOpts(pubnub, context)}
}

// ID sets the required identifier of the user to check.
func (b *headUserBuilder) ID(id string) *headUserBuilder {
	b.opts.ID = id
	return b
}

// IfMatchETag sets the ETag for a conditional read via the If-Match header.
func (b *headUserBuilder) IfMatchETag(eTag string) *headUserBuilder {
	b.opts.IfMatchETag = eTag
	b.opts.setIfMatchETag = true
	return b
}

// IfNoneMatchETag sets the ETag for a conditional read via the If-None-Match header.
// A matching live record returns 304 with no body.
func (b *headUserBuilder) IfNoneMatchETag(eTag string) *headUserBuilder {
	b.opts.IfNoneMatchETag = eTag
	b.opts.setIfNoneMatchETag = true
	return b
}

// QueryParam accepts a map, the keys and values of the map are passed as the query string parameters of the URL called by the API.
func (b *headUserBuilder) QueryParam(queryParam map[string]string) *headUserBuilder {
	b.opts.QueryParam = queryParam
	return b
}

// Transport sets the Transport for the headUser request.
func (b *headUserBuilder) Transport(tr http.RoundTripper) *headUserBuilder {
	b.opts.Transport = tr
	return b
}

// GetLogParams returns the user-provided parameters for logging
func (o *headUserOpts) GetLogParams() map[string]interface{} {
	return map[string]interface{}{
		"ID": o.ID,
	}
}

// Execute runs the headUser request.
func (b *headUserBuilder) Execute() (*PNHeadUserResponse, StatusResponse, error) {
	b.opts.pubnub.loggerManager.LogUserInput(PNLogLevelDebug, PNHeadDataSyncUserOperation, b.opts.GetLogParams(), true)

	_, status, err := executeRequest(b.opts)
	if err != nil {
		return emptyHeadUserResponse, status, err
	}

	return &PNHeadUserResponse{}, status, nil
}

type headUserOpts struct {
	endpointOpts

	ID                 string
	IfMatchETag        string
	setIfMatchETag     bool
	IfNoneMatchETag    string
	setIfNoneMatchETag bool
	QueryParam         map[string]string

	Transport http.RoundTripper
}

func (o *headUserOpts) validate() error {
	if o.config().SubscribeKey == "" {
		return newValidationError(o, StrMissingSubKey)
	}
	if o.ID == "" {
		return newValidationError(o, StrMissingUserID)
	}
	return nil
}

func (o *headUserOpts) buildPath() (string, error) {
	return fmt.Sprintf(usersIDPath, o.pubnub.Config.SubscribeKey, o.ID), nil
}

func (o *headUserOpts) buildQuery() (*url.Values, error) {
	q := defaultQuery(o.pubnub.Config.UUID, o.pubnub.telemetryManager)
	SetQueryParam(q, o.QueryParam)
	return q, nil
}

func (o *headUserOpts) buildHeaders() (map[string]string, error) {
	headers := map[string]string{}
	applyDataSyncConditionalHeaders(headers, o.IfMatchETag, o.setIfMatchETag, o.IfNoneMatchETag, o.setIfNoneMatchETag)
	return headers, nil
}

func (o *headUserOpts) httpMethod() string {
	return "HEAD"
}

func (o *headUserOpts) operationType() OperationType {
	return PNHeadDataSyncUserOperation
}
