package pubnub

import "encoding/json"

// This file holds the shared types and constants used by the DataSync
// data-plane API (Entities, Relationships, Users, Channels and Memberships).
// System fields live at the top level of each resource while application-defined
// fields live under Payload.

const (
	// entitiesPath is the collection path used for list (GET) and create (POST).
	entitiesPath = "/v1/datasync/subkeys/%s/entities"
	// entitiesIDPath is the item path used for read/set/update/delete.
	entitiesIDPath = "/v1/datasync/subkeys/%s/entities/%s"

	// relationshipsPath is the collection path used for list (GET) and create (POST).
	relationshipsPath = "/v1/datasync/subkeys/%s/relationships"
	// relationshipsIDPath is the item path used for read/set/update/delete.
	relationshipsIDPath = "/v1/datasync/subkeys/%s/relationships/%s"

	// usersPath is the collection path used for list (GET) and create (POST).
	usersPath = "/v1/datasync/subkeys/%s/users"
	// usersIDPath is the item path used for read/set/update/delete.
	usersIDPath = "/v1/datasync/subkeys/%s/users/%s"

	// channelsPath is the collection path used for list (GET) and create (POST).
	channelsPath = "/v1/datasync/subkeys/%s/channels"
	// channelsIDPath is the item path used for read/set/update/delete.
	channelsIDPath = "/v1/datasync/subkeys/%s/channels/%s"

	// membershipsPath is the collection path used for list (GET) and create (POST).
	membershipsPath = "/v1/datasync/subkeys/%s/memberships"
	// membershipsIDPath is the item path used for read/set/update/delete.
	membershipsIDPath = "/v1/datasync/subkeys/%s/memberships/%s"

	// entityContentType is the media type sent on create (POST) and full
	// replacement (PUT) entity requests.
	entityContentType = "application/vnd.pubnub.objects.entity+json;version=1"
	// relationshipContentType is the media type sent on create (POST) and full
	// replacement (PUT) relationship requests.
	relationshipContentType = "application/vnd.pubnub.objects.relationship+json;version=1"
	// userContentType is the media type sent on create (POST) and full
	// replacement (PUT) user requests.
	userContentType = "application/vnd.pubnub.objects.user+json;version=1"
	// channelContentType is the media type sent on create (POST) and full
	// replacement (PUT) channel requests.
	channelContentType = "application/vnd.pubnub.objects.channel+json;version=1"
	// membershipContentType is the media type sent on create (POST) and full
	// replacement (PUT) membership requests.
	membershipContentType = "application/vnd.pubnub.objects.membership+json;version=1"
	// entityPatchContentType is the media type sent on JSON Patch (PATCH) requests
	// for entities, relationships, users, channels and memberships.
	entityPatchContentType = "application/json-patch+json"

	// entitiesDefaultLimit is the default page size for list requests when the
	// caller does not specify one. Valid server range is 1-100. Shared by
	// Entities, Relationships, Users, Channels and Memberships list endpoints.
	entitiesDefaultLimit = 20

	// dataSyncMaxEntityTtlSec is the inclusive upper bound for a creation-time
	// entity TTL override, in seconds (approximately 10 years).
	dataSyncMaxEntityTtlSec = 315569260
)

func invalidDataSyncEntityTtlSec(set bool, ttl int) bool {
	return set && (ttl < 0 || ttl > dataSyncMaxEntityTtlSec)
}

func dataSyncEntityTtlSecField(set bool, ttl int) *int {
	if !set {
		return nil
	}
	value := ttl
	return &value
}

func conflictingDataSyncFilters(filterFast, filter string) bool {
	return filterFast != "" && filter != ""
}

// applyDataSyncConditionalHeaders writes If-Match and If-None-Match when the
// corresponding setter was called. Both headers can be present on one request.
func applyDataSyncConditionalHeaders(headers map[string]string, ifMatch string, setIfMatch bool, ifNoneMatch string, setIfNoneMatch bool) {
	if setIfMatch {
		headers["If-Match"] = ifMatch
	}
	if setIfNoneMatch {
		headers["If-None-Match"] = ifNoneMatch
	}
}

func dataSyncNotModified(status StatusResponse) bool {
	return status.StatusCode == 304
}

// marshalDataSyncSetBody encodes a Set (PUT) envelope. Payload is omitted when
// the setter was never called or was called with nil (REST PUT resets omitted
// writable fields to their default). An explicit empty map is sent as {}.
func marshalDataSyncSetBody(versionField string, version int, status string, payload map[string]interface{}, setPayload bool) ([]byte, error) {
	return marshalDataSyncSetDocument(versionField, version, nil, status, payload, setPayload)
}

// marshalDataSyncEntitySetBody encodes a Set (PUT) envelope for an entity, user,
// or channel. entityClass and entityClassLevel are omitted when empty so a
// replace makes no class assertion. entityTtlSec is omitted unless the setter
// was called, so an explicit 0 is sent. Payload follows marshalDataSyncSetBody.
func marshalDataSyncEntitySetBody(version int, entityClass string, entityClassLevel PNEntityClassLevel, status string, payload map[string]interface{}, setPayload bool, entityTtlSec int, setEntityTtlSec bool) ([]byte, error) {
	fields := map[string]interface{}{}
	if entityClass != "" {
		fields["entityClass"] = entityClass
	}
	if entityClassLevel != "" {
		fields["entityClassLevel"] = entityClassLevel
	}
	if setEntityTtlSec {
		fields["entityTtlSec"] = entityTtlSec
	}
	return marshalDataSyncSetDocument("entityClassVersion", version, fields, status, payload, setPayload)
}

// marshalDataSyncRelationshipSetBody encodes a Set (PUT) envelope for a
// relationship. relationshipClass, entityAId, and entityBId are omitted when
// empty so a replace makes no identity assertion. Payload follows
// marshalDataSyncSetBody.
func marshalDataSyncRelationshipSetBody(version int, relationshipClass, entityAID, entityBID, status string, payload map[string]interface{}, setPayload bool) ([]byte, error) {
	fields := map[string]interface{}{}
	if relationshipClass != "" {
		fields["relationshipClass"] = relationshipClass
	}
	if entityAID != "" {
		fields["entityAId"] = entityAID
	}
	if entityBID != "" {
		fields["entityBId"] = entityBID
	}
	return marshalDataSyncSetDocument("relationshipClassVersion", version, fields, status, payload, setPayload)
}

// marshalDataSyncMembershipSetBody encodes a Set (PUT) envelope for a
// membership. channelId and userId are omitted when empty so a replace makes
// no participant assertion. The class is always Global Membership. Payload
// follows marshalDataSyncSetBody.
func marshalDataSyncMembershipSetBody(version int, channelID, userID, status string, payload map[string]interface{}, setPayload bool) ([]byte, error) {
	fields := map[string]interface{}{}
	if channelID != "" {
		fields["channelId"] = channelID
	}
	if userID != "" {
		fields["userId"] = userID
	}
	return marshalDataSyncSetDocument("relationshipClassVersion", version, fields, status, payload, setPayload)
}

func marshalDataSyncSetDocument(versionField string, version int, fields map[string]interface{}, status string, payload map[string]interface{}, setPayload bool) ([]byte, error) {
	data := map[string]interface{}{
		versionField: version,
	}
	for key, value := range fields {
		data[key] = value
	}
	if status != "" {
		data["status"] = status
	}
	if setPayload && payload != nil {
		data["payload"] = payload
	}
	return json.Marshal(map[string]interface{}{"data": data})
}

// PNEntity is the generic entity resource returned by the Entities API.
// System fields are top-level; application-defined fields live under Payload.
type PNEntity struct {
	ID                    string                 `json:"id"`
	Status                string                 `json:"status,omitempty"`
	EntityClass           string                 `json:"entityClass"`
	EntityClassVersion    int                    `json:"entityClassVersion"`
	EntityClassLevel      PNEntityClassLevel     `json:"entityClassLevel,omitempty"`
	EntityClassExtendsRef string                 `json:"entityClassExtendsRef,omitempty"`
	Payload               map[string]interface{} `json:"payload,omitempty"`
	CreatedAt             string                 `json:"createdAt,omitempty"`
	UpdatedAt             string                 `json:"updatedAt,omitempty"`
	ETag                  string                 `json:"eTag,omitempty"`
	ExpiresAt             string                 `json:"expiresAt,omitempty"`
}

// PNEntityPaginationMeta carries the cursor-based pagination metadata returned
// by list responses. Pass NextCursor back as Cursor to fetch the next page and
// stop when HasNext is false. Pass PrevCursor back as Cursor to fetch the
// previous page and stop when HasPrev is false. The cursor token carries the
// direction, so both values use the same Cursor setter.
//
// HasNext is exact when the page was fetched forward, and HasPrev is exact when
// the page was fetched backward. The other flag is an estimate based on whether
// the request sent a cursor, and can be true even when no more results exist in
// that direction.
//
// The first page has an empty PrevCursor and HasPrev false. A missing
// previous-page field decodes to its zero value. NextCursor and PrevCursor are
// empty when the server returns null.
type PNEntityPaginationMeta struct {
	NextCursor string `json:"next_cursor,omitempty"`
	HasNext    bool   `json:"has_next"`
	PrevCursor string `json:"prev_cursor,omitempty"`
	HasPrev    bool   `json:"has_prev"`
	Limit      int    `json:"limit,omitempty"`
}

// PNEntityPaginationLinks carries the HATEOAS navigation links returned by list
// responses.
type PNEntityPaginationLinks struct {
	Self string `json:"self,omitempty"`
	Next string `json:"next,omitempty"`
}

// PNEntityResponse is the envelope returned by single-entity operations
// (create, get, set, update).
type PNEntityResponse struct {
	Status int      `json:"status,omitempty"`
	Data   PNEntity `json:"data"`
}

// PNEntitiesResponse is the envelope returned by the list (GetEntities) operation.
type PNEntitiesResponse struct {
	Status int                      `json:"status,omitempty"`
	Data   []PNEntity               `json:"data"`
	Meta   *PNEntityPaginationMeta  `json:"meta,omitempty"`
	Links  *PNEntityPaginationLinks `json:"links,omitempty"`
}

// PNJSONPatchOperation is a single RFC 6902 JSON Patch operation applied by
// UpdateEntity / UpdateRelationship. Value is required for "add", "replace" and
// "test"; From is required for "move" and "copy".
type PNJSONPatchOperation struct {
	Op    string      `json:"op"`
	Path  string      `json:"path"`
	Value interface{} `json:"value,omitempty"`
	From  string      `json:"from,omitempty"`
}

// MarshalJSON implements RFC 6902 encoding. add/replace/test always emit
// "value", including JSON null. remove/move/copy omit "value". from is emitted
// only when set (move/copy).
func (op PNJSONPatchOperation) MarshalJSON() ([]byte, error) {
	m := map[string]interface{}{
		"op":   op.Op,
		"path": op.Path,
	}
	switch op.Op {
	case "add", "replace", "test":
		m["value"] = op.Value
	}
	if op.From != "" {
		m["from"] = op.From
	}
	return json.Marshal(m)
}

// PNRelationship is the generic relationship resource returned by the
// Relationships API. It links two entities (A and B). System fields and the
// linked entity IDs are top-level; application-defined fields live under Payload.
type PNRelationship struct {
	ID                       string                 `json:"id"`
	EntityAID                string                 `json:"entityAId"`
	EntityBID                string                 `json:"entityBId"`
	Status                   string                 `json:"status,omitempty"`
	RelationshipClass        string                 `json:"relationshipClass"`
	RelationshipClassVersion int                    `json:"relationshipClassVersion"`
	Payload                  map[string]interface{} `json:"payload,omitempty"`
	CreatedAt                string                 `json:"createdAt,omitempty"`
	UpdatedAt                string                 `json:"updatedAt,omitempty"`
	ETag                     string                 `json:"eTag,omitempty"`
	ExpiresAt                string                 `json:"expiresAt,omitempty"`
}

// PNRelationshipResponse is the envelope returned by single-relationship
// operations (create, get, set, update).
type PNRelationshipResponse struct {
	Status int            `json:"status,omitempty"`
	Data   PNRelationship `json:"data"`
}

// PNRelationshipsResponse is the envelope returned by the list
// (GetRelationships) operation.
type PNRelationshipsResponse struct {
	Status int                      `json:"status,omitempty"`
	Data   []PNRelationship         `json:"data"`
	Meta   *PNEntityPaginationMeta  `json:"meta,omitempty"`
	Links  *PNEntityPaginationLinks `json:"links,omitempty"`
}

// PNUser is a DataSync user resource — a specialized Entity of the User class
// (or a subclass). System fields are top-level; profile fields live under Payload.
type PNUser = PNEntity

// PNUserResponse is the envelope returned by single-user operations
// (create, get, set, update).
type PNUserResponse = PNEntityResponse

// PNUsersResponse is the envelope returned by the list (GetUsers) operation.
type PNUsersResponse = PNEntitiesResponse

// PNDataSyncChannel is a DataSync channel resource — a specialized Entity of the
// Channel class (or a subclass). System fields are top-level; custom fields live
// under Payload. Named to avoid colliding with the Objects API PNChannel type.
type PNDataSyncChannel = PNEntity

// PNDataSyncChannelResponse is the envelope returned by single-channel operations
// (create, get, set, update).
type PNDataSyncChannelResponse = PNEntityResponse

// PNDataSyncChannelsResponse is the envelope returned by the list (GetChannels) operation.
type PNDataSyncChannelsResponse = PNEntitiesResponse

// PNDataSyncMembership is a DataSync membership resource — a specialized
// Relationship of class Membership linking a channel to a user. Named to avoid
// colliding with the Objects API PNMemberships type. Uses friendly channelId /
// userId fields rather than entityAId / entityBId.
type PNDataSyncMembership struct {
	ID                       string                 `json:"id"`
	ChannelID                string                 `json:"channelId"`
	UserID                   string                 `json:"userId"`
	Status                   string                 `json:"status,omitempty"`
	RelationshipClass        string                 `json:"relationshipClass"`
	RelationshipClassVersion int                    `json:"relationshipClassVersion"`
	Payload                  map[string]interface{} `json:"payload,omitempty"`
	CreatedAt                string                 `json:"createdAt,omitempty"`
	UpdatedAt                string                 `json:"updatedAt,omitempty"`
	ETag                     string                 `json:"eTag,omitempty"`
	ExpiresAt                string                 `json:"expiresAt,omitempty"`
}

// PNDataSyncMembershipResponse is the envelope returned by single-membership
// operations (create, get, set, update).
type PNDataSyncMembershipResponse struct {
	Status int                  `json:"status,omitempty"`
	Data   PNDataSyncMembership `json:"data"`
}

// PNDataSyncMembershipsResponse is the envelope returned by the list
// (GetMemberships) operation.
type PNDataSyncMembershipsResponse struct {
	Status int                      `json:"status,omitempty"`
	Data   []PNDataSyncMembership   `json:"data"`
	Meta   *PNEntityPaginationMeta  `json:"meta,omitempty"`
	Links  *PNEntityPaginationLinks `json:"links,omitempty"`
}
