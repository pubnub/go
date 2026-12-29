package pubnub

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

type dataSyncRoundTripFunc func(*http.Request) (*http.Response, error)

func (f dataSyncRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func dataSyncStubClient(status int, body string, inspect func(*http.Request)) *http.Client {
	return &http.Client{Transport: dataSyncRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if inspect != nil {
			inspect(req)
		}
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(bytes.NewBufferString(body)),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}
}

func TestGetEntityNotModifiedExecute(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(304, "", func(req *http.Request) {
		assert.Equal("GET", req.Method)
		assert.Equal("BfklQ...", req.Header.Get("If-None-Match"))
	}))

	res, status, err := pn.DataSync.GetEntity().ID("entity-abc").IfNoneMatchETag("BfklQ...").Execute()
	assert.Nil(err)
	assert.Equal(304, status.StatusCode)
	assert.NotNil(res)
	assert.Empty(res.Data.ID)
}

func TestHeadEntityExecuteNotModified(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(304, "", func(req *http.Request) {
		assert.Equal("HEAD", req.Method)
		assert.Equal("BfklQ...", req.Header.Get("If-None-Match"))
	}))

	res, status, err := pn.DataSync.HeadEntity().ID("entity-abc").IfNoneMatchETag("BfklQ...").Execute()
	assert.Nil(err)
	assert.Equal(304, status.StatusCode)
	assert.NotNil(res)
}

func TestHeadEntityExecuteOK(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(200, "", func(req *http.Request) {
		assert.Equal("HEAD", req.Method)
	}))

	res, status, err := pn.DataSync.HeadEntity().ID("entity-abc").Execute()
	assert.Nil(err)
	assert.Equal(200, status.StatusCode)
	assert.NotNil(res)
}

func TestSetEntityCreatedExecute(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(201, `{"status":201,"data":{"id":"entity-abc","entityClass":"vehicle","entityClassVersion":1,"eTag":"Cxyz1..."}}`, func(req *http.Request) {
		assert.Equal("PUT", req.Method)
		assert.Equal("*", req.Header.Get("If-None-Match"))
	}))

	res, status, err := pn.DataSync.SetEntity().
		ID("entity-abc").
		EntityClass("vehicle").
		EntityClassVersion(1).
		IfNoneMatchETag("*").
		Execute()
	assert.Nil(err)
	assert.Equal(201, status.StatusCode)
	assert.Equal("entity-abc", res.Data.ID)
}

func TestSetEntityReplaceOnlyPreconditionFailed(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(412, `{"errors":[{"errorCode":"DS-0300","message":"ETag mismatch"}]}`, func(req *http.Request) {
		assert.Equal("*", req.Header.Get("If-Match"))
	}))

	_, status, err := pn.DataSync.SetEntity().
		ID("entity-abc").
		EntityClassVersion(1).
		IfMatchETag("*").
		Execute()
	assert.NotNil(err)
	assert.Equal(412, status.StatusCode)
	assert.Equal(PNPreconditionFailedCategory, status.Category)
}

func TestUpdateEntityIdempotencyMisuse(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(422, `{"errors":[{"errorCode":"DS-0601","message":"Idempotency key misuse"}]}`, nil))

	_, status, err := pn.DataSync.UpdateEntity().
		ID("entity-abc").
		Replace("/status", "inactive").
		IfMatchETag("BfklQ...").
		IfNoneMatchETag("Cxyz1...").
		Execute()
	assert.NotNil(err)
	assert.Equal(422, status.StatusCode)
}

func TestGetRelationshipNotModifiedExecute(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(304, "", func(req *http.Request) {
		assert.Equal("GET", req.Method)
		assert.Equal("BfklQ...", req.Header.Get("If-None-Match"))
	}))

	res, status, err := pn.DataSync.GetRelationship().ID("r-123").IfNoneMatchETag("BfklQ...").Execute()
	assert.Nil(err)
	assert.Equal(304, status.StatusCode)
	assert.NotNil(res)
	assert.Empty(res.Data.ID)
}

func TestGetMembershipNotModifiedExecute(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(304, "", func(req *http.Request) {
		assert.Equal("GET", req.Method)
		assert.Equal("BfklQ...", req.Header.Get("If-None-Match"))
	}))

	res, status, err := pn.DataSync.GetMembership().ID("m-123").IfNoneMatchETag("BfklQ...").Execute()
	assert.Nil(err)
	assert.Equal(304, status.StatusCode)
	assert.NotNil(res)
	assert.Empty(res.Data.ID)
}

func TestGetMembershipIncludeDoesNotTreatAsNotModified(t *testing.T) {
	assert := assert.New(t)
	pn := NewPubNub(NewDemoConfig())
	pn.SetClient(dataSyncStubClient(200, `{"status":200,"data":{"id":"m-123","channelId":"general","userId":"alice","relationshipClass":"Membership","relationshipClassVersion":1,"eTag":"BfklQ..."}}`, func(req *http.Request) {
		assert.Contains(req.URL.RawQuery, "include=")
		assert.Equal("BfklQ...", req.Header.Get("If-None-Match"))
	}))

	res, status, err := pn.DataSync.GetMembership().
		ID("m-123").
		IfNoneMatchETag("BfklQ...").
		QueryParam(map[string]string{"include": "channel,user"}).
		Execute()
	assert.Nil(err)
	assert.Equal(200, status.StatusCode)
	assert.Equal("m-123", res.Data.ID)
}
