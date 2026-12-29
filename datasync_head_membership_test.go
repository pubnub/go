package pubnub

import (
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestHeadMembershipBuildPathQueryHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadMembershipBuilder(pn).ID("m-123").IfNoneMatchETag("1").QueryParam(map[string]string{"include": "channel,user"})

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/memberships/m-123", pn.Config.SubscribeKey),
		path, []int{})

	query, err := o.opts.buildQuery()
	assert.Nil(err)
	assert.Equal("channel%2Cuser", query.Get("include"))

	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("1", headers["If-None-Match"])
}

func TestHeadMembershipHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newHeadMembershipBuilder(pn)
	assert.Equal("HEAD", o.opts.httpMethod())
	assert.Equal(PNHeadDataSyncMembershipOperation, o.opts.operationType())
	assert.Equal("Head DataSync Membership", o.opts.operationType().String())
}

func TestHeadMembershipValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newHeadMembershipBuilder(pn)
	assert.Contains(o.opts.validate().Error(), StrMissingMembershipID)
}
