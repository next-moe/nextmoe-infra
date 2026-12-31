package repr

type SavePack struct {
	_          struct{} `json:"-" additionalProperties:"true"`
	ResourceID string   `json:"resource_id" minLength:"1" maxLength:"64" doc:"LetMoe resource id of the game pack the session ran. Must not be used as a discriminant."`
	BuildID    *string  `json:"build_id" maxLength:"64" doc:"Merged build of that pack. null when the pack ran as it was published. Must not be used as a discriminant."`
	PatchID    *string  `json:"patch_id" maxLength:"64" doc:"moyu patch applied to it. null when none. Must not be used as a discriminant."`
}

type SaveVersion struct {
	_             struct{} `json:"-" additionalProperties:"true"`
	Object        string   `json:"object" enum:"save_version" doc:"Type discriminant. Always save_version."`
	ID            string   `json:"id" pattern:"^[0-9]+$" minLength:"1" maxLength:"20" doc:"Version id. A later upload has a greater id."`
	WorkID        string   `json:"work_id" pattern:"^[0-9]+$" minLength:"1" maxLength:"20" doc:"Catalog work id. After a merge this is the surviving work, which may differ from the id in the path."`
	ParentID      *string  `json:"parent_id" pattern:"^[0-9]+$" minLength:"1" maxLength:"20" doc:"The version this one was played on from. null for a first save. It may name a version that has since been deleted."`
	State         string   `json:"state" enum:"head,unsettled,past" doc:"head: the version to play on from. unsettled: another device's branch, which the player has not decided about. past: history."`
	SizeBytes     int64    `json:"size_bytes" minimum:"1" doc:"Size of the zip."`
	Blake3        string   `json:"blake3" pattern:"^[0-9a-f]{64}$" minLength:"64" maxLength:"64" doc:"BLAKE3 of the zip, as the uploader declared it. The server does not check it; check it before unpacking."`
	Fingerprint   string   `json:"fingerprint" maxLength:"64" doc:"The uploader's own fingerprint of the files inside, stored and returned as sent. Empty when it sent none. Must not be used as a discriminant."`
	FileCount     int      `json:"file_count" minimum:"1" doc:"Files in the zip."`
	DeviceName    string   `json:"device_name" maxLength:"64" doc:"The device that uploaded it, in its own words. Must not be used as a discriminant."`
	Pack          SavePack `json:"pack" doc:"What the session ran."`
	PlayedSeconds int64    `json:"played_seconds" minimum:"0" doc:"Seconds played in the session that wrote this version."`
	CreatedAt     string   `json:"created_at" format:"date-time" maxLength:"32" doc:"RFC 3339 UTC when the upload started."`
	CompletedAt   string   `json:"completed_at" format:"date-time" maxLength:"32" doc:"RFC 3339 UTC when the upload completed."`
}

type Save struct {
	_            struct{}      `json:"-" additionalProperties:"true"`
	Object       string        `json:"object" enum:"save" doc:"Type discriminant. Always save."`
	WorkID       string        `json:"work_id" pattern:"^[0-9]+$" minLength:"1" maxLength:"20" doc:"Catalog work id. After a merge this is the surviving work, which may differ from the id in the path."`
	Head         *SaveVersion  `json:"head" doc:"The version to play on from. null when versions exist and nothing decides between them, which a merge of two catalog works can leave behind: ask the player, as for unsettled."`
	Unsettled    []SaveVersion `json:"unsettled" doc:"The newest version of each branch another device played, newest first. Not empty means the player has to choose; PUT .../head settles it."`
	VersionCount int           `json:"version_count" minimum:"1" doc:"Completed versions kept, the head and unsettled ones included."`
	SizeBytes    int64         `json:"size_bytes" minimum:"1" doc:"Size of all of them together."`
	UpdatedAt    string        `json:"updated_at" format:"date-time" maxLength:"32" doc:"RFC 3339 UTC when the newest upload completed."`
}

type SaveUpload struct {
	_         struct{} `json:"-" additionalProperties:"true"`
	Object    string   `json:"object" enum:"save_upload" doc:"Type discriminant. Always save_upload."`
	VersionID string   `json:"version_id" pattern:"^[0-9]+$" minLength:"1" maxLength:"20" doc:"Id of the new version. It is in no list until it is completed."`
	WorkID    string   `json:"work_id" pattern:"^[0-9]+$" minLength:"1" maxLength:"20" doc:"Catalog work id. After a merge this is the surviving work, which may differ from the id in the path."`
	UploadURL string   `json:"upload_url" format:"uri" maxLength:"4096" doc:"PUT the zip here, with no Authorization header. A secret: whoever has it can write this version's bytes."`
	ExpiresAt string   `json:"expires_at" format:"date-time" maxLength:"32" doc:"RFC 3339 UTC when upload_url stops working."`
}

type SaveDownload struct {
	_         struct{} `json:"-" additionalProperties:"true"`
	Object    string   `json:"object" enum:"save_download" doc:"Type discriminant. Always save_download."`
	URL       string   `json:"url" format:"uri" maxLength:"4096" doc:"GET the zip here, with no Authorization header. A secret: whoever has it can read the save."`
	ExpiresAt string   `json:"expires_at" format:"date-time" maxLength:"32" doc:"RFC 3339 UTC when url stops working, about 5 minutes from now."`
	SizeBytes int64    `json:"size_bytes" minimum:"1" doc:"Size of the zip."`
	Blake3    string   `json:"blake3" pattern:"^[0-9a-f]{64}$" minLength:"64" maxLength:"64" doc:"BLAKE3 of the zip, as the uploader declared it. Check it before unpacking."`
}
