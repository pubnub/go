package pubnub

import (
	"encoding/json"
	"fmt"
	"testing"

	h "github.com/pubnub/go/v10/tests/helpers"
	"github.com/stretchr/testify/assert"
)

func TestSetMembershipBuildPathQueryBody(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetMembershipBuilder(pn).
		ID("m-123").
		RelationshipClassVersion(1).
		Status("active").
		Payload(map[string]interface{}{"role": "admin"}).
		IfMatchETag("1").
		QueryParam(map[string]string{"q1": "v1"})

	path, err := o.opts.buildPath()
	assert.Nil(err)
	h.AssertPathsEqual(t,
		fmt.Sprintf("/v1/datasync/subkeys/%s/memberships/m-123", pn.Config.SubscribeKey),
		path, []int{})

	query, err := o.opts.buildQuery()
	assert.Nil(err)
	assert.Equal("v1", query.Get("q1"))

	body, err := o.opts.buildBody()
	assert.Nil(err)

	var parsed setMembershipBody
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Equal(1, parsed.Data.RelationshipClassVersion)
	assert.Equal("active", parsed.Data.Status)
	assert.Equal("admin", parsed.Data.Payload["role"])
	assert.Empty(parsed.Data.ChannelID)
	assert.Empty(parsed.Data.UserID)
	assert.NotContains(string(body), `"channelId"`)
	assert.NotContains(string(body), `"userId"`)
}

func TestSetMembershipIdentity(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	channelOnly := newSetMembershipBuilder(pn).
		ID("m-123").
		ChannelID("general").
		RelationshipClassVersion(1)
	body, err := channelOnly.opts.buildBody()
	assert.Nil(err)
	assert.Contains(string(body), `"channelId":"general"`)
	assert.NotContains(string(body), `"userId"`)

	var parsed setMembershipBody
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Equal("general", parsed.Data.ChannelID)
	assert.Empty(parsed.Data.UserID)

	both := newSetMembershipBuilder(pn).
		ID("m-123").
		ChannelID("general").
		UserID("alice").
		RelationshipClassVersion(2)
	body, err = both.opts.buildBody()
	assert.Nil(err)
	assert.Nil(json.Unmarshal(body, &parsed))
	assert.Equal("general", parsed.Data.ChannelID)
	assert.Equal("alice", parsed.Data.UserID)
	assert.Equal(2, parsed.Data.RelationshipClassVersion)
	assert.NotContains(string(body), `"relationshipClass":`)
}

func TestSetMembershipHeaders(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetMembershipBuilder(pn).ID("m-123").RelationshipClassVersion(1).IfMatchETag("1")
	headers, err := o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal(membershipContentType, headers["Content-Type"])
	assert.Equal("1", headers["If-Match"])

	o.IfNoneMatchETag("*")
	headers, err = o.opts.buildHeaders()
	assert.Nil(err)
	assert.Equal("*", headers["If-None-Match"])
}

func TestSetMembershipHTTPMethodAndOperation(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	o := newSetMembershipBuilder(pn)
	assert.Equal("PUT", o.opts.httpMethod())
	assert.Equal(PNSetDataSyncMembershipOperation, o.opts.operationType())
}

func TestSetMembershipValidate(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	o := newSetMembershipBuilder(pn).RelationshipClassVersion(1)
	assert.Contains(o.opts.validate().Error(), StrMissingMembershipID)

	o2 := newSetMembershipBuilder(pn).ID("m-123").RelationshipClassVersion(0)
	assert.Contains(o2.opts.validate().Error(), StrInvalidRelationshipClassVersion)

	pn.Config.SubscribeKey = ""
	o3 := newSetMembershipBuilder(pn).ID("m-123").RelationshipClassVersion(1)
	assert.Contains(o3.opts.validate().Error(), StrMissingSubKey)
}

func TestSetMembershipExecuteValidationError(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	_, _, err := pn.DataSync.SetMembership().RelationshipClassVersion(1).Execute()
	assert.Contains(err.Error(), StrMissingMembershipID)
}
