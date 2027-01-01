# Chat service and contract

The machine-readable contract is [`openapi.yaml`](./openapi.yaml), exported from
the Go code (`go run ./cmd/gen-openapi -chat`) and served live at
`GET https://api.nextmoe.dev/v2/chat/openapi.json`. This page is the human
companion: the rules the schema cannot say.

Design record: `refs/plans/17-chat/00-design.md` and `01-groups.md` (plan 17).
Sections 3 to 12 hold for direct conversations and groups alike unless they say
otherwise; what is particular to groups is in §13.

## 1. What it is

Direct messages and groups shared by every NextMoe site and app. A
conversation belongs to the people in it, not to a site: two users have one
direct conversation, and it is the same one on kungal, moyu, letmoe and the
App. Every message records the site it was sent from (`context.site` on a
context card; `origin_site` in storage) for provenance only.

- Service: `cmd/chat`, port 9285, database `kun_chat`.
- It reads `kun_galgame_infra` (token clients, user names and avatars, the
  deleted-accounts feed) and `kun_community` (follows, blocks, trust level).
- Realtime pushes go through Centrifugo.

## 2. Authentication

A token whose account has since been deleted still verifies until it expires;
chat refuses every write from it (`401 INVALID_CREDENTIAL`).

A user access token (`Authorization: Bearer …`) on every operation except the
spec. Application keys (`nmk_…`) are refused.

- `chat:read` covers GET; `chat:write` covers everything and also grants reads.
- Both scopes are **first-party only**: only Ren can add them to a client's
  `allowed_scopes`, and the self-service developer portal never offers them.
  A site must also request them in its authorize `scope=`; a token issued
  before that carries neither and gets `403 SCOPE_REQUIRED`.
- The token's client decides the caller's site (its community tenant) and the
  hosts a context card may point at (the https hosts of its redirect URIs).

Web sites call chat from their BFF with the session's access token; the App
calls it directly.

## 3. Conventions

The same as the rest of `/v2`:

- ids are decimal strings; positions (`seq`, `update_seq`), counts, offsets and
  lengths are numbers;
- every resource carries `object`; lists are `{object: "list", items, …}` and
  never null;
- a field the document marks nullable (`anyOf: [$ref, {type: null}]` for an
  object, `type: [T, "null"]` for a scalar) is always present and may be
  `null`; every other field in a response is never null. The route tests hold
  each response they see to the document, so the two cannot drift apart;
- errors are RFC 9457 problems. Chat's own codes live under
  `https://developer.nextmoe.dev/problems/chat/`: `CHAT_BLOCKED`,
  `CHAT_NOT_ACCEPTING`, `CHAT_REQUEST_LIMIT`, `CHAT_EDIT_WINDOW_CLOSED`,
  `CHAT_NOT_PERMITTED`, and for groups `CHAT_GROUP_FULL`, `CHAT_RESTRICTED`,
  `CHAT_BANNED`, `CHAT_SLOW_MODE` (`429` with `Retry-After`),
  `CHAT_GROUP_SUSPENDED`.
- A conversation or message the caller cannot see answers `404`, whether or not
  it exists.

### Text and entities

A message is plain `text` plus formatting `entities`; there is no HTML or
markdown on the wire. Offsets and lengths count **UTF-16 code units**, as in
Telegram, which is how JavaScript and Dart index strings.

- Types: `bold`, `italic`, `underline`, `strikethrough`, `spoiler`, `code`,
  `pre` (optional `language`), `blockquote`, `text_link` (`url`), `mention`
  (`user_id`), and `url`.
- `url` entities are added by the server; one a client sends is dropped. Links
  inside `code`, `pre` or a `text_link` are not detected.
- Entities may nest but never partly overlap; nothing nests inside `code` or
  `pre`; at most 100 per message.
- Text is trimmed (entities shift with it) and may be at most 4096 UTF-16 code
  units. A message needs text or media.
- A mention must name a member of the conversation.

Clients turn markdown-style shortcuts into entities before sending; KunUI
exports the parser and its inverse for editing.

## 4. Conversations and the caller's dialog

`PUT /v2/chat/direct/{user_id}` returns the caller's direct conversation with a
user, creating it if needed. It sends nothing; a conversation with no message
stays out of both people's lists.

Each member has their own dialog state (`me` on a conversation): read position,
unread count, manual unread mark, cleared-through position, mute, archive,
pin rank, draft, and whether they have accepted the conversation.

- `PATCH /conversations/{id}/me` — `muted` (+ `muted_until`; omitted = until
  unmuted, stored as 9999-12-31), `archived`, `pinned` (at most 5),
  `marked_unread`.
- `PUT /conversations/{id}/draft` — synced to the caller's other devices; empty
  text and no reply clears it.
- `POST /conversations/{id}/clear-history` — hides everything so far from the
  caller alone; `{"remove": true}` also takes the conversation out of the lists
  until the next message. Deleting a message request is this call.
- An archived conversation that is not muted comes back to the inbox when a new
  message arrives. The sender's own archive is left alone.

`GET /conversations?folder=inbox|archive|requests` pages by most recent
activity. The inbox's first page starts with the pinned conversations, highest
rank first.

## 5. Who can start a conversation

Settings (`GET` / `PATCH /v2/chat/settings`):

| field | values | default |
|---|---|---|
| `allow_incoming` | `all`, `following`, `none` | `following` |
| `accept_requests` | boolean | `true` |
| `allow_group_invites` | `all`, `following`, `none` | `following` (§13.3) |

When a direct conversation is created, the recipient's settings decide:

- the sender is inside `allow_incoming` (`all`, or `following` and the
  recipient follows the sender) → the conversation is accepted for both;
- otherwise, with `accept_requests` → it lands in the recipient's **message
  requests** (`me.accepted = false`);
- otherwise → `403 CHAT_NOT_ACCEPTING`.

A sender cannot send requests while their account is under 72 hours old **and**
their community trust level is 0 (`403 CHAT_NOT_ACCEPTING`); they can still
message people who follow them. Each user may start at most 20 requests a day
(`429`). Acceptance is final: unfollowing later does not send a conversation
back to requests.

While a request is pending:

- the requester may send at most 3 messages, each plain text with no links or
  an official sticker; no photo and no context card (`403 CHAT_REQUEST_LIMIT`),
  and an edit may not add a link. A sticker is allowed because it comes from a
  curated set and carries nothing the sender wrote or uploaded;
- neither side can pin (`403 CHAT_REQUEST_LIMIT`);
- the requester sees `peer_read_seq = 0` and receives no `read_outbox`, and
  neither side sees typing;
- the recipient accepts with `POST /conversations/{id}/accept` or by replying;
  after acceptance the requester learns the read position.

A block in either direction (community, `PUT /users/{id}/blocking/{target}`)
refuses creating the conversation, sending, editing, reacting and pinning
(`403 CHAT_BLOCKED`, without saying which side blocked), and typing stops
reaching the other side.

## 6. Messages

- `POST /conversations/{id}/messages` answers `201`. `seq` numbers the
  conversation's messages from 1 with no gaps.
- `client_message_id` (a UUID the client makes up) makes a send idempotent:
  resending it returns the first attempt's message and writes nothing. It comes
  back on the sender's own copy only.
- Replies: `reply_to_seq`, optionally `reply_quote` `{text, offset}` quoting part
  of the replied message; the server checks the quote is really there and
  attaches its entities. Messages carry a `reply_to` preview (text cut to 120
  UTF-16 code units). `deleted: true` with empty text means the original is
  gone for the caller: deleted for everyone, or hidden or cleared by the
  caller themselves. When a message is deleted for everyone, the quotes other
  messages took from it are removed too, and those messages get an
  `edit_message` update.
- Photos: upload the bytes first with `POST /v2/chat/images` (multipart, one
  part named `file`; 20 a minute) and send the returned `image_hash` as
  `media {type: "photo", image_hash}`. Width, height and thumbhash come from the
  image service, not the client. Every `media` the server sends carries `url`,
  the full address of the image, and a conversation's photo comes with
  `photo_url`: show those and never build an address from a hash. A
  conversation is the same on every site and app, so no site's own image host
  is the right one to guess. The `message` preset has no size variants; use
  width, height and thumbhash for layout and the placeholder. An album is
  several photo messages sharing a `media_group_id`. Chat stores its photos under its own image client (preset
  `message`) and pings their references daily: image-service reference pings
  are scoped to the uploading client, so a photo uploaded through a site's own
  image client would not be kept alive by chat.
- Stickers (since 1.2.0): send `media {type: "sticker", image_hash}` with the
  `image.hash` of a sticker in a published official pack of `/v2/sticker`
  (`official=true`); any other hash is `400 VALIDATION_FAILED` on
  `media.image_hash`. Nothing is uploaded. The message comes back as
  `media {type: "sticker", image_hash, width, height, thumbhash, url}`: the same
  shape as a photo, with `url` always set and pointing at the 320px variant;
  width and height are the original's, so use them for the aspect ratio. Show
  it without a bubble. A sticker message carries no text, entities,
  `media_group_id` or context card (each is `400`), and cannot be edited
  (`400`). It may reply and be replied to; a reply to it has
  `reply_to.media_type: "sticker"` and empty text. There is no pack id or emoji
  on the message: packs change, the hash does not. Chat reads the official
  set through the gateway (`KUN_CHAT_STICKER_API_KEY`, an application key;
  without it a sticker send is `503 SERVICE_UNAVAILABLE`) and holds it for up to
  30 minutes, so a newly published sticker can take up to 5 minutes to be
  accepted. Chat does not ping sticker references: the sticker site's own
  client keeps them alive, so a sticker whose pack is withdrawn can stop
  loading in old messages.
- `context {kind, id, title, url}`: a card for the page a conversation is about.
  The URL must be https on one of the calling client's hosts; `site` is set by
  the server.
- `silent: true` delivers without a notification sound.
- Sending marks everything read for the sender.
- Limits: 30 messages a minute per user (`429` with `Retry-After`).

Editing (`PATCH /messages/{id}`): own messages, within 48 hours
(`409 CHAT_EDIT_WINDOW_CLOSED`).

Deleting (`POST /conversations/{id}/messages/delete {seqs, for_everyone}`):

- `for_everyone: true` — own messages only (`403 CHAT_NOT_PERMITTED`), with no
  time limit. The content is erased and the row stays as a tombstone, so `seq`
  stays gapless; reactions go with it. Tombstones are not listed.
- `for_everyone: false` — hides any visible messages from the caller alone.

Reactions (`PUT /messages/{id}/reaction {reaction}`): one per person per
message; a different key replaces it, `null` removes it. The vocabulary is
`GET /v2/chat/reactions`, the forum's set (Telegram's defaults), stored as keys;
§14 has the whole set.

Pins (`PUT` / `DELETE /conversations/{id}/pins/{seq}`): several messages can be
pinned; pinning posts a `message_pinned` service message. 10 pin changes a
minute per user. `GET /conversations/{id}` carries `pinned_seqs` and
`pinned_messages`, the messages themselves in the same order (most recently
pinned first, at most 100, as the caller sees them), so a pinned bar can show
a message that is not in the loaded page.

## 7. Sync: the update stream

Every change that concerns a user is written to that user's **update stream**,
numbered from 1 with no gaps (`update_seq`). The stream is the source of truth;
realtime pushes only speed it up.

1. On load: `GET /v2/chat/state` → `last_update_seq` and unread counts; load the
   conversation list.
2. On every update received: if `update_seq == local + 1`, apply it; if it is
   `<= local`, it was already applied; if it is bigger, there is a gap — wait
   half a second for the missing ones, then `GET /v2/chat/updates?after=local`.
3. On reconnect or when the page returns to the foreground:
   `GET /v2/chat/updates?after=local`.
4. `too_long: true` means the position is older than the kept stream (30 days):
   reload the conversation list and state.

`GET /v2/chat/updates` returns the updates together with the messages
`new_message` / `edit_message` name (as the caller sees them now), the
conversations they name, and the users involved.

| kind | data | who gets it |
|---|---|---|
| `new_message` | `{seq}` | every member, the sender included |
| `edit_message` | `{seq}` | every member |
| `delete_messages` | `{seqs}` | every member |
| `message_reactions` | `{seq}` | every member |
| `pinned_messages` | `{seqs, pinned}` | every member |
| `read_inbox` | `{max_seq, unread_count}` | the reader (their other devices) |
| `read_outbox` | `{max_seq}` | the senders of the newly read messages |
| `dialog` | the changed fields: `accepted`, `muted_until`, `archived`, `pinned_rank`, `marked_unread`, `draft` | the member |
| `hide_messages` | `{seqs, unread_count}` | the member |
| `clear_history` | `{through_seq, removed}` | the member |
| `member` | `{user_id, action}`; `action: "deleted"` when an account is erased | the other person |
| `group_joined` | `{accepted, by_user_id}`; `accepted: false` = only invited | the one who joined or was invited |
| `group_left` | `{reason}`: `left`, `removed`, `banned`, `dissolved` | the one who is out |
| `mention` | `{unread_mention_count, seq}`; without `seq` a mention was deleted | the one mentioned or answered |

Everything else that happens in a group is in the group's own stream (§13.4).
A kind the client does not know is skipped, its number counted.

## 8. Realtime

`POST /v2/chat/realtime-token` → `{token, expires_at, url}`. Connect a
Centrifugo client (official JS and Dart SDKs) to `url`
(`wss://api.nextmoe.dev/connection/websocket`) with the token, and fetch a new
one from the same endpoint when the SDK asks for a refresh. A token can open a
connection for 60 seconds, and the connection then lasts 15 minutes unless
refreshed (`expires_at`). Reconnecting with an older token answers `109 token
expired`, on which the SDKs call `getToken` by themselves: give them `getToken`,
and never keep a token to reconnect with. The connection is subscribed to the
caller's own channel on the server side, and with `{"groups": true}` in the
request to the channels of the caller's groups; the client never names a
channel.

Each push is one of:

```json
{"type": "update", "update": {…}, "message": {…}, "reactions": […]}
{"type": "typing", "conversation_id": "12", "user_id": "34"}
```

An `update` push carries the same update the sync face would return;
`new_message` and `edit_message` pushes also carry the member's own view of the
message (left out for a member who hid or cleared that message), and
`message_reactions` pushes carry the member's view of the counts.
Pushes are best effort — apply them with the rule in §7 and a lost one is
recovered from the stream.

Typing: `POST /conversations/{id}/typing` while the user types, at most every
5 seconds; receivers drop the indicator after 6 seconds without a repeat.
Typing is never stored and spends no update number.

## 9. Reports

`POST /messages/{id}/report {reason, note?}` — reasons `spam`, `harassment`,
`sexual`, `violence`, `illegal`, `other`. Only someone else's message. Chat
keeps a snapshot of what the reporter could see (the message and up to 10
before it); reporting is consent to disclose them. A second report of the same
message by the same person returns the first.

Reports are forwarded to trust's unified inbox under the site they were filed
on, as subject kind `chat_message` (subject id = message id), with the snapshot
in the context note. Chat relays for every site, so its trust client is a
forwarder (in trust's `KUN_TRUST_FORWARDER_CLIENT_IDS`). Forwarding is on for
kungal, moyu and letmoe since 2026-12-25; a report filed on a site that has not
registered the kind is refused by trust and marked `failed`, which is not
retried. Moderators see only
reported snapshots; there is no face for reading anyone's conversations.

Trust's decision comes back to `POST /trust/callback` on chat (internal only,
signed with `X-Trust-Timestamp` / `X-Trust-Signature` like every trust
callback), so each site registers `chat_message` with callback
`http://chat:9285/trust/callback`, the secret chat holds in
`KUN_TRUST_CALLBACK_SECRET`, and `notify_on_dismiss` on.

| trust action | chat does | open reports of the message |
|---|---|---|
| remove (2) or hide (1) | deletes it for everyone, exactly as its sender could: tombstone, quotes of it removed, `delete_messages` to every member | `removed` |
| none (0) | nothing | `dismissed` |

Hide is a removal because a conversation has nothing to restore a hidden
message into. A removal is final: a later dismissal leaves `removed` in place,
and a removal after a dismissal replaces it. Resolved reports are never
forwarded again.

A group itself is reported with `POST /conversations/{id}/report {reason, note?}`,
for its name, description, photo or purpose, and again once a report was
decided, since a group can change: subject kind `chat_group`
(subject id = conversation id), same callback, and each site registers it the
same way. Remove or hide suspends the group (§13.7); none dismisses.

## 10. Account deletion

Chat consumes the deleted-accounts feed hourly (consumer `chat`). For each
erased account every message it sent is deleted for everyone (erased, kept as a
tombstone), its reactions, drafts, hidden marks, update stream and settings are
removed, and it leaves its conversations; the others get `delete_messages` and
`member {action: "deleted"}`. A conversation nobody is left in is removed.
The account's words are erased from every report snapshot, its own reports lose
their note, and the quotes other messages took from its messages are removed.
This differs from Telegram,
which keeps a deleted account's messages; it matches community's purge. A group
whose owner is erased passes to its longest-serving administrator, or member if
it has none.

## 11. Retention

Messages are kept until deleted. The update streams, a user's and a group's,
keep 30 days; a group's admin log keeps 90.

## 12. History from kungal and moyu

`cmd/import-chat` copies the old sites' direct messages into chat, so a pair
that talked on kungal or moyu finds that history in their one conversation.
It reads the forum's and moyu's `chat_*` tables and writes through the same
service code a send uses.

- One conversation per pair. A pair that talked on both sites gets both
  histories interleaved by time (9 pairs in production), which is why both
  sources are imported in one run before any site opens chat.
- Both people are accepted: a history is consent. Messages keep their time,
  edited mark and origin site; recalled or deleted ones become tombstones;
  moyu replies point at the new `seq`; moyu reactions map onto the vocabulary
  and unknown ones are dropped. Read positions come from kungal's read
  receipts; moyu kept none, so its messages count as read.
- Markdown becomes text and entities. Uploaded images are fetched from the
  image CDN and re-hosted through chat's image client, so
  `KUN_CHAT_IMAGE_CLIENT_*` must be set; stickers
  (`![sticker](/image/<hash>_320)`) keep their hash; an image hosted elsewhere
  becomes a `[图片]` link. An album of photos from one old message shares a
  `media_group_id`.
- Pairs with a deleted account are left out: the purge would erase them.
- Every message is keyed by its source (`chat_import_message`), so a re-run
  imports only what is new. The first import writes no updates; a later run
  (a sweep while a site is cutting over) appends and announces what it adds.
  A pair that has already talked natively in chat is left out
  (`ErrNativeHistory`): old messages cannot go in before existing ones.

Run it with the chat container's environment on `dokploy-network`, not in the
chat container's network namespace: that namespace dies when chat is
redeployed, which stranded the first production run mid-way. Without `-apply`
it only prints the plan. The production import ran on 2026-09-27: 2,684 pairs,
11,763 messages (517 of them tombstones), 419 photos re-hosted, 164 stickers,
1 external image; 4 photos were already gone from the image service and were
dropped.

The import predates the sticker type and stored those 164 stickers as photos.
`import-chat -stickers` (with `KUN_CHAT_STICKER_API_KEY`; dry run without
`-apply`) turns an imported photo into a sticker when its hash is in an
official pack and it stands alone: no text, no album, no card. On 2026-11-08
that matched 122 of them; the other 42 shared a message with text or an album,
which a sticker message cannot carry, so they stay photos. It writes no
updates: clients see the change the next time they load the history.

## 13. Groups (since 1.3.0)

Up to 10,000 members, and one set of rules at every size. Nothing about a group
is screened by a machine: groups can only be seen signed in, and are kept in
order by their administrators and by reports.

### 13.1 Asking for groups

A client that handles groups says so; one that does not is shown none, so an old
app keeps working and simply lacks them.

- `?groups=true` on `GET /state`, `/updates`, `/conversations` and
  `/conversations/{id}`.
- `{"groups": true}` in the body of `POST /realtime-token`.

Without it groups are missing from lists and counts, a group's detail is `404`,
and the connection gets no group pushes. The caller's own stream still carries
`group_joined`, `group_left`, `mention` and `dialog` updates that name a group,
because its numbers may not have gaps.

### 13.2 The conversation

`kind: "group"`, with `title`, `about`, `photo_url`, and a `group` object that is
`null` on a direct conversation:

- `visibility`: `private` (by invitation only) or `public` (listed in
  `GET /groups`; anyone signed in can join, or ask to with
  `join_requires_approval`). Only the owner changes it. **Making a group public
  shows its history to whoever joins**, unless `history_visible_to_new_members`
  is off: say so before saving.
- `handle` (since 1.5.0): the name in a public group's address, or `null`. 3-32
  letters, digits and underscores, starting with a letter; case is ignored. Only
  the owner sets it; an empty one gives it up, and so does making the group
  private. A taken one, and one kept for the sites (`kungal`, `official`; only a
  site administrator may give those out), is `409 CHAT_HANDLE_TAKEN`.
  `GET /groups/{id}` takes the handle or the conversation id and answers the
  preview. Each site builds its own address, such as `/groups/{handle}`. A
  changed handle stops working at once and anyone may take it: say so.
- `permissions`: what plain members may do. Administrators may do all of it.
- `slow_mode_seconds`, `new_member_limits` (no photos or links in a member's first
  10 minutes; on by default), `suspended`.
- `features.typing` and `features.read_by`: off above 100 members. Show the
  controls by these flags, never by counting members.

`members` in the detail lists only the owner and the administrators. `me` adds
`notification_level`, `unread_mention_count`, `restricted_until`, `next_send_at`.
`peer_read_seq` is the furthest anyone else has read (since 1.4.0): a message of
the caller's at or below it has been read by somebody, which is the double tick.
It moves live with `{"type": "group_peer_read", "conversation_id", "user_id",
"max_seq"}` on the group's channel: skip it when `user_id` is the caller, else
keep the larger. A message by someone else says the same about everything before
it. Above 100 members the push comes at most every 2 seconds.

`me` and each member carry `tag` and `admin_rights` (13.7), and a message the
`sender_role` and `sender_tag` to show beside the sender's name. `me.member:
false` is a site administrator looking from outside (13.7).

`GET /conversations/{id}/members` pages the members, and with `q` finds up to 20
by name for completing a mention. Offer the senders already on screen first and
ask the server for the rest.

### 13.3 Getting in and out

- Creating (`POST /conversations`) needs `may_create_group` from
  `GET /state?groups=true`; hide the entry point otherwise. It follows the
  permission `chat.group_create`, which creators and above hold. One person can
  own 20 groups and be in 200.
- Inviting (`member_ids`, `POST /conversations/{id}/members`) answers for each
  person: `added`; `invited`, when their `allow_group_invites` does not let the
  caller add them, and the group then waits in their message requests until they
  `accept` or `clear-history {"remove": true}`; or `refused`. Someone only
  invited is not counted, and cannot read the group.
- Links: `POST /conversations/{id}/invite-links` answers a `code`, never an
  address: each site builds its own, since a group opens on every site.
  `GET /invites/{code}` previews and `POST /invites/{code}/join` joins. Both need
  a signed-in user.
- Joining answers `joined`, or `requested` when an administrator decides. The
  administrators' connections get
  `{"type": "group_join_requests", "conversation_id", "count"}`; the one let in
  gets `group_joined`. A refusal is not told.
- While very many people join one group at once, joining can answer `429` with
  `Retry-After` after a few seconds of waiting: messages go first. Try again
  then; the same link or button works.
- The service message says how someone came: `members_added` (added by the
  sender), `joined_by_link` (by a link, also when an administrator let them in),
  or `member_joined` (since 1.3.1: from the directory, or by accepting an
  invitation).
- On `group_joined` with `accepted: true`, fetch the conversation once. Open
  connections are already subscribed.
- On `group_left`, drop the conversation. Its `reason` is what to tell the user.
  From then on every call about the group is `404`.
- The owner cannot leave: they hand the group over (`PUT …/owner`) or dissolve it
  (`DELETE /conversations/{id}`), which erases its messages and cannot be undone.

### 13.4 The group's update stream

Each group has a stream of its own, numbered from 1 with no gaps, position in
`group.last_update_seq`. `GET /conversations/{id}/updates?after=` reads it. A
realtime push carries the same objects, one or several:

```json
{"type": "group_updates", "conversation_id": "12",
 "updates": [{"object": "group_update", "update_seq": 881, "kind": "new_message",
              "data": {"seq": 640}, "message": {…}, "last_message": null,
              "omitted": false, "created_at": "…"}],
 "users": […]}
```

**An update carries all it takes to apply it. Applying one never makes a
request**, neither `/state` nor the conversation: in a group of thousands one
message would come back as thousands of requests.

| kind | data | also carries |
|---|---|---|
| `new_message`, `edit_message` | `{seq}` | `message` |
| `delete_messages` | `{seqs}`, at most 100 | `last_message`: the group's newest message now |
| `message_reactions` | `{seq, user_id, reaction}`; `reaction: null` = taken back | `reactions`: the counts now |
| `pinned_messages` | `{seqs, pinned}` | `message`: the pinned one |
| `member` | `{user_id, action, role, member_count}`, and `group` when `features` changed; `action`: `joined`, `left`, `removed`, `role_changed`, `rights_changed`, `tag_changed` (these three with `tag`, the first two with `admin_rights`), `deleted` | |
| `conversation` | what changed of `title`, `about`, `photo_image_hash` + `photo_url`, `member_count`, `group` (whole); or `{deleted: true}` | |

- `{"type": "typing"}` comes on the group's channel too, to the one typing as
  well: leave the caller out.
- A push goes to everybody unchanged. `reacted` in it is always false: the caller
  reacted when `data.user_id` is theirs. The sender's `client_message_id` is in
  it, so a pending copy can be matched.
- `message` is `null` when it has been deleted since.
- Above 200 members nobody's joining or leaving is announced, in the stream or by
  a service message; `conversation {member_count}` comes at most every 10
  seconds.

### 13.5 What a client does

1. Per group, remember the last `update_seq` applied.
2. **The open group**: apply an update when it is the next one. On a gap wait half
   a second, then a random 0 to 3 seconds, then read the stream from the last one
   applied. The random part matters: a lost push is missed by everyone at once.
3. **Any other group**: take the newest update for the preview and the counts, and
   let gaps be. The server may send such a client only some of the updates.
4. Read the group's stream when it is opened, every 60 seconds while it is open,
   and after reconnecting. `too_long`: drop the loaded messages and load the
   newest page.
5. The badge: `GET /state?groups=true` answers `groups`, one entry per group with
   what a list row needs. Count from there: a new `message` by someone else adds
   to `unread_count` how far its `seq` is past the last one known, which is one
   unless updates were let go; the next `/state` puts right what joining notices
   and deletions made of it. `mention` and `group_read` carry the new numbers. A
   group lights the badge when it is not muted and has an unread mention, a manual
   mark, or, with `notification_level: "all"`, anything unread. Ask for `/state`
   again only on opening the page, on reconnecting, and at most once a minute on
   returning to it. A group that is not in a loaded list page is shown from its
   entry too.
6. After reconnecting, read the caller's own stream, `/state` and the first page of
   the inbox, a random 0 to 5 seconds later.
7. Report reading at most every 15 seconds per group, every 1.5 where
   `features.read_by` is on, and when leaving it, hiding the page or closing it. A
   manual unread mark is cleared by reporting any position: do so on opening a
   conversation that carries one, and send what is pending before setting one. The caller's other connections get
   `{"type": "group_read", "conversation_id", "last_read_seq", "unread_count",
   "unread_mention_count"}`, which has no number and is not in any stream.
8. The mention button: `GET …/mentions` lists where, `POST …/mentions/read` clears
   single ones. Reading past a mention clears it as well.

A test every client should have: feed it 100 group updates of all kinds and
assert that it made no request.

### 13.6 Members who cannot see the history

With `history_visible_to_new_members` off, someone who joins sees nothing older
than their `visible_from_seq`. A push is shared by all, so it leaves out any
message older than the strictest member's: the update has `omitted: true` and no
message, and a reply has `reply_to.omitted: true`, no text and no `reply_quote`.
Reading the stream or the messages leaves out only what the caller may not see.

On `omitted`, in this order:

1. older than the caller's `visible_from_seq`: say it is from before they joined;
2. a reply preview, a pin or the newest message that is already loaded: use that;
3. otherwise, and for an edit: only in the open group and for a message that is
   loaded or on screen, fetch it (`GET …/messages?around_seq=`) after a random 0
   to 3 seconds, several at once.

The setting concerns people who join from then on. Members keep what they had, in
both directions. In a group whose history was always open nothing is ever
omitted.

### 13.7 Keeping order

| who | may |
|---|---|
| owner | everything, and alone: visibility, the handle, handing over, dissolving, acting on administrators |
| administrator (at most 20) | what their `admin_rights` say; exempt from slow mode and permissions |
| member | what `permissions` allow, and delete their own messages |
| site administrator (`chat.group_moderate`) | everything above, over the owner too, in any group and without joining it |

- `admin_rights`: `change_info`, `delete_messages`, `ban_members`, `invite`, `pin`,
  `manage_tags`, `add_admins`. `PATCH …/members/{user_id} {role: "admin",
  admin_rights}` appoints; without `admin_rights` it gives all but `add_admins`. An
  administrator who may add others gives only rights they hold, and takes none
  away.
- `tag` (at most 16 characters) is set by the owner or with `manage_tags`; on
  oneself it needs `permissions.edit_tag`. One that reads like a title the person
  does not hold is refused. It goes when they leave.
- A site administrator outside a group gets `me: {staff: true, member: false}`.
  They get no pushes: read the update stream every few seconds while it is open.
  **A private group's messages stay closed to them** (`403`): they see its
  profile, members and log, and can remove, ban, suspend, hand over or dissolve,
  not read. `GET /groups?all=true` lists every group for them. What they do is in
  the group's log with `data.staff`. Taking out an owner passes the group to the
  longest-serving administrator, else member.
- `PATCH …/members/{user_id} {restricted, restricted_until}` stops someone from
  sending, reacting and renaming; they get a `dialog {restricted_until}` update.
  It outlasts leaving and coming back.
- `POST …/bans` removes someone and keeps them out by every route; `delete_hours`
  (up to 168) also deletes what they sent lately.
- Every such act is in `GET …/admin-log`, for administrators. `group_changed`
  carries `data.changes`, a list of `{field, from, to}` (since 1.5.0; entries
  from before have only a coarse `data.fields`). `field` is the setting's name in
  the group object, `permissions.pin` for a permission, or `title`, `about`,
  `message_ttl_seconds`, and `photo`, where `from` and `to` only say whether
  there was one.
- `PUT /groups/{id}/suspension` suspends a group, as a decided report does. A
  suspended group can be read and left, nothing else, and is not listed.
- A group message can only be deleted for everyone; hiding one from oneself alone
  (`for_everyone: false`) is `422`. Clearing one's own history works.
- `CHAT_SLOW_MODE` carries `Retry-After`: count down from it, there is no need to
  ask for `next_send_at`. It is how a client learns of a slow mode switched on
  after the caller last sent.
- A person who blocked the sender is not told of their mentions. The messages
  themselves are not filtered: collapse them on the client.
- Limits: 20 messages a second in a group, 20 mentions in a message, 50 calls a
  day that invite people (creating a group with `member_ids` included), 30 joins
  an hour, 60 changes to a group in 10 minutes and 10 for a plain member.

## 14. More on messages (since 1.4.0)

These work in direct conversations too, except where noted.

- **Reactions.** `GET /reactions` still answers the usual 33;
  `?all=true` answers Telegram's whole animated set, over 600, with `category`,
  `keywords`, `image_url` (the animation, about 50 KB) and `still_url` (about
  3 KB: show this one in a picker). A message can carry any of them either way.
  A key outside the 33 is the emoji itself: **show a key you do not know as it
  is**. `reactors` names who reacted while they are at most three;
  `GET /messages/{id}/reactions` lists everybody.
- **Answers.** `reply_count` on a message; add one when an answer to it arrives.
- **Search.** `GET /conversations/{id}/messages/search` by `q`, `sender_id`,
  `reply_to_seq` or `media=photo|link`, together if need be, newest first.
- **Forwarding.** `POST /conversations/{id}/messages/forward
  {from_conversation_id, seqs}`, up to 50, into the conversation of the path.
  `forward_from` names who wrote the message first, and the group when it is a
  public one. Nobody mentioned in it is told.
- **Links.** A site links to a message as it likes, from the conversation's id and
  the `seq`; someone not in the group gets `404` and can be shown
  `GET /groups/{id}` instead.
- **Polls.** `poll {options, multiple, anonymous, closes_at}` when sending; `text` is
  the question, so a client without polls still shows it. `PUT
  /messages/{id}/vote {options}` answers, `[]` takes it back. Changes come as
  `edit_message` updates with no `edited_at`, several votes in one. **A group push
  has `chosen: []` for everybody: keep the caller's own.** Not editable, not
  forwardable.
- **Later.** `POST /conversations/{id}/scheduled {…, send_at}`; what cannot be sent
  when its time comes stays in the list with `failed_reason`.
- **Without a sound.** `silent: true` when sending or scheduling.
- **Self-deleting.** `PUT /conversations/{id}/message-ttl {seconds}`: a day, a week
  or 30 days, for messages sent from then on. They go like any deleted message,
  within a minute of `expires_at`.
- **Saved messages.** `PUT /direct/{own id}` opens the conversation someone has with
  themselves; `peer_id` is their own id.
