package pubnub

import (
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestHeadRelationshipBuildPathHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadRelationshipBuilder(pn).ID("r-123").IfMatchETag("1")

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/relationships/r-123", pn.Config.SubscribeKey),
		path, []int{})

	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("1", headers["If-Match"])
}

func TestHeadRelationshipHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newHeadRelationshipBuilder(pn)
	assert.Equal("HEAD", o.opts.httpMethod())
	assert.Equal(PNHeadRelationshipOperation, o.opts.operationType())
	assert.Equal("Head Relationship", o.opts.operationType().String())
}

func TestHeadRelationshipValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadRelationshipBuilder(pn)
	assert.Contains(o.opts.validate().Error(), StrMissingRelationshipID)
}
