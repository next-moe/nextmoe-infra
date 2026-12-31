package collect

var WorkInclude = []string{
	"titles", "refs", "relations", "credits", "releases", "popularity",
	"ratings", "tags", "playtimes", "series", "platforms", "intros",
	"covers", "screenshots", "characters", "companies", "engines", "links",
}

var WorkFullSet = []string{
	"titles", "refs", "intros", "covers", "companies", "tags",
	"releases", "ratings", "relations", "engines", "series", "links",
}

// WorkListInclude is the works LIST vocabulary, and it is deliberately not
// WorkInclude. The list and the detail shared one Spec, so the list declared
// all eighteen detail tokens, validated them, and then answered four blocks:
// include=tags,credits was a 200 with no tags and no credits, ten more tokens
// did nothing at all, and view=full unioned twelve tokens to emit four. A
// consumer probed for a 400 first, got none, and shipped a per-work detail read
// on its hottest page to recover what the list had accepted an ask for.
//
// titles and covers are narrower here than on the detail face, and that is the
// contract rather than a gap: titles elects latin/localized, covers elects the
// two cover slots that carry the sexual grading of the base cover. Both are
// load-bearing for consumers in exactly that shape — emitting the detail face's
// full titles[] and covers[] arrays on a 100-work batch would be a payload
// regression, not a fix. The unbounded per-work galleries stay on
// works/{id}/covers and the other sub-resources.
var WorkListInclude = []string{
	"titles", "refs", "intros", "covers", "companies", "ratings", "tags", "credits", "playtimes",
}

// credits and playtimes are out of the list FullSet for the reason they are out
// of WorkFullSet: each is an explicit ask, not part of "everything". Every other
// list-capable token rides view=full.
var WorkListFullSet = []string{
	"titles", "refs", "intros", "covers", "companies", "ratings", "tags",
}

var WorkBasicFields = []string{
	"object", "id", "medium", "display_name", "latin", "localized", "olang",
	"content_rating", "content_limit", "release_date", "release_date_precision", "release_status",
	"cover", "banner", "claim", "created_at", "updated_at",
}

var WorkSort = []string{
	"id", "updated", "relevance", "released_desc", "released_asc", "popularity",
	"rating_bangumi", "rating_vndb", "rating_erogamescape", "rating_dlsite", "rating_nextmoe",
}

var WorkFacets = []string{
	"tag_id", "company_id", "olang", "content_rating", "medium", "platform",
}

func SearchSort(sort string) bool {
	switch sort {
	case "relevance", "released_desc", "released_asc", "popularity",
		"rating_bangumi", "rating_vndb", "rating_erogamescape", "rating_dlsite", "rating_nextmoe":
		return true
	default:
		return false
	}
}

func WorkSpec() Spec {
	fields := append([]string{}, WorkBasicFields...)
	fields = append(fields, WorkInclude...)
	fields = append(fields, "single_ending")
	return Spec{
		Sort:    WorkSort,
		Include: WorkInclude,
		FullSet: WorkFullSet,
		Fields:  fields,
		Facets:  WorkFacets,
	}
}

func WorkListSpec() Spec {
	fields := append([]string{}, WorkBasicFields...)
	fields = append(fields, WorkListInclude...)
	return Spec{
		Sort:    WorkSort,
		Include: WorkListInclude,
		FullSet: WorkListFullSet,
		Fields:  fields,
		Facets:  WorkFacets,
		Pages:   true,
	}
}

func VocabSpec() Spec {
	return Spec{
		Sort:    []string{"name"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "name", "closed", "values"},
		Facets:  []string{},
	}
}

func ProblemSpec() Spec {
	return Spec{
		Sort:    []string{"code"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "code", "domain", "status", "type", "title", "description"},
		Facets:  []string{},
	}
}

// NewsSpec is NoBatch for the same reason the three below are, and it was the
// one deviation 82 missed: /v2/news declares ids= and refs=, parses them, and
// has no hydration lane, so q.Batch zeroed the limit and
// GET /v2/news?ids=<an id that exists> answered 200 with an empty items[], no
// missing[] and no cursor.
func NewsSpec() Spec {
	return Spec{
		Sort:    []string{"published"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "id", "title", "summary", "source", "source_url", "banner", "published_at", "submitter_uid", "has_body"},
		Facets:  []string{},
		NoBatch: true,
	}
}

func NewsSubmissionSpec() Spec {
	return Spec{
		Include: []string{},
		FullSet: []string{},
		Fields: []string{
			"object", "id", "source", "lane", "status", "title", "summary", "body",
			"source_url", "banner_hash", "published_at", "work_ids", "submitter_uid",
		},
		NoBatch: true,
	}
}

var companyInclude = []string{"aliases", "logo", "intros", "links"}

func CompanySpec() Spec {
	return Spec{
		Sort:    []string{"id"},
		Include: companyInclude,
		FullSet: companyInclude,
		Fields: []string{
			"object", "id", "display_name", "latin", "lang", "localized", "company_kind", "work_count",
			"aliases", "logo", "intros", "links",
		},
	}
}

var creditNameInclude = []string{"aliases", "photo", "siblings", "intros", "links", "refs"}

func CreditNameSpec() Spec {
	fields := []string{
		"object", "id", "display_name", "latin", "lang", "localized", "person_id",
		"gender", "birth_year", "birth_month", "birth_day",
	}
	fields = append(fields, creditNameInclude...)
	return Spec{
		Sort:    []string{"id"},
		Include: creditNameInclude,
		FullSet: creditNameInclude,
		Fields:  fields,
	}
}

func CharacterSpec() Spec {
	full := []string{
		"gender", "birthday", "height_cm", "weight_kg", "measurements", "blood_type", "instance_of_id",
		"image", "figure", "traits", "aliases", "intros", "refs", "links", "work_count",
	}
	fields := []string{"object", "id", "display_name", "latin", "lang", "localized", "matched_trait_ids"}
	fields = append(fields, full...)
	return Spec{
		Sort:    []string{"id", "popularity", "relevance", "newest"},
		Include: append([]string{}, full...),
		FullSet: append([]string{}, full...),
		Fields:  fields,
		Pages:   true,
	}
}

func PersonSpec() Spec {
	return Spec{
		Sort:    []string{"id"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "id", "display_name", "primary_credit_name_id", "gender"},
	}
}

// character_count is out of FullSet for the reason credits is out of the works
// list FullSet: it is an explicit ask. It is also the one trait block read from
// the search engine, and view=full would otherwise make every full read of the
// vocabulary depend on OpenSearch.
func TraitSpec() Spec {
	full := []string{"aliases", "description", "intros"}
	inc := []string{"aliases", "description", "intros", "character_count"}
	fields := []string{
		"object", "id", "display_name", "name_zh", "vndb_tid", "is_sexual",
		"localized", "group_id", "group", "group_localized", "parents", "child_count", "root_order",
		"is_searchable", "is_applicable",
	}
	fields = append(fields, inc...)
	return Spec{
		Sort:    []string{"id"},
		Include: append([]string{}, inc...),
		FullSet: full,
		Fields:  fields,
	}
}

func PlaytimeSpec() Spec {
	return Spec{
		Sort:    []string{"updated"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "work_id", "minutes"},
		NoBatch: true,
	}
}

func WorkStateSpec() Spec {
	return Spec{
		Sort:    []string{"updated"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "work_id", "state", "completion", "created_at", "updated_at"},
		NoBatch: true,
	}
}

func SaveSpec() Spec {
	return Spec{
		Sort:    []string{"work_id"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "work_id", "head", "unsettled", "version_count", "size_bytes", "updated_at"},
		NoBatch: true,
	}
}

func SaveVersionSpec() Spec {
	return Spec{
		Sort:    []string{"id_desc"},
		Include: []string{},
		FullSet: []string{},
		Fields: []string{"object", "id", "work_id", "parent_id", "state", "size_bytes", "blake3", "fingerprint", "file_count",
			"device_name", "pack", "played_seconds", "created_at", "completed_at"},
		NoBatch: true,
	}
}

func BrowsingHistorySpec() Spec {
	return Spec{
		Sort:    []string{"viewed_desc"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "work_id", "first_viewed_at", "last_viewed_at", "view_count"},
		NoBatch: true,
	}
}

func BrowsingHistoryChangeSpec() Spec {
	return Spec{
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "user_id", "browsing_history", "cleared_at", "changed_at"},
		NoBatch: true,
	}
}

func CompanyFollowSpec() Spec {
	return Spec{
		Sort:    []string{"followed_desc"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "company_id", "created_at"},
		NoBatch: true,
	}
}

func TagBlockSpec() Spec {
	return Spec{
		Sort:    []string{"blocked_desc"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "tag_id", "mode", "created_at", "updated_at"},
		NoBatch: true,
	}
}

func UserWorkSpec() Spec {
	return Spec{
		Sort:    []string{"work_id"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "work_id", "folder_ids", "playtime", "work_state", "rating"},
		NoBatch: true,
	}
}

func WorkRecordSpec() Spec {
	return Spec{
		Sort:    []string{"updated_desc", "updated_asc", "playtime_desc", "playtime_asc", "rating_desc", "rating_asc"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "work_id", "work_state", "playtime", "rating"},
		Facets:  []string{"state"},
		NoBatch: true,
	}
}

var ratingFields = []string{"object", "id", "work_id", "user_id", "overall", "aspect_scores", "recommend",
	"spoiler_level", "short_summary", "short_summary_html", "short_summary_text", "short_summary_has_spoiler", "client_id", "site", "created_at", "updated_at"}

func MyRatingSpec() Spec {
	return Spec{
		Sort:    []string{"updated"},
		Include: []string{},
		FullSet: []string{},
		Fields:  ratingFields,
		NoBatch: true,
	}
}

func RatingSpec() Spec {
	return Spec{
		Sort:    []string{"created_desc"},
		Include: []string{},
		FullSet: []string{},
		Fields:  ratingFields,
		NoBatch: true,
	}
}

func RatingChangeSpec() Spec {
	return Spec{
		Sort:    []string{"changed"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "id", "work_id", "gone", "changed_at", "rating"},
		NoBatch: true,
	}
}

var folderFields = []string{"object", "id", "owner_uid", "name", "description", "visibility", "is_default", "item_count",
	"follower_count", "content_rating", "tags", "cover_work_id", "copied_from_folder_id", "recent_work_ids", "created_at", "updated_at"}

func FolderSpec() Spec {
	return Spec{
		Sort:    []string{"id"},
		Include: []string{},
		FullSet: []string{},
		Fields:  folderFields,
		NoBatch: true,
	}
}

func PublicFolderSpec() Spec {
	return Spec{
		Sort:    []string{"id", "followers_desc", "updated_desc", "created_desc"},
		Include: []string{},
		FullSet: []string{},
		Fields:  folderFields,
		NoBatch: true,
	}
}

func FolderFollowSpec() Spec {
	return Spec{
		Sort:    []string{"followed_desc"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "folder_id", "folder", "new_item_count", "seen_at", "created_at"},
		NoBatch: true,
	}
}

func FolderTagSpec() Spec {
	return Spec{
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "tag", "folder_count"},
		NoBatch: true,
	}
}

func FolderHolderSpec() Spec {
	return Spec{
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "owner_uid"},
		NoBatch: true,
	}
}

func FolderItemSpec() Spec {
	return Spec{
		Sort:    []string{"updated", "position"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "folder_id", "work_id", "position", "note", "created_at", "updated_at"},
		NoBatch: true,
	}
}

func ClaimSpec() Spec {
	return Spec{
		Include: []string{},
		FullSet: []string{},
		Fields: []string{
			"object", "id", "state", "display_name", "site", "product_work_id",
			"last_event", "first_acted_at", "acted_count",
		},
		NoBatch: true,
	}
}

func TagSpec() Spec {
	return Spec{
		Sort:    []string{"id", "work_count"},
		Include: []string{"intros", "children", "descendants", "ancestors"},
		FullSet: []string{"intros", "children"},
		Fields: []string{
			"object", "id", "display_name", "tier", "tag_kind", "work_count", "is_sexual", "tag_category", "intros",
			"parents", "child_count", "descendant_count", "children", "descendants", "ancestors",
		},
	}
}

var seriesInclude = []string{"intros", "refs"}

func SeriesSpec() Spec {
	return Spec{
		Sort:    []string{"id"},
		Include: seriesInclude,
		FullSet: seriesInclude,
		Fields: []string{
			"object", "id", "display_name", "work_count", "has_nsfw", "intros", "refs",
		},
	}
}

func EngineSpec() Spec {
	return Spec{
		Sort:    []string{"id", "popularity"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "id", "display_name", "work_count", "rater_count", "rated_work_count", "description", "aliases"},
	}
}

func RoleSpec() Spec {
	return Spec{
		Sort:    []string{"id"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "id", "key", "category", "display_name", "localized", "deprecated"},
	}
}

func WalkthroughSpec() Spec {
	return Spec{
		Sort:    []string{"id"},
		Include: []string{},
		FullSet: []string{},
		Fields: []string{"object", "id", "work_id", "work_content_limit", "work_route_hints", "release", "source", "source_url", "source_author", "source_updated_on", "lang",
			"characters", "ending_count", "save_count", "segment_count", "updated_at", "chart"},
	}
}

func WorkSubSpec() Spec {
	return Spec{
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "id"},
	}
}

func ReleaseSpec() Spec {
	return Spec{
		Sort:    []string{"date_desc", "date_asc"},
		Include: []string{},
		FullSet: []string{},
		Fields: []string{"object", "id", "work_id", "release_kind", "date", "title", "lang", "platform", "platforms",
			"languages", "freeware", "official", "min_age", "refs"},
	}
}

func ChangesSpec() Spec {
	return Spec{
		Sort:    []string{"updated"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "target_object", "id", "updated_at"},
	}
}

func RedirectsSpec() Spec {
	return Spec{
		Sort:    []string{"merged_at"},
		Include: []string{},
		FullSet: []string{},
		Fields:  []string{"object", "target_object", "old_id", "current_id", "merged_at"},
	}
}

func SearchSpec() Spec {
	return Spec{
		Include: []string{},
		FullSet: []string{},
		Fields: []string{
			"object", "target_object", "id", "display_name", "latin", "localized",
			"sources", "content_rating", "tier", "tag_kind", "is_sexual",
		},
		Pages: true,
	}
}

func CalendarSpec() Spec {
	fields := append([]string{}, WorkBasicFields...)
	fields = append(fields, WorkListInclude...)
	return Spec{
		Sort:    []string{"id"},
		Include: WorkListInclude,
		FullSet: WorkListFullSet,
		Fields:  fields,
	}
}

// ObjectListSpec answers the vocabulary of the object's COLLECTION face, which
// is the one a caller building a list request needs. Only work has a narrower
// list face; for every other object the list and the detail share a Spec.
func ObjectListSpec(object string) (Spec, bool) {
	if object == "work" {
		return WorkListSpec(), true
	}
	return ObjectSpec(object)
}

func ObjectSpec(object string) (Spec, bool) {
	switch object {
	case "work":
		return WorkSpec(), true
	case "company":
		return CompanySpec(), true
	case "character":
		return CharacterSpec(), true
	case "release":
		return ReleaseSpec(), true
	case "tag":
		return TagSpec(), true
	case "engine":
		return EngineSpec(), true
	case "series":
		return SeriesSpec(), true
	case "person":
		return PersonSpec(), true
	case "trait":
		return TraitSpec(), true
	case "walkthrough":
		return WalkthroughSpec(), true
	default:
		return Spec{}, false
	}
}
