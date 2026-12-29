package keys_test

import (
	"regexp"
	"strings"
	"testing"

	"api/internal/platform/settings/keys"
)

var goldenNames = []string{
	"platform.read_only",
	"platform.notice",
	"auth.verification_code_ttl_minutes",
	"auth.ip_rate_per_minute",
	"auth.token_endpoint_rate_per_minute",
	"auth.strict_rate_per_minute",
	"auth.allowed_email_domains",
	"auth.federation_providers",
	"auth.verification_resend_cooldown_seconds",
	"auth.register_gift_points",
	"auth.name_change_cost",
	"auth.profile_check_enabled",
	"auth.profile_scan_enabled",
	"auth.sso_session_idle_days",
	"auth.sso_session_max_days",
	"auth.creator_application_cooldown_hours",
	"auth.editor_application_cooldown_hours",
	"chat.group_creation_enabled",
	"shop.min_price",
	"image.upload_enabled",
	"image.gc_cold_after_days",
	"image.gc_softdelete_after_days",
	"image.gc_harddelete_after_days",
	"image.gc_max_per_run",
	"artifact.upload_enabled",
	"artifact.multipart_threshold_bytes",
	"artifact.part_size_bytes",
	"artifact.presign_upload_ttl_seconds",
	"artifact.presign_download_ttl_seconds",
	"artifact.orphan_ttl_hours",
	"artifact.softdelete_ttl_hours",
	"artifact.reclaim_min_idle_seconds",
	"artifact.gc_max_per_run",
	"trust.scan_enabled",
	"trust.check_enabled",
	"trust.scan_mode",
	"trust.scan_sample_rate",
	"trust.report_rate_window_minutes",
	"trust.report_rate_max_per_window",
	"trust.aggregate_threshold",
	"trust.new_account_age_days",
	"trust.new_account_reporter_weight",
	"trust.policy_cache_ttl_seconds",
	"trust.term_cache_ttl_seconds",
	"ai.escalate_threshold",
	"ai.negative_sample_rate",
	"ai.force_escalate",
	"ai.moderate_max_tokens",
	"store.link_quota_per_client",
	"store.price_enabled",
	"store.price_user_agent",
	"store.price_steam_regions",
	"store.price_dlsite_currencies",
	"store.price_wait_on_miss_ms",
	"store.price_fresh_for_hours",
	"apiv2.default_rate_per_minute",
	"apiv2.default_quota_per_day",
	"apiv2.anon_rate_per_minute",
	"apiv2.anon_quota_per_day",
	"apiv2.auth_fail_per_minute",
	"apiv2.auth_fail_block_seconds",
	"catalog.totals_cache_ttl_seconds",
	"catalog.merge_cooling_off_hours",
	"catalog.merge_undo_window_days",
	"catalog.write_quota_window_hours",
	"catalog.claim_writes_per_day",
	"catalog.claim_writes_per_day_trusted",
	"catalog.proposals_per_day",
	"catalog.proposals_per_day_editor",
	"catalog.proposals_per_day_reviewer",
	"catalog.direct_edits_per_day_editor",
	"catalog.open_proposals_max_user",
	"catalog.open_proposals_max_editor",
	"catalog.open_proposals_max_reviewer",
	"catalog.merge_requests_per_day",
	"catalog.merge_requests_per_day_editor",
	"catalog.merge_requests_per_day_reviewer",
	"catalog.deletion_cooling_off_hours",
	"catalog.deletion_requests_per_day",
	"catalog.deletion_requests_per_day_editor",
	"catalog.deletion_requests_per_day_reviewer",
	"catalog.split_requests_per_day",
	"catalog.split_requests_per_day_editor",
	"catalog.split_requests_per_day_reviewer",
	"catalog.discussion_posts_per_hour",
	"catalog.news_submissions_per_day",
	"catalog.news_image_uploads_per_day",
	"catalog.edit_merge_reward",
	"catalog.edit_merge_reward_window_days",
	"community.sandbox_max_links",
	"community.sandbox_max_images",
	"community.sandbox_max_mentions",
	"community.sandbox_max_topics_per_day",
	"community.sandbox_max_replies_per_day",
	"community.sandbox_window_hours",
	"community.flag_hide_threshold",
	"developer.credential_cache_ttl_seconds",
	"developer.credential_cache_negative_ttl_seconds",
	"developer.og_renders_per_minute",
	"developer.og_renders_per_day",
	"app.kungal.home_topic_count",
	"app.kungal.home_work_rows",
	"app.kungal.home_rating_count",
	"jobs.image_gc.enabled",
	"jobs.image_gc.schedule",
	"jobs.galgame_image_refping.enabled",
	"jobs.galgame_image_refping.schedule",
	"jobs.catalog_image_refping.enabled",
	"jobs.catalog_image_refping.schedule",
	"jobs.news_image_refping.enabled",
	"jobs.news_image_refping.schedule",
	"jobs.user_avatar_refping.enabled",
	"jobs.user_avatar_refping.schedule",
	"jobs.image_ref_audit.enabled",
	"jobs.image_ref_audit.schedule",
	"jobs.catalog_merge_stragglers.enabled",
	"jobs.catalog_merge_stragglers.schedule",
	"jobs.catalog_merge_requests.enabled",
	"jobs.catalog_merge_requests.schedule",
	"jobs.catalog_deletion_requests.enabled",
	"jobs.catalog_deletion_requests.schedule",
	"jobs.catalog_split_requests.enabled",
	"jobs.catalog_split_requests.schedule",
	"jobs.catalog_edit_rewards.enabled",
	"jobs.catalog_edit_rewards.schedule",
	"jobs.catalog_tag_parents.enabled",
	"jobs.catalog_tag_parents.schedule",
	"jobs.artifact_gc.enabled",
	"jobs.artifact_gc.schedule",
	"jobs.prune_developer_usage.enabled",
	"jobs.prune_developer_usage.schedule",
	"jobs.ymgal_news_poll.enabled",
	"jobs.ymgal_news_poll.schedule",
	"jobs.ymgal_news_sweep.enabled",
	"jobs.ymgal_news_sweep.schedule",
	"jobs.hihyou_weekly_poll.enabled",
	"jobs.hihyou_weekly_poll.schedule",
	"jobs.store_stats_sync.enabled",
	"jobs.store_stats_sync.schedule",
	"jobs.store_stats_resync.enabled",
	"jobs.store_stats_resync.schedule",
	"jobs.news_moderate.enabled",
	"jobs.news_moderate.schedule",
	"agent.enabled",
	"agent.catalog_nsfw",
	"agent.anon.enabled",
	"agent.anon.verify_mode",
	"agent.anon.rate_per_minute",
	"agent.anon.quota_per_day",
	"agent.anon.global_quota_per_day",
	"agent.anon.pow_difficulty",
	"agent.user.rate_per_minute",
	"agent.free.units_per_day",
	"agent.price.assistant",
	"agent.price.web_surcharge",
	"agent.price.search",
	"agent.paid.enabled",
	"agent.web.auto",
	"agent.prompt.rules",
	"agent.prompt.site_tools",
	"agent.prompt.web",
	"agent.prompt.web_forced",
	"agent.prompt.last_step",
	"agent.prompt.title",
	"agent.prompt.web_search",
	"agent.prompt.memory",
	"agent.prompt.history",
	"agent.prompt.summary",
	"agent.prompt.extract",
	"agent.turn.max_steps",
	"agent.turn.max_output_tokens",
	"agent.turn.max_input_chars",
	"agent.context.max_tokens",
	"agent.context.summary",
	"agent.context.titles",
	"agent.context.titles_max",
	"agent.history.search",
	"agent.memory.enabled",
	"agent.memory.auto",
	"agent.memory.max_items",
	"agent.memory.idle_minutes",
	"agent.upload.max_files",
	"agent.upload.image.enabled",
	"agent.upload.image.max_bytes",
	"agent.upload.image.types",
	"agent.upload.text.enabled",
	"agent.upload.text.max_bytes",
	"agent.upload.text.types",
	"agent.upload.document.enabled",
	"agent.upload.document.max_bytes",
	"agent.upload.document.types",
}

func TestLiveRegistryIsWellFormed(t *testing.T) {
	reg := keys.Live()
	entries := reg.Entries()

	got := make(map[string]bool, len(entries))
	for _, e := range entries {
		m := e.Meta()
		if got[m.Name] {
			t.Errorf("duplicate live key %q", m.Name)
		}
		got[m.Name] = true
		if m.DescEN == "" || m.DescZH == "" {
			t.Errorf("%s: missing description", m.Name)
		}
		if m.Public && (m.DescEN == "" || m.DescZH == "") {
			t.Errorf("%s: Public key is missing a description", m.Name)
		}
		if m.EnvVar != "" && !strings.HasPrefix(m.EnvVar, "KUN_") {
			t.Errorf("%s: EnvVar %q must start with KUN_", m.Name, m.EnvVar)
		}
		if err := e.Validate(e.Default()); err != nil {
			t.Errorf("%s: default failed Validate: %v", m.Name, err)
		}
		if m.Kind == "enum" {
			found := false
			def, _ := e.Default().(string)
			for _, v := range m.Enum {
				if v == def {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: default %q is not in Enum %v", m.Name, def, m.Enum)
			}
		}
	}

	want := make(map[string]bool, len(goldenNames))
	for _, name := range goldenNames {
		want[name] = true
		if !got[name] {
			t.Errorf("golden key %q is missing from Live()", name)
		}
	}
	for name := range got {
		if !want[name] {
			t.Errorf("Live() has extra key %q", name)
		}
	}

	envVars := make(map[string]string)
	for _, e := range entries {
		m := e.Meta()
		if m.EnvVar == "" {
			continue
		}
		if other, ok := envVars[m.EnvVar]; ok {
			t.Errorf("EnvVar %q is used by both %q and %q", m.EnvVar, other, m.Name)
		}
		envVars[m.EnvVar] = m.Name
	}

	for _, d := range reg.Domains() {
		prefix := d.Name + "."
		for _, e := range d.Keys {
			if !strings.HasPrefix(e.Meta().Name, prefix) {
				t.Errorf("%s: name %q does not start with %q", d.Name, e.Meta().Name, prefix)
			}
		}
	}
}

func TestJobKeysLookup(t *testing.T) {
	jk, ok := keys.Job("image-gc")
	if !ok {
		t.Fatal(`Job("image-gc") missing`)
	}
	if got := jk.Enabled.Name(); got != "jobs.image_gc.enabled" {
		t.Errorf("enabled name %q, want jobs.image_gc.enabled", got)
	}
	if got := jk.Schedule.Name(); got != "jobs.image_gc.schedule" {
		t.Errorf("schedule name %q, want jobs.image_gc.schedule", got)
	}
	if jk.Enabled.Default() != true {
		t.Errorf("enabled default %v, want true", jk.Enabled.Default())
	}
	if jk.Schedule.Default() != "daily@03:30" {
		t.Errorf("schedule default %v, want daily@03:30", jk.Schedule.Default())
	}
	if _, ok := keys.Job("nope"); ok {
		t.Error(`Job("nope") should be missing`)
	}

	names := keys.JobNames()
	if len(names) != 20 {
		t.Fatalf("JobNames() = %d, want 20", len(names))
	}
	seen := make(map[string]bool, len(names))
	re := regexp.MustCompile(keys.JobSchedulePattern)
	for _, name := range names {
		if seen[name] {
			t.Errorf("duplicate JobNames entry %q", name)
		}
		seen[name] = true
		jk, ok := keys.Job(name)
		if !ok {
			t.Errorf("Job(%q) missing", name)
			continue
		}
		def, _ := jk.Schedule.Default().(string)
		if !re.MatchString(def) {
			t.Errorf("%s default %q does not match JobSchedulePattern", name, def)
		}
	}
}
