# Community Service — S2S contract

> The community primitive (`cmd/community`, database `kun_community`) is a
> multi-tenant discussion service whose only unit is a **thread**; an anchor
> decides the three shapes (board topic / entity-resource comments / feedback
> with a status flow). Design truth: `refs/docs/nextmoe-draft/11-community-primitive-design.md`.
> The machine-readable contract is `openapi.yaml` (code-first, exported by
> `cmd/gen-openapi -community`); this page is the human companion — authentication,
> tenancy, user context, and the trust/moderation semantics the spec cannot state.

## 1. Surface & transport

- Code-first OpenAPI 3.1 via Huma on Fiber v3. House envelope on every response:
  `{ "code": 0, "message": "成功", "data": … }`; errors use the same envelope
  with a non-zero `code` and the appropriate HTTP status.
- A response list is never null: an empty one is `[]`, and an optional one
  (`header_image_hashes`) is left out. Only a field the spec marks nullable is
  ever null. Requests may still send null for a list.
- Base path `/api/v1/community`. Bind port **9282** (`KUN_COMMUNITY_PORT`).
- Production base URL: `http://community:9282` for a backend on
  `dokploy-network`, `https://api.nextmoe.dev` for one on another server. Both
  take the same credentials. It is a server-to-server face either way: the
  secret, and the user ids a caller asserts, never belong in a browser or an app.
- `GET /openapi.json` (unauthenticated) serves the live spec; `GET /healthz`.
  Neither is routed publicly, nor is `/trust/callback`.
- Migrations are NOT run at startup — `cmd/migrate community` is the single entry
  point against `kun_community`.

## 2. Authentication & tenancy

- **S2S Basic auth**: `Authorization: Basic base64(client_id:client_secret)`
  against the OAuth client registry. The client must be bound to a site; the
  caller is a site BFF, not a browser.
- **Tenant `site` is derived, never on the wire.** It comes from the
  authenticated client's binding: `oauth_clients.community_site` when it is set,
  and `oauth_clients.catalog_site` otherwise. A client with neither is refused on
  every path (`403`), before routing: any developer can register a client, and the
  binding is what tells a site from an application. This makes a client unable to
  act outside its own site. Trust binds its site by the same rule, so a site's
  comment walls and its report queue are always one tenant.
- **Why community has its own binding.** `catalog_site` names the site a client
  files CATALOG CLAIMS under, and two properties can share that identity while
  being separate communities: moyu and the kungal forum are both
  `catalog_site=kungal`, and moyu's binding is load-bearing for its claims. While
  community read that column, the two sites shared one tenant, where the anchor
  id was the only separation (1,992 of moyu's 2,040 commented page ids already
  existed as a forum anchor, 490 of them carrying forum posts) — and every
  tenant-wide face answered the other site's rows: the post feed, both searches,
  the unread total behind a notification badge, per-author post counts, and
  `POST /authors/{id}/purge`, which would have scrubbed a user's forum comments
  when moyu deleted their account. `community_site` separates them at the
  tenant, which is the only place a filter cannot be forgotten. Set it with SQL
  (`UPDATE oauth_clients SET community_site = '<site>' WHERE id = '<client_id>'`)
  — it has no admin face, like `catalog_site` — and set it **before** the site
  writes its first thread: changing it later strands every row under the old
  tenant.
- **User context is BFF-supplied.** Per-user identities (`author_id`, `user_id`,
  `flagger_id`, `responder_id`, `decided_by`) travel in the request body: the BFF
  has already authenticated the user against the shared session (OIDC), and
  community trusts that assertion. Community never reverse-connects to the main
  DB or the IdP.

## 3. Read faces (embed-first)

- `GET /comments?anchor_kind=&anchor_id=` — an anchor's comment wall: its single
  comments thread (invariant 4) with the first page of posts, keyset by
  `post_number` like every other post page (the embed read-first-screen; Coral
  story model). Until someone comments there is **no thread**, and the face says
  so: `thread` is absent and `posts` is empty. It reads; it never writes.
  - **`sort`** — `oldest` (default, `post_number` ascending), `newest`, or
    `top` (most likes, ties newest first). `top` orders on a mutable key, so a
    post can move between pages while a caller pages through it. Page with
    **`cursor`** = the previous `next_cursor`; a cursor is bound to the sort
    that minted it (another sort's is a `400`). Under `oldest` the cursor is the
    bare `post_number`, which the older **`after`** parameter also takes, so a
    caller that predates `sort` keeps working; `after` with any other sort, or
    beside a `cursor`, is a `422`.
  - **`roots_only=true`** lists top-level posts only (`root_post_id` absent),
    each with **`reply_count`** — its **visible** replies. **`reply_preview=n`**
    (1–5, needs `roots_only`) adds each listed root's first `n` replies,
    oldest first, as one flat **`reply_previews`** list the site groups by
    `root_post_id`. The rest of a root's replies come from
    `GET /posts/{id}/replies?after=` (keyset by `post_number`, oldest first;
    the id-addressed guard; a reply's id is a `422`). Both return replies of
    **every status**, like the wall itself: a site drops other users' held
    posts, or held content leaks. So `reply_count` and what `/replies` returns
    can differ; a site stops offering more when `/replies` has no
    `next_cursor`, not when it has shown `reply_count` replies.
  - **`pinned_posts`** — on the first page only (no cursor, no `after`), the
    calling site's pinned comments, newest pin first: visible posts only,
    normally at most 3, but a restore or a merge can leave more, and all are
    listed. They also appear in `posts` at their own place, on whatever page,
    carrying `pinned_at`, so a site that renders the pinned block above the
    list drops them from the list by id or by `pinned_at`. Pins are per
    **site** — see §5.
  - Statuses are as before: every post comes back whatever its status, and a
    tombstone says who removed it in **`delete_source`** — `author`,
    `moderator`, `review` (a rejected queue item), `trust` (a trust
    disposition that removes it) or `purge`. A tombstone from before
    community 1.4.0 carries none: a rejected review item next to one does not
    say who removed it, since a rejection also landed on posts their author
    had already deleted.
- `POST /comments/resolve` — **deprecated**, kept only until the consuming sites
  move off it. Same first screen, but it *get-or-creates* the thread, so a page
  view mints a row: 110,918 of kungal's 114,070 comments threads were minted by
  a view and hold nothing at all. Read with `GET /comments`, write with
  `POST /comments` (§4).
- `GET /threads` — the site's threads of a `kind`, newest-activity first, keyset
  (`cursor` opaque). An **optional anchor filter** (`anchor_kind` + `anchor_id`)
  narrows the page to a single anchor within the tenant — the resource-detail
  feedback-wall read path. It is generic across kinds (a per-anchor comments or
  topic listing benefits too), site-scoped, and keyset-paginated like the
  unfiltered listing. A real anchor id is never empty, so an empty `anchor_id` is
  the "no filter, whole site" sentinel. Each listed thread also carries its
  **opening post's** `opening_status` + `opening_author_id` (the post_number=1
  status/author; absent for an empty comments thread) so an embed can hide an
  opening post that must not leak its title — a **held** (TL0 first-post) opening
  post is visible only to its author, a **self-deleted** (tombstoned) one is
  gone. The thread's own `status` stays `open` in both cases (the moderation
  state lives on the post), so the list cannot filter on `status` alone; the
  fields are populated only on this list read, not on a thread detail (which
  already carries the opening post in its posts page). The listing takes a
  **`sort`** — `activity` (default: last activity), `created` (newest thread) or
  `posts` (most replies) — and a cursor is bound to the sort that minted it
  (replaying one under another is a `400`). An `activity` cursor keeps its
  original two-part shape, so cursors held by callers that predate `sort` still
  work; `posts` orders on a mutable key, so a row can move between pages while a
  caller pages through it. **`has_posts`** keeps only threads holding at least
  one post. **`board_id`** narrows a topic listing to one board (with
  **`subboards=true`**, the board and its sub-boards) and replaces the anchor
  filter for boards — sending both is a `422`, as is a `board_id` on a kind other
  than topic; a board of another site is a `404`. **`pinned`** is `any`
  (default), `only` or `exclude`: on a board both board and site pins count as
  pinned, on the site listing only site pins do, so a site page reads
  `pinned=only` for its banner topics and `pinned=exclude` for the rest, and a
  board page does the same with `board_id`. `only` returns the pinned set as one
  page, newest pin first, and refuses a `cursor` (`400`). A comments thread is
  created by its first *comment*, but the
  deprecated resolve face created one per anchor **view**, so a tenant that has
  been serving pages carries a long tail of empty threads (110,918 of kungal's
  114,070 when the write path changed) and an unfiltered "latest threads" read
  is mostly anchors nobody has spoken about. `GET /threads/{id}` and
  `GET /threads/{id}/posts` — a thread with a page of posts, keyset by
  `post_number` (`after`). Cooked HTML is served for display; the raw markdown is
  included for the editor.
- Every thread view carries **`board_id`** when the thread is a board topic (its
  `anchor_id` as a number) and, while a pin is in force, **`pin_scope`** /
  `pinned_at` / `pinned_until`; a pin whose `pinned_until` has passed reads as
  unpinned everywhere. The post context on feed, search and author rows carries
  the same `board_id`.
- `GET /boards`, `GET /boards/{id}`, `GET /boards/by-slug/{slug}` — see §5.
- `GET /search/posts` and `GET /search/threads` — case-insensitive substring
  search over a post's **markdown source** and over thread titles, 2-100
  characters, optional `kind` filter, newest-first keyset (creation time for
  posts, creation time for threads — a thread-search cursor is a `created`
  cursor and an `activity` one is refused). Posts search the source, not the
  cooked HTML, or `nofollow` would match every post carrying a link. Visible
  posts and live threads only, and a title hit carries the same
  `opening_status` the listing does, so a held opening post does not leak its
  title through search either. `%` and `_` in a query are characters the user
  typed, not wildcards. Both follow the **id-addressed guard**, like `GET /posts`
  and the unread faces: the caller's own site plus catalog-anchored threads.
  Only `GET /authors/*` and the two `/posts/resolve` faces are strictly `site = ?`, so a
  consumer that renders results as its own pages still has to drop anchors it
  does not own from the other four — and a page can arrive shorter than `limit`.
  **Why Postgres and not a search engine**: `pg_trgm` is the only CJK-capable
  index on a stock Postgres here (`zhparser`/`pg_jieba` are not installed and
  `to_tsvector` has no Chinese tokenizer). It accelerates queries of three
  characters or more; a two-character query — very common in Chinese — extracts
  no full trigram and falls back to a scan, which the corpus absorbs: measured
  on production, `ILIKE '%汉化%'` over the live 11k posts / 4.5 MB of text is a
  sequential scan returning 511 hits in **37 ms**, and the corpus grows by a few
  hundred posts a month. An external engine is the scale trigger, not the
  starting point.
- `GET /posts` — the site's newest posts across every thread (the "latest
  replies" face), each carrying its thread context, keyset by **creation time**,
  not id. Filters: `kind`, `anchor_kind` + `anchor_id`, `replies_only` (drop
  opening posts); visible posts only. The id would be the cheaper key and is the
  wrong one — the kungal import gave historical comments fresh ids, so id order
  is import order (measured `corr(id, created_at)` = 0.72). Its tenancy follows
  the **id-addressed guard** rather than the thread listing: the caller's own
  site plus catalog-anchored threads, which are one network-wide conversation by
  design (invariant 1).

- `GET /authors/{id}/posts`, `POST /posts/resolve`, `GET /authors/stats` — one
  author's visible posts with thread context (keyset by post id, `anchor_kind`
  filter), a batch hydrate of <=100 post ids in request order, and visible-post
  counts for <=100 named authors (`kind` / `anchor_kind` filters, `-1` = every).
  All three are site-scoped.
- `POST /moderation/posts/resolve` — the same batch hydrate for a moderator
  reviewing posts: every status comes back (`status` 0 visible / 1 hidden /
  2 deleted), still strictly `site = ?` and <=100 ids. `/posts/resolve` keeps
  dropping hidden and deleted posts because it feeds rendered pages; widening it
  would put hidden posts back on them. kungal's trust review detail needed the
  post a moderator was judging after an action or the AI had already hidden it,
  and an appeal needs it after that too. A site calls this face only behind its
  own moderator check; a purged author's posts come back deleted and empty.
- `GET /authors/top` — the site's most-posted-in authors, most first, with
  `kind` / `anchor_kind` filters and a `limit`. `GET /authors/stats` answers a
  caller that already knows which authors it means; a leaderboard is the question
  no batch of named ids can ask. Ties break on the lower author id, so a page is
  stable between calls.
- **Every post any face returns carries `reaction_count`**, and
  `viewer_reacted` when the request names a viewer (a `viewer_id` query parameter
  on the GET faces, a body field on `POST /posts/resolve`; a request with no
  viewer gets counts and `false`). That includes the one write face that returns
  a post it did not just create, `PATCH /posts/{id}`, whose viewer is the acting
  user in the body — it shipped without the count and answered 0 on a post with
  likes until moyu reported it. The exception is `POST /threads/{id}/posts`,
  where the post was inserted by that same call and 0 is the true count. Without
  a count a site that wanted to render a like count had
  to keep a mirror table of its own beside every post id and dual-write it on
  each toggle — two writes that are not one transaction, drifting from
  `community_reaction` the first time one fails and from
  `community_trust.likes_given/received` (maintained from the same rows)
  permanently.

## 4. Write faces (embed capability set, invariant 11)

`POST /topics`, `POST /feedback` (each opens a thread with its opening post;
a topic opens on a board, a feedback thread on an entity anchor `1..4`),
`POST /comments` (comment on an anchor), `POST /threads/{id}/posts` (reply),
`PATCH /posts/{id}` (author edit, which may mention new users),
`DELETE /posts/{id}` (author self-delete), `POST /posts/{id}/reaction` (toggle),
`PUT` / `DELETE /posts/{id}/reaction` (set / unset, idempotent),
`POST /posts/{id}/flag` (report), `POST /feedback/{id}/status`,
`POST /feedback/{id}/merge`. Capabilities are read/post/reply/edit/delete/react/
report/feedback — NOT a shrunken forum (edit **history** / the version surface,
advanced search, and mod tooling live on the full surface, not here).

#### Open a topic — `POST /topics`

A topic names its board with **`board_id`**. The board must belong to the
caller's site (`404` otherwise) and passes its gates before anything is written:
an archived board takes no topics (`409`), an announcement board takes them only
with **`as_moderator: true`** (`403` otherwise), and `topic_min_trust_level`
refuses authors below it (`403`) unless `as_moderator` is set. The topic's
rating is the higher of the requested one and the board's floor, and the opening
post carries the same. `anchor_id` is the **deprecated** way to name the board —
a board id when it is all digits, a slug otherwise — and exists only so a site
that opened topics on its own string (letmoe's `"main"`) keeps working through
the switch; sending both is a `422`. The key resolves only to a board that
exists: the migration created `main` where topics already hung from it
(production letmoe and letmoe-staging), and anywhere else — a fresh or local
database — a site creates its boards before opening topics, or gets a `404`.

#### Comment on an anchor — `POST /comments`

A comments thread is **born with its first comment**, in the transaction that
writes that comment — the same rule topics and feedback already follow. The body
therefore carries the anchor (`anchor_kind` + `anchor_id`) and the
`content_rating` to stamp on a thread that may not exist yet, not a thread id;
`anchor_kind` must be 1..5, since a board hosts topics rather than a comment
wall. Kind 5 (`catalog_folder`, since 2026-11-07) is a catalog folder's wall,
`anchor_id` = the folder id. Like the other catalog anchors it is network-wide:
one thread shared by every site, under the same global unique as 3 and 4.
Community does not check the folder. A site opens the wall only on a folder that
`GET /v2/folders/{id}` answers, and stops rendering it once that answer is 404
(the owner made it private or deleted it); the thread is left in place. A concurrent first comment loses the insert and appends to the winner's
thread instead (`ON CONFLICT DO NOTHING`, then re-read inside the same
transaction), so an anchor never ends up with two conversations. Everything past
the thread is the ordinary reply path — trust level, sandbox quota, content
check, review enqueue, auto-subscribe — and the response carries the thread as
it stands *after* the write, together with the new post.

#### Retrying a create — `Idempotency-Key` on `POST /comments` and `POST /threads/{id}/posts`

A caller that times out cannot tell whether its write landed, and before this
header a retry after a slow first write posted the comment twice (moyu's BFF
gives up at 8 s). With `Idempotency-Key: <key>` (at most 255 bytes, unique per
site; a UUID per user action is the intended use):

- The first call writes the post and records the key **in the same
  transaction**, so a post and its key are never committed without each other.
- A later call with the same key and the same request answers with **that
  post** — `200`, the same body shape, header `Idempotency-Replayed: true` —
  and writes nothing. The request is the body plus, for a reply, the thread id.
- The same key with a different request is `409`.
- Two calls with the same key that race each other write once: the second to
  reach the write waits for the first to commit, then replays it. If the first
  fails, the second writes.
- A call that failed wrote nothing and recorded no key, so retrying it runs the
  whole write again.
- Keys are scoped to the site (the tenant from §2) and kept for **24 hours**.
- No header means no change: every call writes.

The replayed post is the post as it stands now, so it carries any reactions it
has received since.

#### Post edit — `PATCH /posts/{id}`

Author-only by default: `author_id` (in the body) must match the post's author,
else `403`. The **mod-actor variant** (`as_moderator: true`) skips the author
match: the calling site declares that `author_id` is one of ITS moderators —
community trusts the assertion like every other BFF-supplied identity (§2; the
role tables live at the site) and leaves a structured **audit log** of the action
(post/thread/author/moderator — the minimal audit surface, no table, matching the
review queue's `decided_by` precedent). Either way the body is re-cooked +
re-sanitized at the current `sanitizer_version` and `edited_at` is stamped;
`post_number`, `status`, and `author_id` never move. The post additionally
carries an **`edited_by_moderator`** bookkeeping bit describing the LATEST
edit's actor — a cross-author mod-actor edit sets it, an author self-edit
(including a moderator editing their own post) clears it — so a consuming site
can label "edited (moderation)" distinctly from a plain author edit. Only a
**visible** post is
editable — a held/hidden or tombstoned post returns `409` (a removed post stays
removed; a held post is released via the review queue, not an edit). The TL0
sandbox **per-post content caps apply to the edited body too** (editing is not an
escape hatch out of the newcomer sandbox); the daily create-rate caps do not (an
edit is not a new post).

**Mentions in an edit.** `mention_user_ids` on the edit is every user the
edited body mentions (≤20 a call, the same rules as on a new post). Community keeps,
per post, the set of users it has already told (`mentioned_user_ids`: written
by the post's creation and grown by each edit), and notifies only those not in
it, as kind 2 `mentioned` through an outbox event `post_mentioned`. The set
never shrinks, so taking a mention out and putting it back does not notify
twice. A mod-actor edit of someone else's post notifies nobody and records
nothing: the moderator is not the one speaking. A post announces at most 40
users over all its edits; mentions past that are neither notified nor
recorded, and the edit still succeeds. The set was backfilled from
what the outbox still held when it shipped — `post_created` events (kept 7
days) and kind-2 rows (read ones kept 90 days) — so an edit of an older post
that keeps an older mention can tell that user once more.

#### Post delete — `DELETE /posts/{id}`

Author self-delete by default (`author_id` is a **query param** — the request
stays body-free, matching the artifact service's `DELETE`; it is a non-secret
scalar the BFF already holds); the **mod-actor variant** (`?as_moderator=true`)
skips the author match with the same site-vouched semantics and audit log as the
edit. The post is **tombstoned** (`status=deleted`) with its `post_number`
PRESERVED, so the thread numbering never collapses (invariant 13). This is the
**same terminal state** a moderator `reject` produces — only the actor differs —
and the paths coexist: a post already tombstoned by one is an idempotent no-op
for the others. `posts_count` is **not** decremented: the tombstone still
occupies its number, so the counter (numbers allocated, not live posts) stays
consistent with `highest_post_number`, matching the mod-reject path.

#### Reaction toggle — `POST /posts/{id}/reaction`

The response reports the acting user's new state (`added` — the
`viewer_reacted` a read face would report for them), the post's like count after
the toggle (`reaction_count`, read in the same transaction, the same number a
read face reports), **plus the post's context** — `author_id` / `thread_id` /
`anchor_kind` / `anchor_id` — which the reaction flow resolves anyway for the
trust tallies. The context lets the consuming site fan out its like notification
(recipient + jump target) without a second read; the count lets it render the
click's result without one. The count arrived after the read faces did: until
then a site that had dropped its mirror table had to re-read the post after every
click, which is the round trip the mirror had been saving it.

#### Reaction set / unset — `PUT` / `DELETE /posts/{id}/reaction`

A toggle undoes itself when retried, so a caller that retries after a timeout
turned a slow like into no like. `PUT` (body `{user_id, kind}`) adds the
reaction and `DELETE` (`?user_id=&kind=`, body-free like the post delete) removes
it; repeating either changes nothing. Both answer with the toggle's shape, and
**`changed`** says whether this call moved the state: `false` means the reaction
was already as asked, which is what a retry sees. The trust tallies and the
like notification move only on a change, so a repeated `PUT` credits the author
once. The toggle stays for the callers that use it, and reports `changed: true`.

A reply to a board topic (`POST /threads/{id}/posts`) passes the board's gates
too: no replies on an archived board (`409`), and `reply_min_trust_level`
refuses authors below it (`403`). An author can still edit and delete their
posts on an archived board.

#### Author purge — `POST /authors/{id}/purge`, `POST /authors/{id}/purge/restore`

The compliance purge tombstones every post the author wrote on this site and
blanks its content, and deletes their reactions and the rows §6 lists. In the
same transaction it keeps every row it changed or deleted, as it was, in
`community_purge_archive`, and the service prunes those rows 30 days later.
Until then `POST /authors/{id}/purge/restore` undoes this site's purges of the
author. Posts get their status, content and record of who removed them back, unless
their status has changed since. Deleted rows are reinserted unless the
user has recreated the same row since. The actor ids and event recipients the
purge cleared are put back. The response counts mirror the purge's. The call
returns `404` when nothing is left to restore: the author was never purged here,
the purge was already undone, or it is older than 30 days.

The purge used to keep nothing. On 2026-09-23 the forum purged two users by
mistake; their forum rows came back from a dump that happened to exist and from
dead tuples, and their comments here could not have come back at all. For 30 days, a purged author's content can now be recovered from this
database, as it can for 28 days from the nightly dumps.

Account deletion runs the same purge without a caller. Every hour the service
reads the accounts OAuth has deleted (oauth doc 17 §4, straight from the main
database) and purges each one on every site that has rows for it, then drops
its `community_trust` row. Its cursor is `account_purge_cursor` in this
database, and a failed account stops the run so the next hour retries it. The
archive and the restore above cover these purges too. The account purge also
deletes every follow and every block naming the account, in either direction;
a site's author purge leaves them alone because follows and blocks belong to
the account, not to a site.

### Write-time content pipeline (invariant 6)

Every post body is Markdown. On write it is rendered (goldmark, GFM, raw HTML
escaped) then sanitized against a shared whitelist (bluemonday UGC: scripts /
event handlers / dangerous schemes stripped, links `rel=nofollow`). Both the raw
markdown (`content_raw`) and the cooked HTML (`content_html`) are stored with the
`sanitizer_version` that produced them; a version bump re-cooks stale posts.

### TL0 sandbox (day-1, doc 11 §6 layer 2)

A TL0 newcomer is limited to ≤2 links / 1 image / 2 mentions per post, ≤3 topics
and ≤10 replies per rolling 24h, and their first 2 posts are **held** (created
hidden + enqueued for review). TL≥1 is exempt from the content and daily caps.
Exceeding a cap returns `429`.

## 5. Boards and topic moderation

A **board** is the anchor every topic hangs from (`anchor_kind = 0`, `anchor_id`
= the board id). Boards are per site and nest **one level**: a top-level board
may hold sub-boards, a sub-board holds none. The site owns who may manage them —
community trusts the calling BFF, as it does for every identity (§2), and writes
`actor_id` to the audit log.

| field | meaning |
|---|---|
| `slug` | URL key, unique on the site; lowercase letters, digits and single hyphens, **never all digits** (a numeric key is read as an id) |
| `name`, `description`, `icon`, `color`, `topic_template` | presentation; `icon` is an emoji, icon name or image hash and `color` a palette token, both rendered by the site; `topic_template` is the markdown a composer starts from |
| `parent_id`, `position` | the tree and the order among siblings; a new board goes last |
| `format` | `0` discussion, `1` Q&A (a topic can mark its answer), `2` announcement (only moderators open topics; everyone can reply) |
| `status` | `0` active, `1` archived: everything stays readable, no new topics or replies |
| `content_rating` | the floor for its topics' rating (invariant 12); changing it applies to topics opened afterwards |
| `topic_min_trust_level`, `reply_min_trust_level` | trust level `0..3` needed to open a topic / to reply. Capped at 3 because a staff boost floors staff at TL3 (§7) — a higher gate would lock the site's own moderators out |

**Faces.** `GET /boards` lists the site's boards in display order (each
top-level board followed by its sub-boards); `GET /boards/{id}` and
`GET /boards/by-slug/{slug}` read one. `POST /boards` creates, `PATCH
/boards/{id}` changes only the fields it carries (`parent_id: 0` moves a board
to the top level, an empty text clears an optional field; a board with
sub-boards cannot become a sub-board), `DELETE /boards/{id}?actor_id=` removes a
board only when **no thread names it** — tombstoned topics included — and it has
no sub-boards (`409` otherwise: move the topics, or archive the board). Deleting
a board also removes its anchor subscriptions. `POST /boards/reorder` sets one
parent's order from a list that must name every sibling exactly once (`422`
otherwise), so the result never depends on positions the caller did not see. A
duplicate slug is a `409`; another site's board is a `404` on every face.

**Stats.** Every board read carries `stats`: `topics_count` counts the topics a
reader sees in the listing — live threads whose opening post is visible, so a
held or tombstoned opening drops out — `posts_count` sums those topics'
`posts_count` (numbers allocated, like the thread counter), and
`last_posted_at` / `last_thread_id` / `last_thread_title` name the most recently
active one. A board's stats are its own; a parent does not include its
sub-boards. They are computed from the threads on every read — production held 3
topics when boards shipped, and the aggregate uses a partial index on board
topics. A rollup is the scale trigger, and when it comes it must be filled
by this same aggregate.

**Concurrency.** Opening a topic re-reads its board under a share lock inside
the write, and deleting or re-parenting a board takes an update lock first, so a
topic never lands on a board that was deleted while it was being written.

**Legacy anchors.** Before boards existed a site named its board with a string
of its own. The migration that introduced boards turned each such string into a
board of that slug on its site — letmoe's and letmoe-staging's `"main"`, the
only ones in production — and re-anchored the topics onto its id. The board is
named after its slug until the site renames it.

### Moderation faces

Each takes the acting moderator as `actor_id` and answers with the thread as it
stands afterwards. They reach only threads **the caller's site opened** (`404`
otherwise) — stricter than the id-addressed guard: a catalog-anchored thread
takes replies from every site, but closing it would close it for all of them,
so only its own site moderates it, as with `POST /feedback/{id}/status`.

- `POST /threads/{id}/move` `{board_id}` — moves a board topic to another board
  of the same site. The topic's rating (and every post's) rises to the new
  board's floor and never falls: an R18 topic stays R18 on an all-ages board.
  A board pin stays behind (it was about the old board); a site pin moves with
  the topic.
- `POST /threads/{id}/pin` `{scope, until?}` — `1` pins it on its board, `2` on
  its board and on the site listing, `0` unpins; `until` is a future time after
  which the pin lapses by itself. Pinning again restarts `pinned_at`, which is
  the order pinned topics list in. Board topics only.
- `POST /threads/{id}/close` `{closed}` — closes a thread of any kind to new
  posts (`409 thread is not open` on a reply) or reopens it. A merged feedback
  thread stays closed.
- `PUT /posts/{id}/pin` `{actor_id}` / `DELETE /posts/{id}/pin?actor_id=` —
  pins a comment on its wall, or unpins it, **for the calling site**: a
  catalog wall (kinds 3–5) is one conversation shared by every site, and each
  site pins its own, so one site's pin never shows on another's. Only a
  visible top-level post of a comments thread can be pinned (`422` for a reply
  or another thread kind, `409` for a hidden or deleted post), at most **3** per
  wall per site: a fourth is a `409` whose message starts with
  `pin limit reached` — stable wording, the way to tell it from the other
  `409`s. A post a catalog merge moved mid-call is a `409` to retry. Both are
  idempotent and answer `{post, changed}`, with `viewer_reacted` for the
  acting moderator; pinning a pinned post keeps its `pinned_at`. Unlike the
  thread faces, it takes the id-addressed guard, like a mod-actor edit: a pin
  changes nothing another site sees. A pin names the post,
  not the thread, so it follows the post when a catalog merge rehomes the wall;
  it stays while the post is hidden or deleted and shows again when the post
  is restored. Only visible pins count toward the limit, so a restore, or a
  merge of two pinned walls, can leave more than 3; the read lists them all
  and a new pin is refused until enough are unpinned.
- `POST /posts/{id}/restore` `{actor_id}` — undoes a removal by a moderator
  (`DELETE ?as_moderator=true`) or by the review queue (a rejected item), with
  the post's number, content and likes. A moderator's removal is undone to
  the status the post had before it — a held post goes back to being held,
  its review item still pending, so a delete and a restore never route around
  the queue; a rejection is undone to visible. Only the **site that removed
  it** may restore it (`403` from another site — on a shared catalog wall,
  another site's queue decision is not yours to reverse). An author's own
  delete is theirs, a trust removal is trust's, a purged post is blank — the
  purge restore gives that one back — and a tombstone whose remover is
  unknown says nothing to go on: all `409`, as is a hidden post (the review
  queue releases it). A visible post answers `changed: false`; the answer is
  `{post, changed}` with `viewer_reacted` for the acting moderator. A restored
  post raises no notification, and a review item it came from stays decided as
  it was, its reporters' accuracy included. Reachable under the id-addressed
  guard, with an audit log line like the mod-actor delete's.
- `POST /threads/{id}/answer` `{post_id, as_moderator?}` — marks the reply that
  answers a topic on a Q&A board, or a feedback thread; `post_id: 0` clears it.
  The thread's author marks it, or a moderator with `as_moderator`. The answer
  must be a visible reply in that thread. It is checked when it is marked and
  not kept in step afterwards: a reply removed later stays named in
  `answer_post_id`, and a reader renders it as removed.

## 6. Unread, subscriptions and notifications

A `(thread, user)` row exists only once that pair has interacted (Discourse's
topic_users model): a thread the user never opened carries no row and reports no
state at all — not "everything unread".

- `POST /threads/{id}/read` — the site reports how far a user has read
  (`last_read_post_number`). The mark is **monotonic** (a late receipt from a
  slower tab cannot un-read what was already read) and clamped to the thread's
  highest post number. Reading is never inferred from a GET: a read face with a
  write side effect cannot be cached, retried or prefetched safely.
- `POST /threads/{id}/notification` — set `0=muted 1=normal 2=tracking
  3=watching`. Community stores the preference; the dispatcher in this service
  applies it when it turns outbox events into inbox rows.
- The **compliance purge** (`POST /authors/{id}/purge`) clears these rows too,
  and reports `read_states_deleted`, `anchor_subscriptions_deleted` and
  `notifications_deleted`: a row records which threads a person opened and how
  far they read, which anchors they watch and what they were told, which is
  exactly the trace the purge exists to remove. A thread row belongs to the
  site it records (the thread's site when that is NULL), the same site its
  notifications are delivered to, so a catalog thread row written through
  another site is that site's to purge.
- **Posting subscribes you**: opening a thread or replying upserts the author's
  own row at `watching` and marks their own post read. An existing row keeps its
  level — someone who muted a thread and then replies stays muted, because the
  mute was deliberate and a reply is not a request to undo it.
- `POST /threads/states` — batch state for one user over ≤100 threads, so a list
  screen gets every unread badge in one round trip. Threads with no row are
  absent from the response rather than reported as unread.
- `GET /users/{id}/unread` — the user's threads carrying unread posts (muted
  excluded), newest-activity keyset, plus a `total`: the red-dot number.
  `unread_count = highest_post_number − last_read_post_number`; a tombstone
  keeps its number (invariant 13), so a thread whose only new post was then
  deleted still reads as one unread. Scope follows the id-addressed guard, so a
  catalog-anchored thread — one conversation network-wide — is listed for every
  tenant the user reaches it from.
  Two optional filters narrow the list **and** `total` together, so the badge
  always counts what the list shows: `kind` (`0=topic 1=comments 2=feedback`,
  default `-1` = every kind) and `min_level` (the lowest notification level
  counted: `1=normal` — the default — `2=tracking`, `3=watching`; muted is
  excluded at every value). With neither, a thread the user merely opened counts:
  a first read creates the row at `normal`, and every later reply makes it
  unread again. A badge that means "a thread I subscribed to has news" sends
  `min_level=2`; one that is only about forum topics adds `kind=0`.

### Anchor subscriptions

A `(site, user, anchor)` row exists only when the user has set a non-normal
level on that anchor. The faces are `POST /anchors/notification`,
`POST /anchors/states`, and `GET /users/{id}/anchor-subscriptions`.

An anchor row accepts `0=muted`, `3=watching`, `4=watching first post`. `1`
normal is the absence of a row: setting it deletes the row and the face answers
level 1. Tracking (`2`) is thread-only and refused here — an anchor-level
"tracking" would have to count threads the user never opened, which the sparse
thread row model does not have.

`site` is the **delivery site**: the site the user subscribed through, not the
anchor's tenant. A catalog work is one conversation for the whole network, and
users of two sites subscribe to it separately and are notified on their own
site. A site-local anchor (kinds 0–2) is interpreted in the caller's id space;
a board anchor (kind 0) must name an existing board of the caller's site
(`404` otherwise).

Effective level for a user on a thread: the thread row's level if a thread row
exists; otherwise the level of that user's anchor row for the thread's anchor,
if one exists; otherwise normal. A site-local anchor only counts rows of the
thread's own site; a catalog anchor counts each site's row separately, one
delivery per site. Muted means nothing is sent. A poster's own thread row
(watching) therefore outranks a muted board.

Because a thread row outranks the anchor, the first row a **read** writes takes
`watching` when the user watches the thread's anchor through the reading site,
and `normal` otherwise — a board watcher keeps hearing about a topic after
opening it. The anchor only seeds a new row: an existing row keeps its level,
and unwatching the anchor later does not rewrite it. A muted anchor is not
copied: it silences the threads a user has never opened, and once they open
one, replies and mentions addressed to them come through (a `normal` row still
gets no `posted`).

`community_thread_user` now records the site of the user's latest interaction.
A catalog-anchored thread can be watched from several sites; the column says
which site that interaction came through. A NULL (the one-off importers still
insert without it) falls back to the thread's site.

### User follows

The follow graph is network-wide and community is its only writer. Following
someone on any site shows on every site. `origin_site` records which site a
follow was made on, for provenance only; no face filters by it. Every follow
face still requires the caller's site binding (`403` without one), like every
other community face. Community does not check that a uid exists (§2). Counts
are computed at read time from indexes.

- `PUT /users/{id}/following/{target_id}` — follow (idempotent; `created` says whether it is new; `notify` echoes the follow's level)
- `PATCH /users/{id}/following/{target_id}` — change the follow's level, `{"notify": "all" | "feed"}`; `404 not following` when there is no follow
- `DELETE /users/{id}/following/{target_id}` — unfollow (idempotent; `deleted` says whether a follow was removed)
- `GET /users/{id}/followers` — who follows this user, newest first
- `GET /users/{id}/following` — who this user follows, newest first
- `POST /follows/states` — batch follower/following counts and the viewer's relation to up to 100 users; `viewer_notify` is the viewer's level toward each user, null when the viewer does not follow them; `viewer_blocks` / `blocks_viewer` say whether the viewer has blocked the user or the user has blocked the viewer

`followed_at` is null when the follow was imported from a site that never recorded when it was made. A user may follow at most 5,000 others (`422 following limit reached (max 5000)`). List pages are a keyset: `cursor` is the last row's id as a decimal string; empty means the last page. A new follow notifies the followee as kind 8 (`followed`); opening a topic notifies that author's followers as kind 9 (`followee_thread_created`), and a site's new publication notifies them as kind 10 (`followee_activity`) — see Notifications.

Every follow has a **level**: `all` (the default for every follow, old and new) or `feed`. It decides only who kinds 9 and 10 go to: a `feed` follower still sees the author in the following feed and still counts as a follower, and kind 8 is unaffected. Changing the level never creates or re-announces a follow — the bell is a `PATCH`, so a stale click cannot bring back a follow another tab removed. The level is the follower's own business and appears on no public list.

### User blocks

A block is account-level and network-wide, like a follow, and community is its
only writer. `origin_site` is provenance only. Every face requires the caller's
site binding.

- `PUT /users/{id}/blocking/{target_id}` — block (idempotent; `created` says whether it is new)
- `DELETE /users/{id}/blocking/{target_id}` — unblock (idempotent; `deleted` says whether a block was removed)
- `GET /users/{id}/blocking` — who this user has blocked, newest first, with the follow lists' keyset cursor. Only the blocker's own list exists: who has blocked a user is never listed, and reaches a site only as `blocks_viewer` on `POST /follows/states`.

What a block does:

- It deletes the follow edges between the two users, **in both directions**, in the same transaction. Unblocking does not restore them.
- While it stands, neither user can follow the other: `PUT /following` answers `403 one of the two users has blocked the other`, whichever of the two blocked.
- No notification of any kind reaches the blocker when the blocked user is the actor — replies, mentions, likes, watched-thread posts, board and followee notifications alike. The other direction is not filtered: blocking someone does not stop your own mentions of them from notifying them.
- The block itself notifies nobody.
- A user may block at most 10,000 others (`422 blocking limit reached (max 10000)`).
- The chat service reads blocks to refuse direct messages and group invites between the two users (plan 17).

Blocks do not hide content: whether a site collapses a blocked user's posts is the site's rendering choice, using `viewer_blocks`.

### Activities and the following feed

A site pushes its users' public activity into community; the following feed reads it back across every site. The store is a projection of each site's own content — the site stays the source of truth, and community keeps whatever the site last said about each item.

**Writing** — `POST /activities` takes `{items: [...]}`, 1–100 items, and answers one outcome per item in request order: `created`, `updated`, `removed`, `restored`, `stale` or `invalid` (with a `reason`). An invalid item is skipped; the others commit. Only a malformed request fails the whole batch with `422`: bad JSON, a wrong type, an item without `key`, `actor_id` or `revision`, a field this contract does not name (items are closed, so a typo such as `notfy` is caught instead of silently dropped), or more than 100 items. A server error fails the whole batch too; resend it, since the revision rule makes a resend harmless.

| field | rule |
|---|---|
| `key` | the item's stable id within the site, `^[A-Za-z0-9._:-]{1,128}$`, e.g. `topic:123`; `(site, key)` is unique and `site` is the caller's binding |
| `actor_id` | the author's uid |
| `revision` | Unix **microseconds** at which the pusher read the state it is sending. Not in the future (5-minute skew allowed) |
| `verb` | `publish` · `reply` · `comment` · `rate` · `like` · `edit` · `favorite` · `follow` · `mark` · `play` — closed, so every site can render every other site's items. The last four are since 1.3.0; a reader that meets a verb it does not know should skip the item, since the list only grows |
| `object_kind` / `object_label` | the site's own type name (`^[a-z0-9_]{1,32}$`, not interpreted) and its display name (≤ 16 characters, e.g. `Galgame 资源`) |
| `title` / `excerpt` | plain text, ≤ 200 / ≤ 300 characters; the site truncates. `title` is required unless `object_ref` is set |
| `url` | absolute `https`, on one of the hosts in the calling client's registered `redirect_uris`. Required unless `object_ref` is set; one sent beside it is still checked |
| `object_ref` | optional, since 1.3.0: what the item is about as `<kind>:<id>`, kind one of `work` · `company` · `folder` · `user` · `topic`, id a positive integer, e.g. `user:42`. With it, `url` may be empty and `title` is only the snapshot taken at write time: the reader links and names the object on its own site. It is what lets a tenant that belongs to no single site (catalog) write items every site can render |
| `cover_image_hash` / `work_id` | optional: an image service hash (64 lowercase hex) and the catalog work the item is about |
| `content_limit` | `sfw` or `nsfw`, the site's judgement; missing means `nsfw` |
| `notify` | notify the author's followers (kind 10); allowed only with `publish` |
| `occurred_at` | when the content was made, not when it is pushed; not in the future |
| `removed` | `true` sends a tombstone, which needs only `key`, `actor_id` and `revision` |

**The revision rule.** A write changes the stored item only when its `revision` is greater than the stored one; otherwise it is `stale` and changes nothing, so a retried batch is harmless. The pusher must stamp `revision` when it **reads the state it sends** — not from the row's update time: an item can change visibility without its row changing (a resource taken down by a filter the pusher applies), and a tombstone carrying the old revision would be refused forever. Send current state, not the change.

**Keys.** The `community:` prefix is reserved for the posts community holds itself (below); a site item under it is `invalid`.

**Tombstones.** Hidden, deleted, made non-public, author purged: the site sends `removed`. A tombstone keeps only the item's identity and revision (`title`, `excerpt`, `url`, `cover_image_hash`, `work_id`, `object_ref` are cleared) and blocks every older write, so a late retry cannot bring deleted content back. A tombstone for a key never seen is stored the same way. A later write with a greater revision restores the item. Tombstones are pruned 30 days after removal. Never tombstone a key community has not accepted: the tombstone makes the key seen, so its first real publication would never notify.

**Reconciling.** `GET /activities?cursor=&limit=` (≤ 1000, id order) returns every stored field of the caller's own items, tombstones included. A site should reconcile daily by comparing **every field**, not only the revision: a field derived from elsewhere — a work's content limit in the catalog — changes without the site's row changing. Stored but missing or different locally → push again with a new revision; live here but gone locally → tombstone. Stamp a reconcile tombstone's revision **before** reading the local state that condemned it, never when sending it: a scan takes minutes, and an item made public again in between is pushed live by the drainer at its own read time, which a later-stamped tombstone would outrank. The listing leaves out community's own items.

**Notifying.** An item notifies the author's followers only when, at the time of the write, the key has never been seen (a tombstone counts as seen), it is live, `publish` with `notify`, and `occurred_at` is within the last 24 hours. A backfill, an update, a restore and a late push after an outage never notify. The notification is queued in the same transaction (event `activity_published`) and sent as kind 10.

**Groups.** The feed's unit is a group: one author's items of one `verb` and `object_kind` on one site on one **Beijing calendar day**. A bulk uploader's 2,000 resources in a day are one entry, "X published 2,000 resources", not 2,000. A group keeps two counts and two newest items — over all its live items and over its SFW ones — so a `content_limit=sfw` reader sees a group counting only what they may see.

**Reading.**

- `GET /users/{id}/following/activities?cursor=&limit=&content_limit=&sites=&verbs=` — groups of everyone the user follows **now** (the follow graph is joined at read time, so a follow or unfollow shows at once), `latest_at` then `id` descending. `limit` ≤ 50 (default 20); `content_limit` is `all` (default) or `sfw`, filtered here so a page is never thinned by the reader; `sites` and `verbs` are comma-separated filters. A follow's level does not matter here.
- `GET /users/{id}/activities?viewer_id=&…` — one user's own groups, same parameters. `viewer_id` is the signed-in reader (0 or absent = anonymous); see Hiding.
- `GET /activity-groups/{id}/items?viewer_id=&cursor=&limit=&content_limit=` — every live item of a group, newest first.

A group is `{id, site, actor_id, verb, object_kind, object_label, day, item_count, latest_at, items}`, where `items` holds its newest items (at most 3). An item is `{id, site, key, actor_id, verb, object_kind, object_label, title, excerpt, url, cover_image_hash, work_id, object_ref, content_limit, occurred_at}`; `object_ref` is null when the item names none. A group that gains an item moves to the top, so a group can move above a reader's cursor mid-scroll and not reappear on later pages; a refresh shows it — the usual contract of a newest-first feed. Community knows nothing of site-level bans: the reading site drops what it cannot render, so a page may come back shorter than `limit`. Cursors are opaque.

**The red dot.**

- `GET /users/{id}/following/activities/unseen?content_limit=&sites=&verbs=` → `{unseen_count, seen_at}`: the followed groups whose `latest_at` is after the later of the user's `seen_at` and the moment that follow began (an imported follow with no time counts from its import). Following someone never lights up their history. The count stops at 100: `100` means 100 or more.
- `POST /users/{id}/following/activities/seen {at?}` → `{seen_at}`. The mark is account-wide — seen on one site is seen on all — moves forward only, and never past now. Send the `latest_at` of the **first group in the response**, before the site filters anything out, or omit `at` for now. Never send the first group the site *rendered*: if the newest group belongs to an author the site hides, marking up to the rendered one leaves that group unseen forever and the dot never clears.

**Hiding.** A user can hide their activities from everyone else, account-wide:

- `GET /users/{id}/activity-settings` → `{user_id, hidden, updated_at}` (`updated_at` null until first set; no setting reads as `hidden: false`).
- `PUT /users/{id}/activity-settings {hidden}` → the same shape. `hidden` is required.

While hidden, the user's groups leave every follower's feed and unseen count (the switch is read at read time, like the follow graph), `GET /users/{id}/activities` answers `{groups: [], hidden: true}` to any `viewer_id` but the user's own, and `GET /activity-groups/{id}/items` answers `404` for their groups to anyone but them. The site keeps pushing as before: hiding changes who sees the activities, not what is stored, so `GET /activities` still lists them. Turning it on also retracts every kind-10 row the user raised, on every site, read ones included, and stops new kind 9 and kind 10 notifications (see Notifications); kind-9 rows already delivered stay, since the topic they point at stays public on its board. Turning it off shows everything again at once; the retracted notifications do not come back, and nothing published while hidden ever notifies — an activity written while its author is hidden is never marked notified, and one whose event is dispatched while they are hidden loses the mark.

### Community's own posts in the feed

Topics, replies and comment-wall comments are held by community, so community writes their activities itself; a site pushes them neither through `POST /activities` nor through its own keys. Each post is one item, key `community:post:<post_id>`, under the thread's site, authored by the post's author, `occurred_at` its creation. It is live while the post is visible and its thread open or closed (not hidden, deleted or merged), and the rules below give it a shape; otherwise it is tombstoned. Every change of a post, its thread, its anchor's presentation or the site's rules is re-projected within seconds, so moderation, purge and restore, rehome and merge need nothing from the site.

**A site's switch and rules** are set by the platform operator (SQL, `community_activity_site`), not through the API. A site without a row, or switched off, gets no such items; switching it on backfills its existing posts, and switching it off (or deleting the row) tombstones them. A post written before the site was switched on, or before its rules last changed, never notifies: its followers had kind 9 for it. A rules document that does not parse leaves the site's items as they are and keeps kind 9. Each rule maps an anchor kind (with an optional anchor id prefix, longest wins), and a role — `topic` (a board topic's opening post), `reply`, `comment` (any post of a comments thread), `feedback`, `feedback_reply` — to a `verb`, `object_kind`, `object_label`, whether a topic notifies, a `fragment` template (`{post_id}`) that points the URL at the post — `#post-{post_id}`, `?comment={post_id}` — and whether to leave the excerpt out (a quiz wall, whose comments would give the answers away). The rules each site has agreed are in the site's integration brief.

**Anchor presentation** (comment walls). Community knows a wall only by its anchor id, so the site says what the page is: `PUT /anchor-presentations {items: [{anchor_kind, anchor_id, title, url, work_id?, cover_image_hash?, content_limit, revision, removed?}]}`, 1–100 items, one outcome each, under the same revision, tombstone and URL-host rules as activities. `anchor_kind` is `1` (site_game) or `2` (site_resource); `anchor_id` is exactly what the site sends on `POST /comments`. Push a page when it is created and whenever its title, URL, work, cover or content limit changes, and tombstone it when it is deleted or stops being public: its comments leave the feed with it. `GET /anchor-presentations?cursor=&limit=` (≤ 1000, anchor order, tombstones included) is the daily reconciliation read — compare every field, as with activities. A comment on a wall with no live presentation produces no item; the item appears when the presentation arrives.

An item's fields: title — the thread's title, else the presentation's; url — a board thread's URL from the site's template, or the presentation's URL, plus the rule's fragment for anything but a topic's opening post; excerpt — the post's Markdown as plain text with every spoiler (`||…||`, `:::spoiler … :::`) masked as `███`, mention and quote tokens dropped, cut to 300 characters, or empty when the rule leaves it out; content limit — nsfw when the post, its thread or its page is; work and cover — the presentation's.

**Follows in the feed** (since 1.3.0). A follow made through `PUT /users/{id}/following/{target_id}` is an item of its follower: key `community:follow:<follower>:<followee>`, under the site the follow was made on, verb `follow`, `object_kind` `user`, `object_label` `用户`, `object_ref` `user:<followee>`, sfw, `occurred_at` the moment of the follow, no `url` and no `title` — community knows no user names, so the reading site names and links the followee. It never notifies; the followee still gets kind 8. Unfollowing, either side blocking the other, and purging either account tombstone it; following again restores it, under the site of the new follow. Only follows made from 1.3.0 on have items: earlier and imported follows were never projected, so nobody's feed fills with years of follows at once.

**Catalog's items.** The catalog writes its users' play states, playtime days, public folders and their works, and company follows under its own tenant, `site=catalog`. Every one carries `object_ref` and no `url`, since a work has a page on every site; the keys, verbs and privacy rules are in the catalog contract (§4.8.2). Filter them with `sites=` like any other site's.

**Kind 9 gives way to kind 10.** A topic whose projected activity will notify — its site's topic rule notifies and shapes it, it was written after the switch, and it is under 24 hours old when its event is dispatched — no longer raises kind 9; the activity notifies followers as kind 10 (new key, author not hidden). Any other topic raises kind 9 as before, so a topic approved from the review queue a day late is still announced.

### Notifications

Writes that should notify someone (`post_created`, `post_mentioned`, `post_liked`,
`feedback_status_changed`, `answer_accepted`, `user_followed`,
`activity_published`, `activity_changed`) insert a
`community_event` row **in the same transaction** as the write. A crash after
commit cannot lose the event; the in-memory sink is not the notification path.

A single dispatcher (`NotificationService.Run`) claims a transaction-level
advisory lock, then processes up to 50 pending events with `FOR UPDATE SKIP
LOCKED`. `seq` on `community_notification` comes from
`community_notification_seq` and is assigned only by the dispatcher, on insert
and on every fold update. One writer is what makes `seq` equal commit order, so
a feed reader never skips a row. Marking a row read does **not** move `seq`.

Recipients of one event are keyed by `(delivery site, user)` and keep the
highest-priority kind per key: `replied` > `mentioned` >
`followee_thread_created` > `thread_created` > `posted`. Delivery site is the
anchor row's `site` when the source is an anchor subscription; otherwise
`COALESCE(thread_row.site, thread.site)` when the user has a thread row, else
the event's `site`. Then:

1. Drop the event's actor.
2. Drop anyone whose **effective level** on the thread (for that delivery
   site) is muted.
3. Drop an **anchor-sourced** candidate when the user has any thread row on
   that thread — the thread row governs.

A `post_created` event notifies the reply target (`replied`), each mentioned
id (`mentioned`), watching thread rows (`posted` when the post is not the
first), and matching anchor rows: `watching` is `thread_created` on the first
post of a non-comments thread and `posted` otherwise; `watching first post` is
`thread_created` only on that first non-comments post (a comment wall's first
comment is not a new thread). The first post of a **topic** (not feedback, not
a comment wall) also notifies every follower of the author
(`followee_thread_created`). A `post_mentioned` event (an edit's new mentions,
§4) notifies only those ids (`mentioned`), and is parked or dropped by the
post's state exactly like `post_created`. A like notifies the post's author (`liked`). A
feedback status change notifies the thread creator (while they still have a
thread row — a purge removes it) and watching thread rows
(`feedback_status`); a call that leaves the status and the response as they
were enqueues nothing. Marking an answer notifies the answer's author
(`answer_accepted`); clearing it or marking the same post again enqueues
nothing, and an answer replaced before its event is dispatched is dropped.

A held (hidden) post with a pending review item is **parked** and retried with
backoff `min(2^attempts minutes, 60 minutes)`. Approve it and the next attempt
delivers; reject it and the next attempt drops. A missing / hidden / deleted
thread, a missing or deleted post, a hidden post with no pending review, a
like that has already been undone, or a follow that has been undone (or whose
target a purge forgot, or that was re-imported without a time) is dropped.

The kinds and their folds:

| kind | fold key | counts |
|---|---|---|
| `1` replied | none | one row per event |
| `2` mentioned | none | one row per event |
| `3` posted | `posted:<thread_id>` | `item_count` = visible posts in `[first_post_number, post_number]` not by the recipient; `actor_count` = distinct authors of those |
| `4` thread_created | none | one row per event |
| `5` liked | `like:<post_id>` | `item_count` = `actor_count` = like reactions on the post with `created_at >= since_at` (the earliest like folded in) not by the recipient |
| `6` answer_accepted | none | one row per event |
| `7` feedback_status | `fb:<thread_id>` | on conflict `item_count = item_count + 1` |
| `8` followed | `followed` | `item_count` = `actor_count` = follows of the recipient made through this row's site since `since_at` that still stand |
| `9` followee_thread_created | none | one row per event |
| `10` followee_activity | `followee:<actor_id>` | `item_count` = the author's live notified activities on this row's site since `since_at` (the earliest folded in), counted to 100 — `100` means 100 or more; `actor_count` = 1 |
| `11` notice | `notice:<topic>:<ref>` | on conflict `item_count = item_count + 1`; `actor_count` = 0 |

Kinds 8, 10 and 11 name no thread: `thread_id` is 0, `anchor_kind` is 0,
`anchor_id` is empty, and `post_id` / `post_number` / `first_post_number` are
null. Those zero values are the contract. A feed consumer skips kinds it does
not know.

Kind 11 is a **notice** from another first-party service, not from anything
on the community. The service writes it to `platform_notices` in the platform
database, addressed to a site and a user; the dispatcher reads that table in
id order behind its own cursor (`platform_notice_cursor`, consumer
`community`) and writes the row under the same lock and `seq` rule as every
other kind. A notice has no actor, so blocks and thread levels do not apply.
It carries `notice` — `{id, topic, ref, title, url, raised_at}`: `title` is
the line to show, already written for the recipient; `url` is an absolute
link (or empty) the site should open, checking its host as it would any link;
`topic` names the producer (`shop_restock` today, see oauth doc 16) and `ref`
the subject within it. One unread row per (site, recipient, topic, ref) folds
newer notices of that subject: `notice` becomes the newest and `item_count`
counts them. A site only receives notices addressed to it, so one that never
asked another service to notify its users never sees kind 11.

Kind 10 goes to the author's followers whose level is `all` at dispatch time,
never to the author, and is delivered to the **activity's** site, not the site
the follow was made on. One unread row per (site, recipient, author) folds
that author's publications; it carries `activity` — `{id, site, key, verb,
object_kind, object_label, title, url, content_limit, occurred_at}`, the
newest live activity it counts (only kind 10 carries it). The dispatcher takes
every pending publication of one author on one site in one pass, so a burst of
uploads is one fan-out. When a notified activity is removed (or restored), an
`activity_changed` event recounts the author's unread rows on that site; a row
that moved takes a new `seq`. A row left with nothing is **retracted**:
`item_count` 0, no `activity`, marked read, under a new `seq`. A mirroring site
deletes its copy when it sees `item_count` 0; the inbox face leaves such rows
out. An activity removed before its event is dispatched, a follower who
went `feed` or unfollowed by then, or an author who hid their activities by
then, is not notified. Hiding retracts, under the same `seq` rule, every
kind-10 row naming the author on every site, read or unread, and marks each
read now. Kind 9 follows the same level and hiding rules.
A follow is delivered to the site it was made through, and a kind-8 row counts
only that site's follows, so the rows of two sites never count the same
follower twice.

A fold points at its latest post and actor. A parked post delivered after the
posts that followed it widens the fold's range back to itself rather than
moving that pointer.

Reading a thread (`POST /threads/{id}/read`) marks that user's unread
`replied` / `mentioned` / `posted` / `thread_created` /
`followee_thread_created` rows for the thread (any site) whose `post_number`
is at or before the clamped watermark. Posting in a thread does the same up to
the new post, as it already moves the author's watermark there. That is what
resets a fold: the next activity starts a new row. A fold's counts leave out
the recipient's own posts.

Two ways to consume:

- **Inbox** (a site without its own inbox): `GET /users/{id}/notifications`
  (newest `seq` first, optional `unread_only`, `unread_count`) and
  `POST /users/{id}/notifications/read` (`ids` or `all` — exactly one).
- **Feed** (a site that mirrors into its own inbox): `GET /notifications/feed`
  (`seq > after`, ascending). Upsert by `id`, keep `next_after`, and forward
  reads with `POST /users/{id}/notifications/read` so folds reset.

`mention_user_ids` rides `POST /topics`, `POST /feedback`,
`POST /comments`, and `POST /threads/{id}/posts`. The site resolves `@name` to
user ids; community only delivers. More than 20 ids sent is a `422`; ids
`<= 0`, the author, and duplicates are dropped.

Retention: processed events older than 7 days, and notifications read more
than 90 days ago, are pruned. The compliance purge additionally deletes that
site's notifications whose recipient is the user (`notifications_deleted`),
nulls `actor_id` on that site's rows whose actor is the user, deletes that
site's events whose actor is the user, and removes the user as reply target and
mention from that site's pending events (the last three are logged, not
reported). It also deletes that site's activities by the user, tombstones
included, and their groups (`activities_deleted`), and retracts the kind-10
rows they raised. The user's id stays where it names someone else's
record, as `target_user_id` always has: in other posts' `mentioned_user_ids`,
and in `deleted_by` and a pin's `pinned_by` when the user was a moderator.
Activities are a projection of the site's content, so the
purge archive does not keep them: a site that restores the author's content
pushes them again. The account purge does all this on every site and drops the
user's seen mark and activity setting. The purge waits for a running dispatch batch, so no batch can
deliver to the user after the purge has cleared their rows.

## 7. Trust engine (doc 11 §6)

- **Metering** — `POST /trust/activity` is the site BFF's batch receipt of a
  user's reading behavior (deltas: topics entered / posts read / read seconds /
  days visited). Likes are counted in place by the reaction flow, not here. A
  trust row is lazily created (TL0) on first contact.
- **Promotion** (Discourse-derived numbers, centralized & tunable):
  TL0→1 = 5 topics / 30 posts / 10 min; TL1→2 = 15 days / gave+received a like /
  100 posts. TL2→3 uses a **rolling-100-day** activity gate that community does
  not store: the receipt carries `window_active_days` (site-computed "active days
  in the last 100"), and ≥50 promotes to TL3. TL3 is the only demotable level — a
  later receipt whose window falls below the bar drops the user to their earned
  cumulative level. TL4 is human-granted only. Evaluation is in place after each
  receipt (no cron at single-site scale); the level layer is idempotent (a stale
  receipt never over-promotes).
- **Starter boost** — `POST /trust/boost` records a declaration made **at the
  consuming site** (which holds the IdP claims: account age / creator / staff).
  Community only records `granted_boost` and applies it as a floor:
  veteran/creator → TL1, staff → TL3. A boost never demotes; the staff floor also
  shields TL3 from a rolling-window demotion. A **staff** boost additionally
  **zeroes the first-post hold budget** (staff content is exempt from review
  outright — the hold counter is spent per-account, not per-level, so the TL3
  floor alone would not clear it); veteran/creator boosts leave the budget
  untouched.

## 8. Reputation-weighted reporting & the review queue (doc 11 §6 layers 4-5)

- A report's **weight** = the reporter's per-TL base (TL0 1.0 … TL4 2.5) × their
  historical accuracy `agreed/(agreed+disagreed)` (1.0 with no history). A post
  whose accumulated **pending** weight reaches the threshold (≈3 ordinary reports)
  auto-hides, is enqueued (`source=flags`), and emits `flag.threshold`. A **TL3+**
  reporter against a **TL0** author hides on a single vote. Reporting an
  already-hidden/tombstoned post records the flag but never re-enqueues.
- **Centralized queue** — `GET /review` lists the site's pending items (optional
  `source` filter; the cross-site super-view is a future NextMoe concern). Each
  item is joined to its subject post's **`thread_id` + `author_id`** so the
  consuming site's queue UI can deep-link the thread (where an S2S read serves
  the held content) and resolve the author, without a per-item round trip.
  `matched_terms` is why a `suspect_words` item is there: the lexicon terms the
  trust check matched when the item was enqueued (also set on a first-post hold
  whose text matched). It is `[]` for a flags item and for every item enqueued
  before community 1.1.0 — the check's answer was not kept until then. A
  decision is about the CONTENT: `approve` keeps it (post restored to visible),
  `reject` removes it (post tombstoned). A post deleted while it waited — by its
  author, a moderator, trust or a purge — stays as it is under either decision:
  until community 1.4.0 an approve brought it back. Two decisions on one item
  are serialised on the item, so the first one wins. A decision on a flags item **backfills
  every reporter's accuracy** (approve → the reports were wrong → `flags_disagreed`;
  reject → right → `flags_agreed`), which feeds their future weight — the
  reputation loop. Releasing a `first_post_hold` item does not refund the hold
  counter (one-way consumption).
- **Trust inbox mirror** — a pending item is forwarded to the trust inbox
  (`POST /trust/forward`, subject kind `community_post`) when it is enqueued. A
  forward that fails is retried by a 60-second sweep, waiting 1, 2, 4 … minutes
  between tries and at most an hour, for as long as the item stays pending; an
  item decided in the site's own queue before a forward succeeded is not
  forwarded at all, because trust would then hold a pending item nobody
  resolves. Trust refuses the forward with 422 until `community_post` is
  registered for the item's site, so on such a site the items exist only in
  this local queue. The forwarded evidence note names the matched terms.
- **No automatic bans** (invariant 9): cross-site signals only soft-hold into the
  queue; hard bans come only from humans and IdP-level suspension.

## 9. Events (doc 11 §7)

The in-memory sink remains for trust forwarding and scanning (`post.created`,
`reply.to_you`, `feedback.status_changed`, `flag.threshold`, review enqueue /
approve / reject). Notifications come from the transactional outbox
(`community_event`) instead; the sink is not the fan-out path.

## 10. Not yet on the wire (deferred, with triggers)

Pre-moderation switch (per-thread/site, opened on a malicious event), Akismet /
external moderation callback (the `external` review source is reserved),
aggregate hot-ranking and materialized jobs (scale-trigger; `sort=posts` is a
live count, not a ranking), and any web/TS type generation (no in-repo consumer
— letmoe reaches over S2S).

Boards leave these out on purpose, each with the condition that brings it in:

- **Read-restricted boards** (staff-only areas). Every read face — listings,
  feed, both searches, thread and post reads, unread, author and resolve faces —
  would have to take the viewer's role from the site and filter on it; a filter
  every face must remember is the failure the tenant split exists to avoid.
  Trigger: the first site that needs a hidden board, designed as a scope on the
  tenant rather than a parameter on each face.
- **Per-board moderators.** Roles live at the site, which already vouches with
  `as_moderator` and can read a topic's board from `board_id`. Trigger: a site
  that wants community to hold the assignment.
- Tags, polls, slow mode and auto-close timers.

Two follow-ups wait on the consuming sites rather than on this service: the
retirement of `POST /comments/resolve` (a declared breaking change), and the
one-off sweep of the empty comments threads it minted. The sweep is safe —
nothing but `community_post`, `community_thread_user` and the notification
tables (`community_event`, `community_notification`, written for a post or a
feedback thread, or with `thread_id` 0 for a follow) references a thread, and none of the empty rows
carry any of them — but it has to run *after* the sites
stop calling resolve, or the next page view mints them straight back.

Notifications leave these out on purpose, each with the condition that brings
it in:

- **Push delivery** (webhook or SSE red dot). Trigger: a site needs lower
  latency than polling the feed.
- **Anchor-level tracking.** Tracking (`2`) is thread-only. Trigger: a product
  wants "new posts on this board" without watching every thread.
- **A per-board default level.** New threads inherit nothing from the board
  beyond the explicit anchor row. Trigger: a site wants a board-wide default
  other than normal.
- **Templates and App push** (doc 02 §6 tier 3). Trigger: a first-party app
  that is not a site BFF needs rendered copy or a device push.
The following feed leaves these out on purpose, each with the condition that
brings it in:

- **Posts on network-wide anchors** (catalog_work, catalog_person, catalog_folder). Their
  threads are shared across sites, so no one site's presentation fits. Trigger:
  a site opens comment walls on catalog anchors.
- **Fan-out on write** (a precomputed timeline per reader). The feed reads each
  followed author's newest groups and merges them, costing at most following ×
  limit index entries a page. Trigger: readers following several hundred
  people with a feed page over 100 ms.
- **Push for the red dot.** Trigger: a site needs lower latency than polling.
- **"Hide my activity."** Trigger: a user asks; it would be a read-time filter.
- **Ranking.** The following feed is newest-first by design.
