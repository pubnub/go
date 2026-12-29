package pubnub

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDataSyncPaginationMetaDeserialization(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	t.Run("FirstPage", func(t *testing.T) {
		jsonBytes := []byte(`{"data":[],"meta":{"has_next":true,"next_cursor":"TjIw","has_prev":false,"prev_cursor":null,"limit":20}}`)
		r, _, err := newPNEntitiesResponse(jsonBytes, newGetEntitiesOpts(pn, pn.ctx), StatusResponse{})
		assert.Nil(err)
		assert.NotNil(r.Meta)
		assert.True(r.Meta.HasNext)
		assert.Equal("TjIw", r.Meta.NextCursor)
		assert.False(r.Meta.HasPrev)
		assert.Equal("", r.Meta.PrevCursor)
	})

	t.Run("MissingPreviousPageFields", func(t *testing.T) {
		jsonBytes := []byte(`{"data":[],"meta":{"has_next":true,"next_cursor":"TjIw","limit":20}}`)
		r, _, err := newPNEntitiesResponse(jsonBytes, newGetEntitiesOpts(pn, pn.ctx), StatusResponse{})
		assert.Nil(err)
		assert.NotNil(r.Meta)
		assert.True(r.Meta.HasNext)
		assert.Equal("TjIw", r.Meta.NextCursor)
		assert.False(r.Meta.HasPrev)
		assert.Equal("", r.Meta.PrevCursor)
		assert.Equal(20, r.Meta.Limit)
	})

	t.Run("NilMeta", func(t *testing.T) {
		jsonBytes := []byte(`{"data":[]}`)
		r, _, err := newPNEntitiesResponse(jsonBytes, newGetEntitiesOpts(pn, pn.ctx), StatusResponse{})
		assert.Nil(err)
		assert.Nil(r.Meta)
	})

	t.Run("UsersNilMeta", func(t *testing.T) {
		jsonBytes := []byte(`{"data":[]}`)
		r, _, err := newPNUsersResponse(jsonBytes, newGetUsersOpts(pn, pn.ctx), StatusResponse{})
		assert.Nil(err)
		assert.Nil(r.Meta)
	})

	t.Run("ChannelsNilMeta", func(t *testing.T) {
		jsonBytes := []byte(`{"data":[]}`)
		r, _, err := newPNDataSyncChannelsResponse(jsonBytes, newGetChannelsOpts(pn, pn.ctx), StatusResponse{})
		assert.Nil(err)
		assert.Nil(r.Meta)
	})

	t.Run("MembershipsNilMeta", func(t *testing.T) {
		jsonBytes := []byte(`{"data":[]}`)
		r, _, err := newPNDataSyncMembershipsResponse(jsonBytes, newGetMembershipsOpts(pn, pn.ctx), StatusResponse{})
		assert.Nil(err)
		assert.Nil(r.Meta)
	})

	t.Run("RelationshipsNilMeta", func(t *testing.T) {
		jsonBytes := []byte(`{"data":[]}`)
		r, _, err := newPNRelationshipsResponse(jsonBytes, newGetRelationshipsOpts(pn, pn.ctx), StatusResponse{})
		assert.Nil(err)
		assert.Nil(r.Meta)
	})
}

func TestDataSyncPrevCursorQueryParam(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())

	entitiesQuery, err := newGetEntitiesBuilder(pn).EntityClass("vehicle").Cursor("UjEw").opts.buildQuery()
	assert.Nil(err)
	assert.Equal("UjEw", entitiesQuery.Get("cursor"))

	usersQuery, err := newGetUsersBuilder(pn).Cursor("UjEw").opts.buildQuery()
	assert.Nil(err)
	assert.Equal("UjEw", usersQuery.Get("cursor"))

	channelsQuery, err := newGetChannelsBuilder(pn).Cursor("UjEw").opts.buildQuery()
	assert.Nil(err)
	assert.Equal("UjEw", channelsQuery.Get("cursor"))

	membershipsQuery, err := newGetMembershipsBuilder(pn).Cursor("UjEw").opts.buildQuery()
	assert.Nil(err)
	assert.Equal("UjEw", membershipsQuery.Get("cursor"))

	relationshipsQuery, err := newGetRelationshipsBuilder(pn).RelationshipClass("ProductOwner").Cursor("UjEw").opts.buildQuery()
	assert.Nil(err)
	assert.Equal("UjEw", relationshipsQuery.Get("cursor"))
}
