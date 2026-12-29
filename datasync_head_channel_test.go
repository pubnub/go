package pubnub

import (
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestHeadChannelBuildPathHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadChannelBuilder(pn).ID("general").IfNoneMatchETag("1")

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/channels/general", pn.Config.SubscribeKey),
		path, []int{})

	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("1", headers["If-None-Match"])
}

func TestHeadChannelHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newHeadChannelBuilder(pn)
	assert.Equal("HEAD", o.opts.httpMethod())
	assert.Equal(PNHeadDataSyncChannelOperation, o.opts.operationType())
	assert.Equal("Head DataSync Channel", o.opts.operationType().String())
}

func TestHeadChannelValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadChannelBuilder(pn)
	assert.Contains(o.opts.validate().Error(), StrMissingChannelID)
}
