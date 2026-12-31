-- kun_chat scrub — server-side scratch DB only.
-- Every conversation is private: message text, formatting, quotes, drafts,
-- cross-site context cards and report snapshots are synthesised (裁定 1b).
-- Groups likewise: names, descriptions and photos, invite codes (a live code
-- opens the production group), and what administrators wrote about people.
-- Structure (who talked to whom, seq, read positions, reactions) is kept so
-- the dev copy exercises the same shapes as production.
--
-- Expected psql variables: marker  (e.g. -v marker="[dev-scrubbed]")

\set ON_ERROR_STOP on

BEGIN;

-- Live messages only: a deleted message is already empty, and the schema
-- refuses text on it.
UPDATE chat_message
  SET text = :'marker' || ' synthetic chat message.', entities = NULL,
      reply_quote = NULL, context = NULL
  WHERE deleted_at IS NULL AND kind = 'message';

DELETE FROM chat_scheduled_message;
UPDATE chat_poll SET options = (SELECT jsonb_agg(jsonb_build_object('id', o->'id', 'text', :'marker' || ' ' || (o->>'id')))
                                  FROM jsonb_array_elements(options) o);

UPDATE chat_member SET draft = NULL, tag = NULL WHERE draft IS NOT NULL OR tag IS NOT NULL;

UPDATE chat_report
  SET snapshot = jsonb_build_object('messages', '[]'::jsonb, 'scrubbed', true),
      note = NULL, forward_error = NULL;

-- title_changed and group_created service messages carry the group's name.
UPDATE chat_message
  SET service_action = service_action || jsonb_build_object('title', :'marker' || ' group ' || conversation_id)
  WHERE service_action ? 'title';

UPDATE chat_conversation
  SET title = :'marker' || ' group ' || id, about = NULL, photo_image_hash = NULL
  WHERE kind = 'group';

UPDATE chat_conversation_update
  SET data = data - 'title' - 'about' - 'photo_image_hash' - 'photo_url'
  WHERE kind = 'conversation';

UPDATE chat_conversation_update SET data = data - 'tag' WHERE kind = 'member' AND data ? 'tag';

UPDATE chat_invite_link
  SET code = 'dev-' || md5(code), title = NULL;

UPDATE chat_ban SET reason = NULL WHERE reason IS NOT NULL;

UPDATE chat_admin_action SET data = data - 'reason' WHERE data ? 'reason';

UPDATE chat_group_report
  SET snapshot = jsonb_build_object('scrubbed', true), note = NULL, forward_error = NULL;

COMMIT;
