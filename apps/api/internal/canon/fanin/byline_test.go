package fanin

import (
	"context"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/contract"
	"api/internal/canon/registry"
)

func TestTheNameAnOverlapLineOpensWithIsTheAuthor(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	pool := canontest.NewPool()
	n := canontest.ISBN()
	writer, artist := "畑野"+n+"麦", "千道"+n+"リ"
	line := writer + " イラスト／" + artist
	credited := func(lead, url, name string) {
		s := pool.AddSnapshot(url, "聖女"+n+lead+"｜オーバーラップ文庫", line, "ISBN 978-4-8240-2043-7")
		at := func(v any, n int) contract.Candidate {
			return contract.Candidate{Value: canontest.Val(v), Tier: "official", Evidence: []contract.Evidence{{SnapshotID: s.Hash, LineFrom: n, LineTo: n}}}
		}
		pool.Changeset(lead,
			canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
			canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": at("聖女"+n+lead, 1), "lang": at("ja", 1), "kind": at("official", 1)}),
			canontest.New("p", "person", props{}),
			canontest.New("a", "person_alias", props{"person_id": canontest.Ref("p"), "name": at(name, 2)}),
			canontest.New("c", "credit", props{"work_id": canontest.Ref("w"), "alias_id": at("ref:a", 2), "role": at("author", 2)}))
	}
	credited("い", "https://over-lap.co.jp/Form/Product/ProductDetail.aspx?pid="+n, writer)
	credited("ろ", "https://over-lap.co.jp/Form/Product/ProductDetail.aspx?pid="+n+"2", artist)
	credited("は", "https://www.kadokawa.co.jp/product/"+n+"/", writer)
	if _, err := New(fresh("byline"), pool, client).RunOnce(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	want := []string{"written", "refused", "refused"}
	for i, a := range pool.Take() {
		if a.Result != want[i] {
			t.Errorf("row %d: %s %s %s, want %s", i+1, a.Result, a.Code, a.Detail, want[i])
		}
	}
}
