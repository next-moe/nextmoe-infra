package fanin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"api/internal/canon/contract"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
)

// group is the question a row asks: one lead's changeset or one field's value.
func (f *Fanin) group(row contract.OutboxRow) string {
	if c := row.Candidate; c != nil {
		return "value:" + c.Target.Entity + ":" + strconv.FormatInt(c.Target.ID, 10) + ":" + c.Property
	}
	return "lead:" + f.Name + ":" + row.Changeset.LeadID
}

// fingerprint is a row's content without what varies between two tellings of
// it, so a rebuilt changeset is the question already answered.
func fingerprint(row contract.OutboxRow) string {
	row.LookupID, row.ContractVersion = "", ""
	b, _ := json.Marshal(row)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func (f *Fanin) subject(row contract.OutboxRow) string { return f.group(row) + ":" + fingerprint(row) }

// alreadySettled is the answer a reviewer gave this very content before.
func (f *Fanin) alreadySettled(ctx context.Context, row contract.OutboxRow) (contract.InboxRow, bool, error) {
	resolution, err := store.New(f.DB).SettlementOf(ctx, f.subject(row))
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.InboxRow{}, false, nil
	}
	if err != nil {
		return contract.InboxRow{}, false, err
	}
	ans, err := settledAnswer(resolution)
	return ans, err == nil, err
}

// file puts a verified row in the review queue. The same content is one todo
// however often it arrives; newer content for the same group replaces the
// open one.
func (f *Fanin) file(ctx context.Context, kind string, rf *refusal, e contract.OutboxEntry, it *item) (contract.InboxRow, error) {
	ans := contract.InboxRow{OutboxID: e.ID, Result: "todo", Code: rf.code, Detail: rf.detail}
	group, subject := f.group(e.Row), f.subject(e.Row)
	st := store.New(f.DB)
	was, err := st.TodoBySubject(ctx, subject)
	refiled := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ans, err
	}
	if err := st.SupersedeGroup(ctx, time.Now(), group, subject); err != nil {
		return ans, err
	}
	waiting, err := store.Decode[[]string](was.Waiting)
	if err != nil {
		return ans, err
	}
	if !slices.Contains(waiting, f.key(e.ID)) {
		waiting = append(waiting, f.key(e.ID))
	}
	var column [4]json.RawMessage
	for i, v := range []any{waiting, e.Row, it.cs, it.questions} {
		if column[i], err = store.Loose(v); err != nil {
			return ans, err
		}
	}
	detail := rf.code + " " + rf.detail
	if refiled {
		return ans, st.ReopenTodo(ctx, store.ReopenTodoParams{ID: was.ID, Kind: kind, Detail: detail, Source: f.key(e.ID),
			Waiting: column[0], Suggestion: column[1], Changeset: column[2], Questions: column[3], UpdatedAt: time.Now()})
	}
	return ans, st.InsertTodo(ctx, store.InsertTodoParams{Kind: kind, SubjectKey: subject, GroupKey: group, Program: e.Row.Program,
		Detail: detail, Source: f.key(e.ID), Waiting: column[0], Suggestion: column[1], Changeset: column[2], Questions: column[3], Now: time.Now()})
}

// answerSettled tells the pool how the todos its rows opened were settled, by
// answering the same outbox ids again; the pool treats a later answer as final.
func (f *Fanin) answerSettled(ctx context.Context) error {
	st := store.New(f.DB)
	ts, err := st.UnansweredTodos(ctx, "pool:"+f.Name+":")
	if err != nil || len(ts) == 0 {
		return err
	}
	var rows []contract.InboxRow
	ids := make([]int64, len(ts))
	for i, t := range ts {
		ids[i] = int64(t.ID)
		waiting, err := store.Decode[[]string](t.Waiting)
		if err != nil {
			return err
		}
		if len(waiting) == 0 {
			waiting = []string{t.Source}
		}
		for _, w := range waiting {
			n, perr := strconv.ParseInt(strings.TrimPrefix(w, "pool:"+f.Name+":"), 10, 64)
			if perr != nil {
				continue
			}
			r, err := settledAnswer(t.Resolution)
			if err != nil {
				return err
			}
			r.OutboxID = n
			rows = append(rows, r)
		}
	}
	if err := f.Pool.Answer(ctx, rows); err != nil {
		return err
	}
	return st.MarkTodosAnswered(ctx, time.Now(), ids)
}

func settledAnswer(resolution json.RawMessage) (contract.InboxRow, error) {
	r := contract.InboxRow{Result: "refused", Code: "REJECTED_IN_REVIEW"}
	was, err := store.Decode[map[string]any](resolution)
	if err != nil {
		return r, err
	}
	if res, _ := was["result"].(string); res != "written" {
		r.Detail, _ = was["detail"].(string)
		return r, nil
	}
	r = contract.InboxRow{Result: "written", IDs: map[string]int64{}}
	ids, _ := was["ids"].(map[string]any)
	for k, v := range ids {
		if x, ok := v.(float64); ok {
			r.IDs[k] = int64(x)
		}
	}
	r.EntityID = r.IDs["work"]
	return r, nil
}

// withdraw closes the open todos of a lead ingest no longer builds. A todo was
// superseded only by its own lead's newer changeset, so ten leads folded into
// series leads kept their todos open beside the todos that took their books,
// and approving one of those first refuses the whole series as UNIQUE_CONFLICT.
func (f *Fanin) withdraw(ctx context.Context, lr *contract.LeadResult) error {
	if lr == nil || lr.Outcome != "withdrawn" {
		return nil
	}
	return store.New(f.DB).WithdrawGroup(ctx, time.Now(), "lead:"+f.Name+":"+lr.LeadID)
}
