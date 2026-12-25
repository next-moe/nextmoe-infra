package fanin

import (
	"context"
	"encoding/json"
	"slices"

	"api/internal/canon/contract"
	"api/internal/canon/store"
)

// pushRefs tells the pool what canon calls the organizations, so lane A can
// cite a publisher or a label. The direction stays canon → pool (plan 05 §15);
// a held or taken-down one is left out.
func (f *Fanin) pushRefs(ctx context.Context) error {
	names, err := store.New(f.DB).OrgNamesToPush(ctx)
	if err != nil {
		return err
	}
	held, err := store.New(f.DB).HeldOrgs(ctx)
	if err != nil {
		return err
	}
	batch := contract.RefBatch{Kind: "org", Items: []contract.RefItem{}}
	for _, n := range names {
		if !slices.Contains(held, n.OrgID) {
			batch.Items = append(batch.Items, contract.RefItem{Name: n.Text, ID: n.OrgID})
		}
	}
	b, _ := json.Marshal(batch)
	if string(b) == f.pushed {
		return nil
	}
	if err := f.Pool.Refs(ctx, batch); err != nil {
		return err
	}
	f.pushed = string(b)
	return nil
}
