package pubnub

import (
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestGetMembershipBuildPathQuery(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newGetMembershipBuilder(pn).ID("m-123").QueryParam(map[string]string{"q1": "v1"})

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/memberships/m-123", pn.Config.SubscribeKey),
		path, []int{})

	query, err := o.opts.buildQuery()
	assert.Nil(err)
	assert.Equal("v1", query.Get("q1"))
}

func TestGetMembershipHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newGetMembershipBuilder(pn).ID("m-123").IfMatchETag("1").IfNoneMatchETag("2")
	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("1", headers["If-Match"])
	assert.Equal("2", headers["If-None-Match"])
}

func TestGetMembershipHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newGetMembershipBuilder(pn)
	assert.Equal("GET", o.opts.httpMethod())
	assert.Equal(PNGetDataSyncMembershipOperation, o.opts.operationType())
}

func TestGetMembershipValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newGetMembershipBuilder(pn)
	assert.Contains(o.opts.validate().Error(), StrMissingMembershipID)

	pn.Config.SubscribeKey = ""
	o2 := newGetMembershipBuilder(pn).ID("m-123")
	assert.Contains(o2.opts.validate().Error(), StrMissingSubKey)
}

func TestGetMembershipResponseParsingNotModified(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	r, status, err := newPNDataSyncMembershipResponse([]byte(""), StatusResponse{StatusCode: 304}, PNGetDataSyncMembershipOperation, pn)
	assert.Nil(err)
	assert.Equal(304, status.StatusCode)
	assert.NotNil(r)
	assert.Empty(r.Data.ID)
}

func TestGetMembershipExecuteValidationError(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	_, _, err := pn.DataSync.GetMembership().Execute()
	assert.Contains(err.Error(), StrMissingMembershipID)
}
