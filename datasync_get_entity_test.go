package pubnub

import (
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestGetEntityBuildPathQuery(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newGetEntityBuilder(pn).ID("entity-abc").QueryParam(map[string]string{"q1": "v1"})

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/entities/entity-abc", pn.Config.SubscribeKey),
		path, []int{})

	query, err := o.opts.buildQuery()
	assert.Nil(err)
	assert.Equal("v1", query.Get("q1"))

	body, err := o.opts.buildBody()
	assert.Nil(err)
	assert.Empty(body)
}

func TestGetEntityHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newGetEntityBuilder(pn)
	assert.Equal("GET", o.opts.httpMethod())
	assert.Equal(PNGetEntityOperation, o.opts.operationType())
}

func TestGetEntityHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newGetEntityBuilder(pn).ID("entity-abc")
	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	_, hasIfMatch := headers["If-Match"]
	_, hasIfNoneMatch := headers["If-None-Match"]
	assert.False(hasIfMatch)
	assert.False(hasIfNoneMatch)

	o.IfMatchETag("BfklQ...").IfNoneMatchETag("Cxyz1...")
	headers, err = o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("BfklQ...", headers["If-Match"])
	assert.Equal("Cxyz1...", headers["If-None-Match"])
}

func TestGetEntityValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newGetEntityBuilder(pn)
	assert.Contains(o.opts.validate().Error(), StrMissingEntityID)

	pn.Config.SubscribeKey = ""
	o2 := newGetEntityBuilder(pn).ID("entity-abc")
	assert.Contains(o2.opts.validate().Error(), StrMissingSubKey)
}

func TestGetEntityResponseParsing(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	jsonBytes := []byte(`{"status":200,"data":{"id":"entity-abc","entityClass":"vehicle","entityClassVersion":1,"status":"active","payload":{"make":"Toyota"},"eTag":"BfklQ..."}}`)

	r, _, err := newPNEntityResponse(jsonBytes, StatusResponse{}, PNGetEntityOperation, pn)
	assert.Nil(err)
	assert.Equal("entity-abc", r.Data.ID)
	assert.Equal("Toyota", r.Data.Payload["make"])
}

func TestGetEntityResponseParsingNotModified(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	r, status, err := newPNEntityResponse([]byte(""), StatusResponse{StatusCode: 304}, PNGetEntityOperation, pn)
	assert.Nil(err)
	assert.Equal(304, status.StatusCode)
	assert.NotNil(r)
	assert.Empty(r.Data.ID)
}

func TestGetEntityExecuteValidationError(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	_, _, err := pn.DataSync.GetEntity().Execute()
	assert.Contains(err.Error(), StrMissingEntityID)
}
