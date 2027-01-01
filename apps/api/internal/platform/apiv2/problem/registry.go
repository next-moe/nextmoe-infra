package problem

import (
	"net/http"
	"regexp"
	"strings"
)

const TypeURIPrefix = "https://developer.nextmoe.dev/problems/"

type Domain string

const (
	DomainPlatform   Domain = "platform"
	DomainCatalog    Domain = "catalog"
	DomainMe         Domain = "me"
	DomainModeration Domain = "moderation"
	DomainNews       Domain = "news"
	DomainStore      Domain = "store"
	DomainChat       Domain = "chat"
)

type Def struct {
	Code        string
	Domain      Domain
	Status      int
	Title       string
	Description string
}

type ReasonDef struct {
	Reason      string
	Title       string
	Description string
	Params      []string
}

const (
	CodeMalformedBody                = "MALFORMED_BODY"
	CodeInvalidParameter             = "INVALID_PARAMETER"
	CodeUnknownEnumValue             = "UNKNOWN_ENUM_VALUE"
	CodeMutuallyExclusiveParameters  = "MUTUALLY_EXCLUSIVE_PARAMETERS"
	CodeLimitTooLarge                = "LIMIT_TOO_LARGE"
	CodeTooManyIDs                   = "TOO_MANY_IDS"
	CodeInvalidCursor                = "INVALID_CURSOR"
	CodeUnknownInclude               = "UNKNOWN_INCLUDE"
	CodeUnknownField                 = "UNKNOWN_FIELD"
	CodeUnknownSort                  = "UNKNOWN_SORT"
	CodeUnknownFacet                 = "UNKNOWN_FACET"
	CodeMissingCredential            = "MISSING_CREDENTIAL"
	CodeInvalidCredential            = "INVALID_CREDENTIAL"
	CodeScopeRequired                = "SCOPE_REQUIRED"
	CodeNotFound                     = "NOT_FOUND"
	CodeMethodNotAllowed             = "METHOD_NOT_ALLOWED"
	CodeIdempotencyKeyReused         = "IDEMPOTENCY_KEY_REUSED"
	CodeIdempotencyRequestInProgress = "IDEMPOTENCY_REQUEST_IN_PROGRESS"
	CodeGone                         = "GONE"
	CodePreconditionFailed           = "PRECONDITION_FAILED"
	CodePayloadTooLarge              = "PAYLOAD_TOO_LARGE"
	CodeUnsupportedMediaType         = "UNSUPPORTED_MEDIA_TYPE"
	CodeValidationFailed             = "VALIDATION_FAILED"
	CodePreconditionRequired         = "PRECONDITION_REQUIRED"
	CodeRateLimited                  = "RATE_LIMITED"
	CodeQuotaExceeded                = "QUOTA_EXCEEDED"
	CodeInternalError                = "INTERNAL_ERROR"
	CodeServiceUnavailable           = "SERVICE_UNAVAILABLE"
	CodeEntityMerged                 = "ENTITY_MERGED"
	CodeEntityDeleted                = "ENTITY_DELETED"
	CodePlayRecordsPrivate           = "PLAY_RECORDS_PRIVATE"
	CodeFollowedCompaniesPrivate     = "FOLLOWED_COMPANIES_PRIVATE"
	CodeUserIdentityRequired         = "USER_IDENTITY_REQUIRED"
	CodeBrowsingHistoryNotShared     = "BROWSING_HISTORY_NOT_SHARED"
	CodeSaveTooLarge                 = "SAVE_TOO_LARGE"
	CodeSaveStorageFull              = "SAVE_STORAGE_FULL"
	CodeSaveTooManyUnsettled         = "SAVE_TOO_MANY_UNSETTLED"
	CodeSaveIsHead                   = "SAVE_IS_HEAD"
	CodeSaveUploadIncomplete         = "SAVE_UPLOAD_INCOMPLETE"
	CodeSaveUploadMismatch           = "SAVE_UPLOAD_MISMATCH"
	CodeSiteNotBound                 = "SITE_NOT_BOUND"
	CodeReleaseCreationDisabled      = "RELEASE_CREATION_DISABLED"
	CodeAlreadyExists                = "ALREADY_EXISTS"
	CodeDuplicateSuspects            = "DUPLICATE_SUSPECTS"
	CodeInvalidStateTransition       = "INVALID_STATE_TRANSITION"
	CodeClaimNotOwned                = "CLAIM_NOT_OWNED"
	CodePermissionRequired           = "PERMISSION_REQUIRED"
	CodeTenantMismatch               = "TENANT_MISMATCH"
	CodeDecisionAlreadyMade          = "DECISION_ALREADY_MADE"
	CodeRevertConflict               = "REVERT_CONFLICT"
	CodeSourceNotYours               = "SOURCE_NOT_YOURS"
	CodeSourceInactive               = "SOURCE_INACTIVE"
	CodeStoreQuotaExceeded           = "STORE_QUOTA_EXCEEDED"
	CodeStoreLinkUnavailable         = "STORE_LINK_UNAVAILABLE"
	CodeChatBlocked                  = "CHAT_BLOCKED"
	CodeChatNotAccepting             = "CHAT_NOT_ACCEPTING"
	CodeChatRequestLimit             = "CHAT_REQUEST_LIMIT"
	CodeChatEditWindowClosed         = "CHAT_EDIT_WINDOW_CLOSED"
	CodeChatNotPermitted             = "CHAT_NOT_PERMITTED"
	CodeChatGroupFull                = "CHAT_GROUP_FULL"
	CodeChatRestricted               = "CHAT_RESTRICTED"
	CodeChatBanned                   = "CHAT_BANNED"
	CodeChatSlowMode                 = "CHAT_SLOW_MODE"
	CodeChatGroupSuspended           = "CHAT_GROUP_SUSPENDED"
	CodeChatHandleTaken              = "CHAT_HANDLE_TAKEN"
)

const (
	ReasonRequired         = "REQUIRED"
	ReasonInvalidFormat    = "INVALID_FORMAT"
	ReasonOutOfRange       = "OUT_OF_RANGE"
	ReasonTooLong          = "TOO_LONG"
	ReasonTooShort         = "TOO_SHORT"
	ReasonTooManyItems     = "TOO_MANY_ITEMS"
	ReasonTooFewItems      = "TOO_FEW_ITEMS"
	ReasonDuplicateItem    = "DUPLICATE_ITEM"
	ReasonUnknownValue     = "UNKNOWN_VALUE"
	ReasonNotAllowedValue  = "NOT_ALLOWED_VALUE"
	ReasonUnknownReference = "UNKNOWN_REFERENCE"
	ReasonImmutable        = "IMMUTABLE"
	ReasonInconsistentWith = "INCONSISTENT_WITH"
	ReasonNotPermitted     = "NOT_PERMITTED"
)

const (
	ParamMaxLength = "max_length"
	ParamMinLength = "min_length"
	ParamMinimum   = "minimum"
	ParamMaximum   = "maximum"
	ParamMaxItems  = "max_items"
	ParamMinItems  = "min_items"
	ParamAllowed   = "allowed"
)

var Codes = []Def{
	{CodeMalformedBody, DomainPlatform, http.StatusBadRequest, "Malformed body", "Request body is not valid JSON, or is not a valid instance of the declared media type."},
	{CodeInvalidParameter, DomainPlatform, http.StatusBadRequest, "Invalid parameter", "A parameter is syntactically wrong: a boolean that is not true/false, an integer that is not an integer, a date that is not YYYY-MM-DD."},
	{CodeUnknownEnumValue, DomainPlatform, http.StatusBadRequest, "Unknown enum value", "A closed vocabulary received an unknown token at parse time."},
	{CodeMutuallyExclusiveParameters, DomainPlatform, http.StatusBadRequest, "Mutually exclusive parameters", "Two parameters that cannot appear together were both sent."},
	{CodeLimitTooLarge, DomainPlatform, http.StatusBadRequest, "Limit too large", "limit is greater than 100. The value is not clamped."},
	{CodeTooManyIDs, DomainPlatform, http.StatusBadRequest, "Too many ids", "ids= or refs= named more than 100 items."},
	{CodeInvalidCursor, DomainPlatform, http.StatusBadRequest, "Invalid cursor", "The cursor cannot be parsed or is no longer valid."},
	{CodeUnknownInclude, DomainPlatform, http.StatusBadRequest, "Unknown include", "include= received a token that is not in that collection's vocabulary."},
	{CodeUnknownField, DomainPlatform, http.StatusBadRequest, "Unknown field", "fields= received a top-level key that does not exist."},
	{CodeUnknownSort, DomainPlatform, http.StatusBadRequest, "Unknown sort", "sort= received a key this collection has not declared."},
	{CodeUnknownFacet, DomainPlatform, http.StatusBadRequest, "Unknown facet", "facets= received a name this collection does not support."},
	{CodeMissingCredential, DomainPlatform, http.StatusUnauthorized, "Missing credential", "The request has no Authorization header."},
	{CodeInvalidCredential, DomainPlatform, http.StatusUnauthorized, "Invalid credential", "A credential was sent but it is invalid, expired, or revoked."},
	{CodeScopeRequired, DomainPlatform, http.StatusForbidden, "Scope required", "The credential is valid but lacks the scope this operation needs."},
	{CodeNotFound, DomainPlatform, http.StatusNotFound, "Not found", "Nothing visible exists at this URL."},
	{CodeMethodNotAllowed, DomainPlatform, http.StatusMethodNotAllowed, "Method not allowed", "The path exists but this method does not."},
	{CodeIdempotencyKeyReused, DomainPlatform, http.StatusConflict, "Idempotency key reused", "The same Idempotency-Key was sent with a different request body."},
	{CodeIdempotencyRequestInProgress, DomainPlatform, http.StatusConflict, "Idempotency request in progress", "A request with the same Idempotency-Key is still being processed. Retry after it completes."},
	{CodeGone, DomainPlatform, http.StatusGone, "Gone", "This URL existed and has been permanently retired."},
	{CodePreconditionFailed, DomainPlatform, http.StatusPreconditionFailed, "Precondition failed", "If-Match did not match the current representation."},
	{CodePayloadTooLarge, DomainPlatform, http.StatusRequestEntityTooLarge, "Payload too large", "The request body is larger than this operation accepts. Retrying the same body cannot succeed."},
	{CodeUnsupportedMediaType, DomainPlatform, http.StatusUnsupportedMediaType, "Unsupported media type", "The request body media type is not supported."},
	{CodeValidationFailed, DomainPlatform, http.StatusUnprocessableEntity, "Validation failed", "The request is syntactically valid but semantically not. errors[] is present and non-empty."},
	{CodePreconditionRequired, DomainPlatform, http.StatusPreconditionRequired, "Precondition required", "This operation requires If-Match and none was sent."},
	{CodeRateLimited, DomainPlatform, http.StatusTooManyRequests, "Rate limited", "The short-window rate limit was exceeded. Retry-After is in seconds."},
	{CodeQuotaExceeded, DomainPlatform, http.StatusTooManyRequests, "Quota exceeded", "The daily quota is exhausted. Retry-After is until the next window."},
	{CodeInternalError, DomainPlatform, http.StatusInternalServerError, "Internal error", "A bug on our side, including the output of panic recovery."},
	{CodeServiceUnavailable, DomainPlatform, http.StatusServiceUnavailable, "Service unavailable", "A dependency is unavailable. The request may be retried."},
	{CodeEntityMerged, DomainCatalog, http.StatusNotFound, "Entity merged", "The entity was merged into another. object and current_id are present, and Link rel=canonical is sent."},
	{CodeEntityDeleted, DomainCatalog, http.StatusGone, "Entity deleted", "The entity was deleted through a reviewed deletion request. object, deleted_reason and deleted_at are present. A reviewer may restore it under the same id, so treat it as hidden, not as never having existed."},
	{CodePlayRecordsPrivate, DomainCatalog, http.StatusForbidden, "Play records private", "The account keeps its play states and playtimes private. Only the account itself may read them, through its own user token. Its ratings stay public on /v2/ratings."},
	{CodeFollowedCompaniesPrivate, DomainCatalog, http.StatusForbidden, "Followed companies private", "The account keeps the companies it follows private, which is the default. Only the account itself may read them, through its own user token; it can make them public on PATCH /v2/me/privacy. A company's follower_count stays public."},
	{CodeUserIdentityRequired, DomainMe, http.StatusForbidden, "User identity required", "An application key was used for an operation that needs a user token."},
	{CodeBrowsingHistoryNotShared, DomainMe, http.StatusForbidden, "Browsing history not shared", "scope=all asked for every app's browsing history, and the account keeps it per app. Only the account can change that, with browsing_history_sharing on PATCH /v2/me/privacy from a first-party app; this app still reads what it recorded itself with scope=app."},
	{CodeSaveTooLarge, DomainMe, http.StatusUnprocessableEntity, "Save too large", "One version of a save may hold at most 32 MiB. Nothing was stored."},
	{CodeSaveStorageFull, DomainMe, http.StatusConflict, "Save storage full", "The account's saves of all works together may hold at most 1 GiB, uploads in progress included. Nothing was stored and nothing is deleted to make room; the player has to delete saves."},
	{CodeSaveTooManyUnsettled, DomainMe, http.StatusConflict, "Too many unsettled saves", "The work already keeps 10 versions that may not be pruned, the head and unsettled ones. The player has to choose a head before another branch can be stored."},
	{CodeSaveIsHead, DomainMe, http.StatusConflict, "Save is the head", "The head cannot be deleted while the work has other versions. Choose another head first, or delete every save of the work."},
	{CodeSaveUploadIncomplete, DomainMe, http.StatusConflict, "Save upload incomplete", "The bytes of this version have not arrived. Send them to its upload_url and complete it again."},
	{CodeSaveUploadMismatch, DomainMe, http.StatusConflict, "Save upload mismatch", "The bytes that arrived are not size_bytes long. The version was discarded; start a new upload."},
	{CodeSiteNotBound, DomainMe, http.StatusForbidden, "Site not bound", "The client behind the token is not bound to a catalog site."},
	{CodeReleaseCreationDisabled, DomainMe, http.StatusForbidden, "Release creation disabled", "The proposal tried to create a release. This is a product constraint, not a defect."},
	{CodeAlreadyExists, DomainMe, http.StatusConflict, "Already exists", "The same subject already has a live record for this target."},
	{CodeDuplicateSuspects, DomainMe, http.StatusConflict, "Duplicate suspects", "The submitted name matches live entries (for a claim mint: works of the same medium); suspects[] names them. Nothing was written. Re-send with confirm_duplicates=true to go ahead — a minted work's pairs are still filed for reconciliation."},
	{CodeInvalidStateTransition, DomainMe, http.StatusConflict, "Invalid state transition", "The current state does not allow this transition. detail names the current state and the legal targets."},
	{CodeClaimNotOwned, DomainMe, http.StatusForbidden, "Claim not owned", "The claim has an owner and it is another user. Only the owner may publish, submit, or withdraw it; an unowned claim is adopted by its first claimant."},
	{CodePermissionRequired, DomainModeration, http.StatusForbidden, "Permission required", "The token lacks the permission this decision needs."},
	{CodeTenantMismatch, DomainModeration, http.StatusForbidden, "Tenant mismatch", "The target does not belong to the caller's catalog site."},
	{CodeDecisionAlreadyMade, DomainModeration, http.StatusConflict, "Decision already made", "This item has already been decided. detail names who decided and when."},
	{CodeRevertConflict, DomainModeration, http.StatusConflict, "Revert conflict", "An undo would put back fields that a later revision also changed. errors[] names each field. Nothing was written. Re-send with force=true to overwrite those later changes, or restore a whole revision instead."},
	{CodeSourceNotYours, DomainNews, http.StatusForbidden, "Source not yours", "The named news source is not bound to this user. A source that does not exist is not distinguished, so source names cannot be enumerated."},
	{CodeSourceInactive, DomainNews, http.StatusUnprocessableEntity, "Source inactive", "The news source is bound correctly but has been deactivated. detail names who to ask to restore it."},
	{CodeStoreQuotaExceeded, DomainStore, http.StatusForbidden, "Store quota exceeded", "The application has minted the maximum number of purchase links."},
	{CodeStoreLinkUnavailable, DomainStore, http.StatusBadGateway, "Store link unavailable", "The link shortener is unavailable; no link was issued — there is deliberately no fallback to a bare affiliate URL."},
	{CodeChatBlocked, DomainChat, http.StatusForbidden, "Blocked", "One of the two users has blocked the other, so no direct message can pass between them. Which side blocked is not said."},
	{CodeChatNotAccepting, DomainChat, http.StatusForbidden, "Not accepting messages", "The recipient's settings do not let the caller reach their inbox or send a message request, or the caller's account is too new to send requests. detail says which."},
	{CodeChatRequestLimit, DomainChat, http.StatusForbidden, "Message request limit", "The recipient has not accepted the conversation yet. Until they do, the caller may send at most 3 plain-text messages, with no links and no media."},
	{CodeChatEditWindowClosed, DomainChat, http.StatusConflict, "Edit window closed", "A message can be edited for 48 hours after it was sent."},
	{CodeChatNotPermitted, DomainChat, http.StatusForbidden, "Not permitted", "The caller's place in the conversation does not allow this: deleting someone else's message for everyone, editing someone else's message, or doing in a group what its settings or the caller's role do not allow. detail says which."},
	{CodeChatGroupFull, DomainChat, http.StatusConflict, "Group full", "The group already has 10,000 members, so nobody can join until someone leaves."},
	{CodeChatRestricted, DomainChat, http.StatusForbidden, "Restricted in this group", "An administrator has stopped the caller from sending in this group. me.restricted_until says until when."},
	{CodeChatBanned, DomainChat, http.StatusForbidden, "Banned from this group", "The caller is banned from this group and cannot join it by any route until the ban ends or is lifted."},
	{CodeChatSlowMode, DomainChat, http.StatusTooManyRequests, "Slow mode", "The group limits how often a member may send. Retry-After says how many seconds to wait."},
	{CodeChatGroupSuspended, DomainChat, http.StatusForbidden, "Group suspended", "The platform has suspended this group: members can read it and leave it, and nothing else."},
	{CodeChatHandleTaken, DomainChat, http.StatusConflict, "Group address taken", "Another group has this address, or it is kept for the sites themselves. Choose another one."},
}

var Reasons = []ReasonDef{
	{ReasonRequired, "Required", "A required field is missing or null.", nil},
	{ReasonInvalidFormat, "Invalid format", "The value does not match the expected format (date, URI, hash, id string).", nil},
	{ReasonOutOfRange, "Out of range", "A numeric value is out of range, including a date outside the allowed interval.", []string{ParamMinimum, ParamMaximum}},
	{ReasonTooLong, "Too long", "A string is longer than its maxLength.", []string{ParamMaxLength}},
	{ReasonTooShort, "Too short", "A string is shorter than its minLength.", []string{ParamMinLength}},
	{ReasonTooManyItems, "Too many items", "An array exceeds its item limit.", []string{ParamMaxItems}},
	{ReasonTooFewItems, "Too few items", "The array has fewer items than its minimum.", []string{ParamMinItems}},
	{ReasonDuplicateItem, "Duplicate item", "An array that must be unique contains a duplicate.", nil},
	{ReasonUnknownValue, "Unknown value", "The value is not in this field's closed vocabulary.", []string{ParamAllowed}},
	{ReasonNotAllowedValue, "Not allowed value", "The value is in the vocabulary but is not accepted in this context.", nil},
	{ReasonUnknownReference, "Unknown reference", "The value refers to an entity that is not visible. Absence, merge, and visibility filtering are not distinguished.", nil},
	{ReasonImmutable, "Immutable", "This field cannot be changed in the current state.", nil},
	{ReasonInconsistentWith, "Inconsistent with", "The value contradicts another field. detail names that field's pointer.", nil},
	{ReasonNotPermitted, "Not permitted", "The caller is not allowed to act on this position. Unlike IMMUTABLE this is about the actor, not the field's state.", nil},
}

var (
	codeByName   = indexCodes()
	reasonByName = indexReasons()
	NamePattern  = regexp.MustCompile(`^[A-Z][A-Z0-9_]*[A-Z0-9]$`)
)

func indexCodes() map[string]Def {
	m := make(map[string]Def, len(Codes))
	for _, d := range Codes {
		m[d.Code] = d
	}
	return m
}

func indexReasons() map[string]ReasonDef {
	m := make(map[string]ReasonDef, len(Reasons))
	for _, d := range Reasons {
		m[d.Reason] = d
	}
	return m
}

func Lookup(code string) (Def, bool) {
	d, ok := codeByName[code]
	return d, ok
}

func LookupReason(reason string) (ReasonDef, bool) {
	d, ok := reasonByName[reason]
	return d, ok
}

func (d Def) TypeURI() string {
	return TypeURIPrefix + string(d.Domain) + "/" + Kebab(d.Code)
}

func Kebab(code string) string {
	return strings.ToLower(strings.ReplaceAll(code, "_", "-"))
}

func CodeFromKebab(kebab string) string {
	return strings.ToUpper(strings.ReplaceAll(kebab, "-", "_"))
}

func StatusToCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return CodeInvalidParameter
	case http.StatusUnauthorized:
		return CodeMissingCredential
	case http.StatusForbidden:
		return CodeScopeRequired
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusMethodNotAllowed:
		return CodeMethodNotAllowed
	case http.StatusConflict:
		return CodeAlreadyExists
	case http.StatusGone:
		return CodeGone
	case http.StatusPreconditionFailed:
		return CodePreconditionFailed
	case http.StatusRequestEntityTooLarge:
		return CodePayloadTooLarge
	case http.StatusUnsupportedMediaType:
		return CodeUnsupportedMediaType
	case http.StatusUnprocessableEntity:
		return CodeValidationFailed
	case http.StatusPreconditionRequired:
		return CodePreconditionRequired
	case http.StatusTooManyRequests:
		return CodeRateLimited
	case http.StatusServiceUnavailable:
		return CodeServiceUnavailable
	default:
		return CodeInternalError
	}
}
