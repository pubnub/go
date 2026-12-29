package pubnub

import (
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestHeadUserBuildPathHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadUserBuilder(pn).ID("alice").IfNoneMatchETag("1")

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/users/alice", pn.Config.SubscribeKey),
		path, []int{})

	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("1", headers["If-None-Match"])
}

func TestHeadUserHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newHeadUserBuilder(pn)
	assert.Equal("HEAD", o.opts.httpMethod())
	assert.Equal(PNHeadDataSyncUserOperation, o.opts.operationType())
	assert.Equal("Head DataSync User", o.opts.operationType().String())
}

func TestHeadUserValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadUserBuilder(pn)
	assert.Contains(o.opts.validate().Error(), StrMissingUserID)
}
