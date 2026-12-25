package fanin

import (
	"context"
	"time"

	"api/internal/canon/contract"
	"api/internal/canon/store"
)

// pushBlocklist sends takedowns and restores the pool has not heard of yet.
// Without it the next collection round would put the taken-down entry back.
func (f *Fanin) pushBlocklist(ctx context.Context) error {
	st := store.New(f.DB)
	fresh, err := st.UnpushedTakedowns(ctx)
	if err != nil {
		return err
	}
	lifted, err := st.UnpushedRestores(ctx)
	if err != nil {
		return err
	}
	var items []contract.BlockItem
	for _, td := range fresh {
		items = append(items, blockItems(td, td.RestoredAt == nil)...)
	}
	for _, td := range lifted {
		items = append(items, blockItems(td, false)...)
	}
	if len(items) == 0 {
		return nil
	}
	if err := f.Pool.Block(ctx, items); err != nil {
		return err
	}
	now := time.Now()
	for _, td := range fresh {
		if err := st.MarkTakedownPushed(ctx, &now, td.ID); err != nil {
			return err
		}
		if td.RestoredAt != nil {
			if err := st.MarkRestorePushed(ctx, &now, td.ID); err != nil {
				return err
			}
		}
	}
	for _, td := range lifted {
		if err := st.MarkRestorePushed(ctx, &now, td.ID); err != nil {
			return err
		}
	}
	return nil
}

func blockItems(td store.Takedown, active bool) []contract.BlockItem {
	base := contract.BlockItem{Reason: td.Reason, TakedownID: td.ID, Active: active}
	var out []contract.BlockItem
	switch td.Scope {
	case "entity":
		it := base
		it.Kind, it.Entity, it.EntityID = "entity", td.Entity, td.EntityID
		out = append(out, it)
	case "asset":
		if hash := store.Text(td.AssetHash); hash != "" {
			it := base
			it.Kind, it.Value = "asset", hash
			out = append(out, it)
		}
	}
	if host := store.Text(td.ExcludeHost); host != "" {
		it := base
		it.Kind, it.Value = "host", host
		out = append(out, it)
	}
	return out
}
