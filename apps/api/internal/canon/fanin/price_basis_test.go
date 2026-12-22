package fanin

import (
	"context"
	"strings"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/contract"
	"api/internal/canon/registry"
)

func TestAPriceCarriesTheBasisItsLineGivesIt(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	f := New(fresh("basis"), pool, client)
	for _, c := range []struct{ amount, basis, result string }{
		{"880", "tax_included", "written"},
		{"800", "tax_excluded", "written"},
		{"880", "tax_excluded", "refused"},
		{"800", "tax_included", "refused"},
	} {
		code, title := canontest.ISBN(), canontest.Title("の値段")
		page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/"+code+"/", title, "定価： 880 円 （本体 800 円＋税）", "ISBN："+code, "電撃文庫")
		cite := func(v any, line int) contract.Candidate {
			return contract.Candidate{Value: canontest.Val(v), Tier: "official", Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: line, LineTo: line}}}
		}
		pool.Changeset("basis:"+code,
			canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
			canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": cite(title, 1), "lang": cite("ja", 1), "kind": cite("official", 1)}),
			canontest.New("r", "release", props{"lang": cite("ja", 1), "format": cite("paperback", 4)}),
			canontest.New("b", "book_release", props{"release_id": canontest.Ref("r"), "isbn13": cite(code, 3),
				"price_amount": cite(c.amount, 2), "price_currency": cite("JPY", 2), "price_basis": cite(c.basis, 2)}),
		)
		if _, err := f.RunOnce(context.Background(), 10); err != nil {
			t.Fatal(err)
		}
		a := pool.Take()
		if len(a) != 1 || a[0].Result != c.result || c.result == "refused" && !strings.Contains(a[0].Detail, "price_basis") {
			t.Errorf("%s %s: %+v, want %s", c.amount, c.basis, a, c.result)
		}
	}
}
