package pubnub

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestSetEntityBuildPathBody(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetEntityBuilder(pn).
		ID("entity-abc").
		EntityClassVersion(2).
		Status("active").
		Payload(map[string]interface{}{"color": "blue"})

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/entities/entity-abc", pn.Config.SubscribeKey),
		path, []int{})

	body, err := o.opts.buildBody()
	assert.Nil(err)

	var parsed setEntityBody
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Equal(2, parsed.Data.EntityClassVersion)
	assert.Equal("active", parsed.Data.Status)
	assert.Equal("blue", parsed.Data.Payload["color"])
	assert.Empty(parsed.Data.EntityClass)
	assert.Empty(parsed.Data.EntityClassLevel)
	assert.False(strings.Contains(string(body), "entityClass\":"))
	assert.NotContains(string(body), `"entityClassLevel"`)
}

func TestSetEntityClassIdentity(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	classOnly := newSetEntityBuilder(pn).
		ID("entity-abc").
		EntityClass("Product").
		EntityClassVersion(1)
	body, err := classOnly.opts.buildBody()
	assert.Nil(err)
	assert.Contains(string(body), `"entityClass":"Product"`)
	assert.NotContains(string(body), `"entityClassLevel"`)

	var parsed setEntityBody
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Equal("Product", parsed.Data.EntityClass)
	assert.Empty(parsed.Data.EntityClassLevel)

	both := newSetEntityBuilder(pn).
		ID("entity-abc").
		EntityClass("Product").
		EntityClassLevel(PNEntityClassLevelSubKey).
		EntityClassVersion(1).
		Status("active")
	body, err = both.opts.buildBody()
	assert.Nil(err)
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Equal("Product", parsed.Data.EntityClass)
	assert.Equal(PNEntityClassLevelSubKey, parsed.Data.EntityClassLevel)
	assert.Equal(1, parsed.Data.EntityClassVersion)
	assert.Equal("active", parsed.Data.Status)
}

func TestSetEntityEmptyPayloadIsSent(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetEntityBuilder(pn).
		ID("entity-abc").
		EntityClassVersion(2).
		Payload(map[string]interface{}{})

	body, err := o.opts.buildBody()
	assert.Nil(err)
	assert.Contains(string(body), `"payload":{}`)

	var parsed setEntityBody
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.NotNil(parsed.Data.Payload)
	assert.Empty(parsed.Data.Payload)
}

func TestSetEntityOmittedPayloadIsNotSent(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetEntityBuilder(pn).
		ID("entity-abc").
		EntityClassVersion(2)

	body, err := o.opts.buildBody()
	assert.Nil(err)
	assert.NotContains(string(body), `"payload"`)

	var parsed setEntityBody
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Nil(parsed.Data.Payload)
}

func TestSetEntityNilPayloadIsNotSent(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetEntityBuilder(pn).
		ID("entity-abc").
		EntityClassVersion(2).
		Payload(nil)

	body, err := o.opts.buildBody()
	assert.Nil(err)
	assert.NotContains(string(body), `"payload"`)

	var parsed setEntityBody
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Nil(parsed.Data.Payload)
}

func TestSetEntityHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(2)
	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal(entityContentType, headers["Content-Type"])
	_, hasIfMatch := headers["If-Match"]
	assert.False(hasIfMatch)

	o.IfMatchETag("BfklQ...")
	headers, err = o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("BfklQ...", headers["If-Match"])

	o.IfNoneMatchETag("*")
	headers, err = o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("BfklQ...", headers["If-Match"])
	assert.Equal("*", headers["If-None-Match"])
}

func TestSetEntityHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newSetEntityBuilder(pn)
	assert.Equal("PUT", o.opts.httpMethod())
	assert.Equal(PNSetEntityOperation, o.opts.operationType())
}

func TestSetEntityValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetEntityBuilder(pn).EntityClassVersion(2)
	assert.Contains(o.opts.validate().Error(), StrMissingEntityID)

	o2 := newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(0)
	assert.Contains(o2.opts.validate().Error(), StrInvalidEntityClassVersion)

	pn.Config.SubscribeKey = ""
	o3 := newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(2)
	assert.Contains(o3.opts.validate().Error(), StrMissingSubKey)
}

func TestSetEntityResponseParsing(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	jsonBytes := []byte(`{"status":200,"data":{"id":"entity-abc","entityClass":"vehicle","entityClassVersion":2,"status":"active","eTag":"Cxyz1..."}}`)

	r, _, err := newPNEntityResponse(jsonBytes, StatusResponse{}, PNSetEntityOperation, pn)
	assert.Nil(err)
	assert.Equal(2, r.Data.EntityClassVersion)
	assert.Equal("Cxyz1...", r.Data.ETag)
}

func TestSetEntityExecuteValidationError(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	_, _, err := pn.DataSync.SetEntity().EntityClassVersion(2).Execute()
	assert.Contains(err.Error(), StrMissingEntityID)
}

func TestSetEntityTtlSecSerialization(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	unset := newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(1)
	body, err := unset.opts.buildBody()
	assert.Nil(err)
	assert.NotContains(string(body), `"entityTtlSec"`)

	withTTL := newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(1).EntityTtlSec(86400)
	body, err = withTTL.opts.buildBody()
	assert.Nil(err)
	assert.Contains(string(body), `"entityTtlSec":86400`)

	zero := newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(1).EntityTtlSec(0)
	body, err = zero.opts.buildBody()
	assert.Nil(err)
	assert.Contains(string(body), `"entityTtlSec":0`)
}

func TestSetEntityTtlSecValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	want := "pubnub/validation: pubnub: Set Entity: " + StrInvalidEntityTtlSec

	assert.Nil(newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(1).EntityTtlSec(0).opts.validate())
	assert.Nil(newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(1).EntityTtlSec(dataSyncMaxEntityTtlSec).opts.validate())
	assert.Equal(want, newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(1).EntityTtlSec(-1).opts.validate().Error())
	assert.Equal(want, newSetEntityBuilder(pn).ID("entity-abc").EntityClassVersion(1).EntityTtlSec(dataSyncMaxEntityTtlSec+1).opts.validate().Error())
}
