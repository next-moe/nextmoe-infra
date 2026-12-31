package handler

import (
	"context"
	"net/http"

	"api/internal/platform/apiv2/collect"
	"api/internal/platform/apiv2/repr"
	catsvc "api/internal/platform/catalog/service"

	"github.com/danielgtaylor/huma/v2"
)

type listSavesInput struct {
	CollectionInput
	WorkIDs string `query:"work_ids" maxLength:"4096" doc:"Comma-separated work ids, max 100. Batch read, no pagination. Works without saves come back in missing, and so does the id of a work that was merged into another."`
}
type listSavesOutput struct {
	Body repr.List[repr.Save]
}
type saveWorkInput struct {
	WorkID string `path:"work_id" minLength:"1" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog work id. The id of a merged work reaches the saves of the surviving one."`
}
type saveOutput struct {
	ETag string `header:"ETag" doc:"Opaque validator. Send it back as If-Match to choose a head."`
	Body repr.Save
}
type listSaveVersionsInput struct {
	WorkID string `path:"work_id" minLength:"1" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog work id. The id of a merged work reaches the saves of the surviving one."`
	CollectionInput
}
type listSaveVersionsOutput struct {
	Body repr.List[repr.SaveVersion]
}
type savePackBody struct {
	ResourceID string `json:"resource_id" minLength:"1" maxLength:"64" example:"9799" doc:"LetMoe resource id of the game pack the session ran. Must not be used as a discriminant."`
	BuildID    string `json:"build_id,omitempty" maxLength:"64" doc:"Merged build of that pack, when it was one. Must not be used as a discriminant."`
	PatchID    string `json:"patch_id,omitempty" maxLength:"64" doc:"moyu patch applied to it, when there was one. Must not be used as a discriminant."`
}
type startSaveInput struct {
	WorkID string `path:"work_id" minLength:"1" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog work id. The id of a merged work reaches the saves of the surviving one."`
	Body   struct {
		ParentID      string       `json:"parent_id,omitempty" pattern:"^[0-9]+$" maxLength:"20" example:"51240" doc:"The version this device played on from: the last one it downloaded or completed. Omit it for a first save. Never send the current head when the saves were not made from it."`
		SizeBytes     int64        `json:"size_bytes" minimum:"1" example:"482133" doc:"Exact size of the zip, at most 32 MiB; more is 422 SAVE_TOO_LARGE."`
		Blake3        string       `json:"blake3" pattern:"^[0-9a-f]{64}$" minLength:"64" maxLength:"64" example:"4f1c2a9be07d35f8a6c41e92b7d0583fc1ae64d9723b58e0f94ac7d1625e3b80" doc:"BLAKE3 of the zip, lowercase hex."`
		Fingerprint   string       `json:"fingerprint,omitempty" maxLength:"64" example:"9b2e07c4" doc:"Your own fingerprint of the files inside. The server stores it and does not interpret it. Must not be used as a discriminant."`
		FileCount     int          `json:"file_count" minimum:"1" maximum:"1000000" example:"14" doc:"Files in the zip."`
		DeviceName    string       `json:"device_name" maxLength:"64" example:"Desktop" doc:"Shown to the player when two devices disagree. Must not be used as a discriminant."`
		Pack          savePackBody `json:"pack" doc:"What the session ran."`
		PlayedSeconds int64        `json:"played_seconds" minimum:"0" maximum:"31536000" example:"5400" doc:"Seconds played in the session that wrote these saves."`
	}
}
type startSaveOutput struct {
	Body repr.SaveUpload
}
type saveVersionInput struct {
	WorkID    string `path:"work_id" minLength:"1" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog work id. The id of a merged work reaches the saves of the surviving one."`
	VersionID string `path:"version_id" minLength:"1" maxLength:"20" pattern:"^[0-9]+$" doc:"Version id."`
}
type saveVersionOutput struct {
	Body repr.SaveVersion
}
type saveDownloadOutput struct {
	Body repr.SaveDownload
}
type putSaveHeadInput struct {
	WorkID  string `path:"work_id" minLength:"1" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog work id. The id of a merged work reaches the saves of the surviving one."`
	IfMatch string `header:"If-Match" required:"true" doc:"Current ETag of GET /v2/me/saves/{work_id}. Required; its absence is 428 PRECONDITION_REQUIRED."`
	Body    struct {
		VersionID string `json:"version_id" pattern:"^[0-9]+$" minLength:"1" maxLength:"20" example:"51241" doc:"The version to play on from. The current head is allowed and means the player keeps it."`
	}
}

const savesGate = " Requires a user access token from a first-party site app; any other app gets 403 PERMISSION_REQUIRED or SITE_NOT_BOUND."

func registerMeSaves(api huma.API, cat *Catalog) {
	me := []string{"me"}
	reads := collectionErrors(http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusServiceUnavailable)
	writes := append(collectionErrors(http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusServiceUnavailable),
		http.StatusConflict, http.StatusUnprocessableEntity)
	huma.Register(api, huma.Operation{
		OperationID: "listMySaves", Method: http.MethodGet, Path: "/v2/me/saves",
		Summary: "List my cloud saves, one item per work",
		Description: "Each item carries the head, the unsettled versions and how much the work holds. Ordered by work id. work_ids= is a batch read. " +
			"Only completed uploads count." + savesGate,
		Tags: me, Errors: reads, SkipValidateParams: true,
	}, listMySaves(cat))
	huma.Register(api, huma.Operation{
		OperationID: "getMySave", Method: http.MethodGet, Path: "/v2/me/saves/{work_id}",
		Summary: "Get my cloud saves of one work",
		Description: "What a client asks before a session. 404 when no upload of this work has completed. The ETag is what PUT /v2/me/saves/{work_id}/head takes as If-Match." +
			savesGate,
		Tags: me, Errors: reads, SkipValidateParams: true,
	}, getMySave(cat))
	huma.Register(api, huma.Operation{
		OperationID: "deleteMySave", Method: http.MethodDelete, Path: "/v2/me/saves/{work_id}",
		Summary:     "Delete every cloud save of one work",
		Description: "Uploads in progress included. The bytes are erased within about 8 days. 204 with no body, also when there was nothing." + savesGate,
		Tags:        me, Errors: reads, DefaultStatus: http.StatusNoContent, SkipValidateParams: true,
	}, deleteMySave(cat))
	huma.Register(api, huma.Operation{
		OperationID: "listMySaveVersions", Method: http.MethodGet, Path: "/v2/me/saves/{work_id}/versions",
		Summary: "List the versions of my saves of one work",
		Description: "Completed versions, newest first; an empty list when there are none. The newest 10 are kept. The head and the unsettled versions are kept beyond that." +
			savesGate,
		Tags: me, Errors: reads, SkipValidateParams: true,
	}, listMySaveVersions(cat))
	huma.Register(api, huma.Operation{
		OperationID: "startMySaveUpload", Method: http.MethodPost, Path: "/v2/me/saves/{work_id}/versions",
		Summary: "Start uploading a version",
		Description: "Answers where to PUT the zip. The version counts for nothing until POST .../complete succeeds. One zip holds one whole version. " +
			"Refusals: 422 SAVE_TOO_LARGE over 32 MiB, 409 SAVE_STORAGE_FULL over 1 GiB for the account, 409 SAVE_TOO_MANY_UNSETTLED when 10 versions of the work already wait for a decision. " +
			"An upload that is not finished counts toward the 1 GiB until expires_at. Use a new Idempotency-Key for every attempt: a replayed answer carries the first upload_url, which may have expired." + savesGate,
		Tags: me, Errors: writes, DefaultStatus: http.StatusCreated, SkipValidateParams: true,
	}, startMySaveUpload(cat))
	huma.Register(api, huma.Operation{
		OperationID: "completeMySaveUpload", Method: http.MethodPost, Path: "/v2/me/saves/{work_id}/versions/{version_id}/complete",
		Summary: "Complete an upload",
		Description: "Call it after the PUT. state says what became of the version. head: it was played on from the head, or the work had no version. " +
			"unsettled: two devices played, both versions are kept and the head has not changed; ask the player. A version played on from an unsettled one takes its place. " +
			"Safe to repeat without an Idempotency-Key, and better sent without one: a key would replay a 409 SAVE_UPLOAD_INCOMPLETE after the bytes have arrived. " +
			"409 SAVE_UPLOAD_MISMATCH discards the version." + savesGate,
		Tags: me, Errors: writes, SkipValidateParams: true,
	}, completeMySaveUpload(cat))
	huma.Register(api, huma.Operation{
		OperationID: "putMySaveHead", Method: http.MethodPut, Path: "/v2/me/saves/{work_id}/head",
		Summary: "Choose the head",
		Description: "Settles the work: the named version becomes the head and every unsettled version becomes past. Naming the current head keeps it and settles the rest; naming a past version goes back to it. " +
			"If-Match required, and 412 PRECONDITION_FAILED means the saves have changed since they were shown: read them and ask again." + savesGate,
		Tags: me, Errors: append(reads, http.StatusPreconditionFailed, http.StatusPreconditionRequired, http.StatusUnprocessableEntity), SkipValidateParams: true,
	}, putMySaveHead(cat))
	huma.Register(api, huma.Operation{
		OperationID: "getMySaveDownload", Method: http.MethodGet, Path: "/v2/me/saves/{work_id}/versions/{version_id}/download",
		Summary:     "Get a download URL for one version",
		Description: "The URL works for about 5 minutes. Ask for it when you are about to download." + savesGate,
		Tags:        me, Errors: reads, SkipValidateParams: true,
	}, getMySaveDownload(cat))
	huma.Register(api, huma.Operation{
		OperationID: "deleteMySaveVersion", Method: http.MethodDelete, Path: "/v2/me/saves/{work_id}/versions/{version_id}",
		Summary: "Delete one version",
		Description: "Also cancels an upload in progress. 409 SAVE_IS_HEAD for the head while the work has other versions. The bytes are erased within about 8 days. " +
			"204 with no body, also when it was already gone." + savesGate,
		Tags: me, Errors: append(reads, http.StatusConflict), DefaultStatus: http.StatusNoContent, SkipValidateParams: true,
	}, deleteMySaveVersion(cat))
}

func listMySaves(cat *Catalog) func(context.Context, *listSavesInput) (*listSavesOutput, error) {
	return func(ctx context.Context, in *listSavesInput) (*listSavesOutput, error) {
		q, err := parseCatalogList(ctx, &in.CollectionInput, collect.SaveSpec())
		if err != nil {
			return nil, err
		}
		page, lerr := cat.ListSaves(ctx, q, splitWorkIDs(in.WorkIDs))
		if lerr != nil {
			return nil, catalogErr(ctx, lerr)
		}
		return &listSavesOutput{Body: page}, nil
	}
}

func getMySave(cat *Catalog) func(context.Context, *saveWorkInput) (*saveOutput, error) {
	return func(ctx context.Context, in *saveWorkInput) (*saveOutput, error) {
		work, ok := repr.ParseID(in.WorkID)
		if !ok {
			return nil, catalogErr(ctx, problemInvalidID(in.WorkID))
		}
		rec, etag, err := cat.GetSave(ctx, work)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		return &saveOutput{ETag: etag, Body: rec}, nil
	}
}

func deleteMySave(cat *Catalog) func(context.Context, *saveWorkInput) (*struct{}, error) {
	return func(ctx context.Context, in *saveWorkInput) (*struct{}, error) {
		work, ok := repr.ParseID(in.WorkID)
		if !ok {
			return nil, catalogErr(ctx, problemInvalidID(in.WorkID))
		}
		return nil, catalogErr(ctx, cat.DeleteSave(ctx, work))
	}
}

func listMySaveVersions(cat *Catalog) func(context.Context, *listSaveVersionsInput) (*listSaveVersionsOutput, error) {
	return func(ctx context.Context, in *listSaveVersionsInput) (*listSaveVersionsOutput, error) {
		work, ok := repr.ParseID(in.WorkID)
		if !ok {
			return nil, catalogErr(ctx, problemInvalidID(in.WorkID))
		}
		q, err := parseCatalogList(ctx, &in.CollectionInput, collect.SaveVersionSpec())
		if err != nil {
			return nil, err
		}
		page, lerr := cat.ListSaveVersions(ctx, q, work)
		if lerr != nil {
			return nil, catalogErr(ctx, lerr)
		}
		return &listSaveVersionsOutput{Body: page}, nil
	}
}

func startMySaveUpload(cat *Catalog) func(context.Context, *startSaveInput) (*startSaveOutput, error) {
	return func(ctx context.Context, in *startSaveInput) (*startSaveOutput, error) {
		work, ok := repr.ParseID(in.WorkID)
		if !ok {
			return nil, catalogErr(ctx, problemInvalidID(in.WorkID))
		}
		b := in.Body
		up := catsvc.SaveUpload{
			WorkID: work, SizeBytes: b.SizeBytes, Blake3: b.Blake3, Fingerprint: b.Fingerprint, FileCount: b.FileCount,
			DeviceName: b.DeviceName, PackResourceID: b.Pack.ResourceID, PackBuildID: optString(b.Pack.BuildID),
			PackPatchID: optString(b.Pack.PatchID), PlayedSeconds: b.PlayedSeconds,
		}
		if b.ParentID != "" {
			parent, ok := repr.ParseID(b.ParentID)
			if !ok {
				return nil, catalogErr(ctx, problemInvalidID(b.ParentID))
			}
			up.ParentID = &parent
		}
		rec, err := cat.StartSave(ctx, up)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		return &startSaveOutput{Body: rec}, nil
	}
}

func parseSaveVersionPath(in *saveVersionInput) (work, version int64, err error) {
	work, ok := repr.ParseID(in.WorkID)
	if !ok {
		return 0, 0, problemInvalidID(in.WorkID)
	}
	if version, ok = repr.ParseID(in.VersionID); !ok {
		return 0, 0, problemInvalidID(in.VersionID)
	}
	return work, version, nil
}

func completeMySaveUpload(cat *Catalog) func(context.Context, *saveVersionInput) (*saveVersionOutput, error) {
	return func(ctx context.Context, in *saveVersionInput) (*saveVersionOutput, error) {
		work, version, err := parseSaveVersionPath(in)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		rec, err := cat.CompleteSave(ctx, work, version)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		return &saveVersionOutput{Body: rec}, nil
	}
}

func putMySaveHead(cat *Catalog) func(context.Context, *putSaveHeadInput) (*saveOutput, error) {
	return func(ctx context.Context, in *putSaveHeadInput) (*saveOutput, error) {
		work, version, err := parseSaveVersionPath(&saveVersionInput{WorkID: in.WorkID, VersionID: in.Body.VersionID})
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		rec, etag, err := cat.ChooseSaveHead(ctx, work, version, in.IfMatch)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		return &saveOutput{ETag: etag, Body: rec}, nil
	}
}

func getMySaveDownload(cat *Catalog) func(context.Context, *saveVersionInput) (*saveDownloadOutput, error) {
	return func(ctx context.Context, in *saveVersionInput) (*saveDownloadOutput, error) {
		work, version, err := parseSaveVersionPath(in)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		rec, err := cat.DownloadSave(ctx, work, version)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		return &saveDownloadOutput{Body: rec}, nil
	}
}

func deleteMySaveVersion(cat *Catalog) func(context.Context, *saveVersionInput) (*struct{}, error) {
	return func(ctx context.Context, in *saveVersionInput) (*struct{}, error) {
		work, version, err := parseSaveVersionPath(in)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		return nil, catalogErr(ctx, cat.DeleteSaveVersion(ctx, work, version))
	}
}
