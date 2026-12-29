package pubnub

import (
	"fmt"
	"net/http"
	"net/url"
)

var emptySetUserResponse *PNUserResponse

type setUserBuilder struct {
	opts *setUserOpts
}

func newSetUserBuilder(pubnub *PubNub) *setUserBuilder {
	return newSetUserBuilderWithContext(pubnub, pubnub.ctx)
}

func newSetUserOpts(pubnub *PubNub, ctx Context) *setUserOpts {
	return &setUserOpts{endpointOpts: endpointOpts{pubnub: pubnub, ctx: ctx}}
}

func newSetUserBuilderWithContext(pubnub *PubNub, context Context) *setUserBuilder {
	return &setUserBuilder{opts: newSetUserOpts(pubnub, context)}
}

// setUserBody is the request envelope sent on PUT /users/{id}.
// entityClass and entityClassLevel are omitted unless their setters are called.
type setUserBody struct {
	Data setUserBodyData `json:"data"`
}

type setUserBodyData struct {
	EntityClass        string                 `json:"entityClass,omitempty"`
	EntityClassVersion int                    `json:"entityClassVersion"`
	EntityClassLevel   PNEntityClassLevel     `json:"entityClassLevel,omitempty"`
	Status             string                 `json:"status,omitempty"`
	Payload            map[string]interface{} `json:"payload,omitempty"`
}

// ID sets the required identifier of the user to create or replace.
func (b *setUserBuilder) ID(id string) *setUserBuilder {
	b.opts.ID = id
	return b
}

// EntityClass sets the optional user class, sent as entityClass. On creation,
// omit it to use the Global User class; an explicit class must be User or a
// descendant. On replacement, a supplied name must match the stored class;
// omitting it makes no assertion.
func (b *setUserBuilder) EntityClass(entityClass string) *setUserBuilder {
	b.opts.EntityClass = entityClass
	return b
}

// EntityClassVersion sets the required schema version of the entity class (>= 1).
func (b *setUserBuilder) EntityClassVersion(version int) *setUserBuilder {
	b.opts.EntityClassVersion = version
	return b
}

// EntityClassLevel sets the optional class scope (Global or SubKey), sent as
// entityClassLevel. On creation it disambiguates classes that share a name.
// On replacement, a supplied level must match the stored identity; omitting it
// makes no assertion.
func (b *setUserBuilder) EntityClassLevel(level PNEntityClassLevel) *setUserBuilder {
	b.opts.EntityClassLevel = level
	return b
}

// Status sets the optional user status (e.g. "active").
func (b *setUserBuilder) Status(status string) *setUserBuilder {
	b.opts.Status = status
	return b
}

// Payload sets the custom profile fields. Under the default PAM projection this
// replaces the entire payload; omitted keys are removed. An empty map is sent
// as {}. Not calling Payload, or passing nil, omits the field so the server
// resets it to default.
func (b *setUserBuilder) Payload(payload map[string]interface{}) *setUserBuilder {
	b.opts.Payload = payload
	b.opts.setPayload = true
	return b
}

// EntityTtlSec sets the optional creation-time TTL override in seconds.
// Valid values are 0 through 315569260. Unset uses the entity class TTL.
// Zero expires the record immediately. The override applies only when this
// PUT creates a missing record; replacement keeps the original expiration.
func (b *setUserBuilder) EntityTtlSec(ttl int) *setUserBuilder {
	b.opts.EntityTtlSec = ttl
	b.opts.setEntityTtlSec = true
	return b
}

// IfMatchETag sets the ETag for optimistic concurrency control via the If-Match header.
// A nonempty value, including "*", makes this PUT replacement-only.
func (b *setUserBuilder) IfMatchETag(eTag string) *setUserBuilder {
	b.opts.IfMatchETag = eTag
	b.opts.setIfMatchETag = true
	return b
}

// IfNoneMatchETag sets the If-None-Match header. "*" makes this PUT creation-only.
func (b *setUserBuilder) IfNoneMatchETag(eTag string) *setUserBuilder {
	b.opts.IfNoneMatchETag = eTag
	b.opts.setIfNoneMatchETag = true
	return b
}

// QueryParam accepts a map, the keys and values of the map are passed as the query string parameters of the URL called by the API.
func (b *setUserBuilder) QueryParam(queryParam map[string]string) *setUserBuilder {
	b.opts.QueryParam = queryParam
	return b
}

// Transport sets the Transport for the setUser request.
func (b *setUserBuilder) Transport(tr http.RoundTripper) *setUserBuilder {
	b.opts.Transport = tr
	return b
}

// GetLogParams returns the user-provided parameters for logging
func (o *setUserOpts) GetLogParams() map[string]interface{} {
	params := map[string]interface{}{
		"ID":                 o.ID,
		"EntityClassVersion": o.EntityClassVersion,
	}
	if o.EntityClass != "" {
		params["EntityClass"] = o.EntityClass
	}
	if o.EntityClassLevel != "" {
		params["EntityClassLevel"] = o.EntityClassLevel
	}
	if o.Status != "" {
		params["Status"] = o.Status
	}
	if o.Payload != nil {
		params["Payload"] = fmt.Sprintf("%v", o.Payload)
	}
	if o.setEntityTtlSec {
		params["EntityTtlSec"] = o.EntityTtlSec
	}
	return params
}

// Execute runs the setUser request.
func (b *setUserBuilder) Execute() (*PNUserResponse, StatusResponse, error) {
	b.opts.pubnub.loggerManager.LogUserInput(PNLogLevelDebug, PNSetDataSyncUserOperation, b.opts.GetLogParams(), true)

	rawJSON, status, err := executeRequest(b.opts)
	if err != nil {
		return emptySetUserResponse, status, err
	}

	return newPNEntityResponse(rawJSON, status, PNSetDataSyncUserOperation, b.opts.pubnub)
}

type setUserOpts struct {
	endpointOpts

	ID                 string
	EntityClass        string
	EntityClassVersion int
	EntityClassLevel   PNEntityClassLevel
	Status             string
	Payload            map[string]interface{}
	setPayload         bool
	EntityTtlSec       int
	setEntityTtlSec    bool
	IfMatchETag        string
	setIfMatchETag     bool
	IfNoneMatchETag    string
	setIfNoneMatchETag bool
	QueryParam         map[string]string

	Transport http.RoundTripper
}

func (o *setUserOpts) validate() error {
	if o.config().SubscribeKey == "" {
		return newValidationError(o, StrMissingSubKey)
	}
	if o.ID == "" {
		return newValidationError(o, StrMissingUserID)
	}
	if o.EntityClassVersion < 1 {
		return newValidationError(o, StrInvalidEntityClassVersion)
	}
	if invalidDataSyncEntityTtlSec(o.setEntityTtlSec, o.EntityTtlSec) {
		return newValidationError(o, StrInvalidEntityTtlSec)
	}
	return nil
}

func (o *setUserOpts) buildPath() (string, error) {
	return fmt.Sprintf(usersIDPath, o.pubnub.Config.SubscribeKey, o.ID), nil
}

func (o *setUserOpts) buildQuery() (*url.Values, error) {
	q := defaultQuery(o.pubnub.Config.UUID, o.pubnub.telemetryManager)
	SetQueryParam(q, o.QueryParam)
	return q, nil
}

func (o *setUserOpts) buildBody() ([]byte, error) {
	jsonEncBytes, errEnc := marshalDataSyncEntitySetBody(o.EntityClassVersion, o.EntityClass, o.EntityClassLevel, o.Status, o.Payload, o.setPayload, o.EntityTtlSec, o.setEntityTtlSec)
	if errEnc != nil {
		o.pubnub.loggerManager.LogError(errEnc, "SetUserSerializationFailed", PNSetDataSyncUserOperation, true)
		return []byte{}, errEnc
	}
	return jsonEncBytes, nil
}

func (o *setUserOpts) buildHeaders() (map[string]string, error) {
	headers := map[string]string{
		"Content-Type": userContentType,
	}
	applyDataSyncConditionalHeaders(headers, o.IfMatchETag, o.setIfMatchETag, o.IfNoneMatchETag, o.setIfNoneMatchETag)
	return headers, nil
}

func (o *setUserOpts) httpMethod() string {
	return "PUT"
}

func (o *setUserOpts) operationType() OperationType {
	return PNSetDataSyncUserOperation
}
