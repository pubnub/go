package pubnub

import (
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestHeadEntityBuildPathQueryHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadEntityBuilder(pn).ID("entity-abc").IfNoneMatchETag("BfklQ...").QueryParam(map[string]string{"q1": "v1"})

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/entities/entity-abc", pn.Config.SubscribeKey),
		path, []int{})

	query, err := o.opts.buildQuery()
	assert.Nil(err)
	assert.Equal("v1", query.Get("q1"))

	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("BfklQ...", headers["If-None-Match"])
}

func TestHeadEntityHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newHeadEntityBuilder(pn)
	assert.Equal("HEAD", o.opts.httpMethod())
	assert.Equal(PNHeadEntityOperation, o.opts.operationType())
	assert.Equal("Head Entity", o.opts.operationType().String())
}

func TestHeadEntityValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadEntityBuilder(pn)
	assert.Contains(o.opts.validate().Error(), StrMissingEntityID)

	pn.Config.SubscribeKey = ""
	o2 := newHeadEntityBuilder(pn).ID("entity-abc")
	assert.Contains(o2.opts.validate().Error(), StrMissingSubKey)
}

func TestHeadEntityExecuteValidationError(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	_, _, err := pn.DataSync.HeadEntity().Execute()
	assert.Contains(err.Error(), StrMissingEntityID)
}
