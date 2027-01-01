// Package migrate owns the kun_chat schema: the AutoMigrate table list plus the
// idempotent raw-SQL section for the indexes AutoMigrate cannot express
// (partial and DESC-ordered). Called by `cmd/migrate chat` and by the
// migrate integration test.
package migrate

import (
	"fmt"

	"api/internal/platform/accountpurge"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

func Run(db *gorm.DB) error {
	// 2026-12-24 (groups, plan 17 W6): chat_update gained the kinds
	// group_joined, group_left and mention. AutoMigrate never changes a check
	// that exists, so the old one is dropped here and recreated from the model.
	if err := db.Exec(`
		DO $$ BEGIN
		    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_chat_update_kind'
		                  AND conrelid = to_regclass('chat_update')
		                  AND pg_get_constraintdef(oid) NOT LIKE '%group_joined%') THEN
		        ALTER TABLE chat_update DROP CONSTRAINT chk_chat_update_kind;
		    END IF;
		END $$`).Error; err != nil {
		return fmt.Errorf("chat update kinds: %w", err)
	}
	if err := db.AutoMigrate(
		// 2026-09-27: the chat service's first schema (plan 17 W2). Every table
		// is new and empty.
		&model.ChatUser{},
		&model.ChatConversation{},
		&model.ChatMember{},
		&model.ChatMessage{},
		&model.ChatReaction{},
		&model.ChatHiddenMessage{},
		&model.ChatUpdate{},
		&model.ChatReport{},
		&accountpurge.Cursor{},
		// The import ledger of cmd/import-chat (plan 17 W4); new and empty.
		&model.ChatImportMessage{},
		// 2026-12-24: groups (plan 17 W6). New and empty tables. The columns
		// added above for them are all nullable: existing direct conversations
		// and members keep null, and the service still running while this job
		// runs goes on inserting rows without naming them.
		&model.ChatGroup{},
		&model.ChatConversationUpdate{},
		&model.ChatUnreadMention{},
		&model.ChatInviteLink{},
		&model.ChatJoinRequest{},
		&model.ChatBan{},
		&model.ChatAdminAction{},
		&model.ChatGroupReport{},
		// 2026-12-31: chat_group_read is new and empty; a group without a row
		// shows its messages as not yet read until someone reads on. chat_member
		// gained tag (null) and admin_rights, chat_group members_can_edit_tag;
		// both have defaults, so the service still running can go on inserting.
		&model.ChatGroupRead{},
		// 2026-12-31: polls and scheduled messages; new and empty. The columns
		// message_ttl_seconds and expires_at are null for everything so far.
		&model.ChatPoll{},
		&model.ChatPollVote{},
		&model.ChatScheduledMessage{},
		// 2026-12-31, later: chat_group gained handle, the name in a public
		// group's address, always lower case. Null for every group so far.
	); err != nil {
		return fmt.Errorf("chat automigrate: %w", err)
	}
	for _, stmt := range rawIndexes {
		if err := db.Exec(stmt.sql).Error; err != nil {
			return fmt.Errorf("chat index %s: %w", stmt.name, err)
		}
	}
	return nil
}

var rawIndexes = []struct{ name, sql string }{
	// One direct conversation per pair of users: "a conversation belongs to
	// the people in it" (plan 17 §0).
	{"uq_chat_conversation_direct", `
		CREATE UNIQUE INDEX IF NOT EXISTS uq_chat_conversation_direct
		    ON chat_conversation(direct_user_low_id, direct_user_high_id) WHERE kind = 'direct'`},
	// A user's conversation list, most recent first.
	{"idx_chat_member_dialogs", `
		CREATE INDEX IF NOT EXISTS idx_chat_member_dialogs
		    ON chat_member(user_id, last_message_at DESC, conversation_id DESC) WHERE left_at IS NULL`},
	{"idx_chat_message_pinned", `
		CREATE INDEX IF NOT EXISTS idx_chat_message_pinned
		    ON chat_message(conversation_id, pinned_at DESC) WHERE pinned_at IS NOT NULL`},
	// A user's groups: they sort by the conversation's last_message_at, so the
	// member row's own stays null and the index above does not order them.
	{"idx_chat_member_groups", `
		CREATE INDEX IF NOT EXISTS idx_chat_member_groups
		    ON chat_member(user_id) WHERE left_at IS NULL AND notification_level IS NOT NULL`},
	// 2026-12-31: how many messages answer one, and which.
	{"idx_chat_message_reply", `
		CREATE INDEX IF NOT EXISTS idx_chat_message_reply
		    ON chat_message(conversation_id, reply_to_seq) WHERE reply_to_seq IS NOT NULL`},
	{"idx_chat_message_expires", `
		CREATE INDEX IF NOT EXISTS idx_chat_message_expires
		    ON chat_message(expires_at) WHERE expires_at IS NOT NULL AND deleted_at IS NULL`},
	{"idx_chat_scheduled_due", `
		CREATE INDEX IF NOT EXISTS idx_chat_scheduled_due
		    ON chat_scheduled_message(send_at) WHERE failed_reason IS NULL`},
	{"idx_chat_member_owner", `
		CREATE INDEX IF NOT EXISTS idx_chat_member_owner
		    ON chat_member(user_id) WHERE role = 'owner' AND left_at IS NULL`},
	{"idx_chat_group_public", `
		CREATE INDEX IF NOT EXISTS idx_chat_group_public
		    ON chat_group(conversation_id) WHERE visibility = 'public' AND suspended_at IS NULL`},
	{"idx_chat_group_report_pending", `
		CREATE INDEX IF NOT EXISTS idx_chat_group_report_pending
		    ON chat_group_report(id) WHERE status = 'pending'`},
	{"idx_chat_report_pending", `
		CREATE INDEX IF NOT EXISTS idx_chat_report_pending
		    ON chat_report(id) WHERE status = 'pending'`},
}
