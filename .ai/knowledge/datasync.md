# DataSync

Conventions for the DataSync data-plane API. Confirm details against current code. Per-endpoint godoc already describes each builder — follow peers in `datasync_*.go` rather than inventing a new shape.

When a ticket changes a request or response and this note still describes the old shape, read that operation in `pubnub/pn-objects-v4` `docs/v4-data.yaml`. Public REST docs and the docs-repo snapshot (`datasync_local`; its SOURCE.md records the copied commit) lag that file.

Shared endpoint, error, and test rules still apply: [endpoints.md](endpoints.md), [errors.md](errors.md), [testing.md](testing.md).

## Surface

Callers use `pn.DataSync` (`DataSyncService` in `datasync.go`), not methods on `*PubNub`. Five families — Entity, Relationship, User, Channel, Membership — each with a `WithContext` twin.

Verbs: Create, Get, Head, Get-all, Set (PUT), Update (PATCH), Remove.

Paths, vendor content types, `entitiesDefaultLimit` (20, server range 1–100), and shared helpers live in `datasync_common.go`:

- `/v1/datasync/subkeys/%s/{entities|relationships|users|channels|memberships}`
- `conflictingDataSyncFilters`
- `marshalDataSyncSetBody`
- `PNJSONPatchOperation.MarshalJSON`

## Names that must stay split

- The public method is `Remove*`. The file and unexported builder are `delete*` (`datasync_delete_entity.go`, `deleteEntityBuilder`).
- Entity and Relationship operation constants have no `DataSync` infix: `PNCreateEntityOperation`, `PNCreateRelationshipOperation`, and their Get / Set / Update / Remove siblings. User, Channel, and Membership constants do: `PNCreateDataSyncUserOperation`, `PNCreateDataSyncChannelOperation`, `PNCreateDataSyncMembershipOperation`, and siblings. Do not rename or reorder either group. New operations still need the iota constant, `OperationType.String()`, and a telemetry case in `telemetry_manager.go`.
- `PNUser` and its response envelopes alias `PNEntity`. `PNDataSyncChannel` also aliases `PNEntity`, so it does not collide with the Objects `PNChannel` type. `PNDataSyncMembership` is its own struct (`channelId`, `userId`). Relationship resources use `entityAId` / `entityBId`.

## Set, update, and concurrency

Set is a full replacement of the mutable fields. Without a conditional header, the server creates a missing record (201) or replaces a live one (200). A nonempty `If-Match`, including `*`, stays replacement-only. `IfNoneMatchETag("*")` makes the PUT creation-only.

On entity, user, and channel PUT, `entityClass` and `entityClassLevel` are sent only when `EntityClass` or `EntityClassLevel` is non-empty. Omitting them makes no class assertion. A missing generic entity is created only when `entityClass` is present. A missing user or channel with neither field is created as Global User or Global Channel. On replacement, a supplied class or level must match the stored identity; a mismatch is rejected with HTTP 400.

Create and Set for entities, users, and channels accept an optional `EntityTtlSec` setter, sent as `entityTtlSec`. The setter uses a private `setEntityTtlSec` flag so an unset TTL is omitted and an explicit `0` is serialized. Valid values are `0` through `315569260`; other values fail validation with `StrInvalidEntityTtlSec`. The override applies only when the request creates the record. A valid value on PUT replacement is ignored and the original `ExpiresAt` is kept. PATCH builders do not expose TTL. Responses continue to return `ExpiresAt`, not the request TTL.

Relationship PUT sends `relationshipClass`, `entityAId`, and `entityBId` only when those setters are non-empty. All three are required to create a missing relationship. There is no class level. Membership PUT sends `channelId` and `userId` only when those setters are non-empty. Both are required to create a missing membership, and the class is always Global Membership. On replacement, a supplied relationship class, participant, channel, or user must match the stored identity; a mismatch is rejected with HTTP 400. Omitting an identity field makes no assertion.

`marshalDataSyncSetBody` omits `payload` when `Payload` was never called or was passed `nil` (the server resets it). An explicit empty map is sent as `{}`. Entity, user, and channel PUT use `marshalDataSyncEntitySetBody`. Relationship PUT uses `marshalDataSyncRelationshipSetBody`. Membership PUT uses `marshalDataSyncMembershipSetBody`. Each follows the same payload rule.

Update is RFC 6902 JSON Patch (`application/json-patch+json`). Builders expose `Operations` plus `Add`, `Remove`, `Replace`, `Move`, `Copy`, and `Test`. `PNJSONPatchOperation.MarshalJSON` always emits `value` for add, replace, and test, including JSON null.

Single-record Get, Head, Set, Update, and Remove send `If-Match` only when `IfMatchETag` was called (`setIfMatchETag`) and `If-None-Match` only when `IfNoneMatchETag` was called (`setIfNoneMatchETag`). Both headers can be set on the same request. Get and Head treat HTTP 304 as success and skip body parsing. Head uses the same item path as Get and returns an empty response. A membership Get or Head with a non-empty `include` query follows the server: that read does not return 304.

HTTP 200 and 201 are successful PUT outcomes. HTTP 412 stays `PNPreconditionFailedCategory` (`DS-0300`). HTTP 422 (`DS-0601`) stays a server error. The SDK does not retry DataSync requests, including failed preconditions.

## Lists

List calls require the class name. Class version is sent only when its setter was called (`setEntityClassVersion`), so an unset version is not written as `0`.

`FilterFast` (query `filter_fast`, strongly consistent, fewer conditions) and `Filter` (query `filter`, eventually consistent, richer expressions) cannot both be set. Validation uses `StrExclusiveDataSyncFilter`. `filter`, `filter_fast`, and `sort` are URL-encoded in `buildURL`.

Pagination is bidirectional. Pass `Meta.NextCursor` back as `Cursor` and stop when `HasNext` is false. Pass `Meta.PrevCursor` back as `Cursor` and stop when `HasPrev` is false. The cursor token carries the direction. `HasNext` is exact when paging forward and `HasPrev` is exact when paging back; the other flag is an estimate based on whether the request sent a cursor. The first page has an empty `PrevCursor` and `HasPrev` false. Missing previous-page fields decode to zero values.

`EntityClassLevel` disambiguates classes that share a name: `PNEntityClassLevelGlobal` (`"Global"`) or `PNEntityClassLevelSubKey` (`"SubKey"`).

DataSync validation strings live next to the others in `pubnub.go` (`StrMissingEntityClass`, `StrMissingEntityID`, `StrInvalidEntityClassVersion`, and the relationship, user, channel, and membership variants).

## Events

Events are not a REST endpoint. Subscribe message type 5 with `source: "data-sync"` and `version: "1.0"` is parsed by `createPNDataSyncEventResult` in `subscription_manager.go` and delivered on `Listener.DataSyncEvent` as `PNDataSyncEventResult`. Other versions are ignored. Create and update fill `Entity` (entity, user, and channel kinds), `Relationship`, or `Membership`. Delete fills `ID` and `DeletedAt` and leaves the resource nil. Relationship deletes also fill `EntityAID` / `EntityBID` and membership deletes fill `ChannelID` / `UserID`; a missing or non-string linked ID is logged at error level and left empty, and the event is still delivered.

Subscribe to the resource id. The admin projection arrives on the channel `__admin__` plus that id. Every subscribed channel shares one `DataSyncEvent` stream, so match on `Channel`.

## PAM

Grant encoding lives in `grant_common.go`.

- CRUD flags are `DataSyncPermissions` (`Get`, `Create`, `Update`, `Delete`) on `PNDataSyncTokenScopes` for entities, relationships, and memberships.
- Projections are `PNDataSyncProjections`. The implicit projection is `PNDataSyncDefaultProjection` (`"__default__"`), stored under token meta `pn-projections`. Users and channels encode as `datasync:users:{id}` and `datasync:channels:{id}`.
- DataSync User CRUD uses `Users()` / `UsersPattern()` (token users). `UUIDs()` / `UUIDsPattern()` grant App Context uuid permissions and do not authorize DataSync User. Channel CRUD uses channel permissions.

Live DataSync tests use `DS_PUBLISH_KEY` / `DS_SUBSCRIBE_KEY` / `DS_SECRET_KEY` and skip when any is unset. See [testing.md](testing.md).

The data plane rejects a token that contains a pattern outside a fixed set with `DS-0202` (`Unsupported grant pattern`). Allowed shapes are `.*`, `^literal$`, `^literal.*`, `^literal.*$`, `.*literal$`, and the `(?:a|b|c)` forms of those. Live tests therefore use anchored prefixes such as `^goe2e-.*$`, not `goe2e-.*` or `goe2e-*`.
