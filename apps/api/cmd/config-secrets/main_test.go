package main

import (
	"bytes"
	"reflect"
	"testing"

	"api/internal/platform/envconfig"
	"api/pkg/secretbox"
)

func ctr(service string, env ...string) container {
	var c container
	c.Config.Labels = map[string]string{"com.docker.compose.service": service}
	c.Config.Env = env
	return c
}

func TestPlanReproducesTheDeployment(t *testing.T) {
	containers := []container{
		ctr("oauth", "JWT_SECRET=j", "KUN_TRUST_CLIENT_SECRET=o", "KUN_IMAGE_S3_BUCKET=b", "KUN_PG_PASSWORD=p"),
		ctr("catalog", "JWT_SECRET=j", "KUN_TRUST_CLIENT_SECRET=f", "KUN_IMAGE_S3_BUCKET=b"),
		ctr("chat", "JWT_SECRET=j", "KUN_TRUST_CLIENT_SECRET=", "KUN_IMAGE_S3_BUCKET=b", "KUN_CHAT_CENTRIFUGO_API_KEY=c"),
		ctr("postgres", "POSTGRES_PASSWORD=p"),
	}
	got := plan(containers, true, wanted("KUN_IMAGE_S3_BUCKET"))
	want := []row{
		{"", "JWT_SECRET", "j"},
		{"", "KUN_IMAGE_S3_BUCKET", "b"},
		{"catalog", "KUN_TRUST_CLIENT_SECRET", "f"},
		{"oauth", "KUN_TRUST_CLIENT_SECRET", "o"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("plan =\n%v\nwant\n%v", got, want)
	}
}

func TestPlanWithoutGlobalKeepsEveryRowScoped(t *testing.T) {
	got := plan([]container{ctr("agent", "JWT_SECRET=j")}, false, wanted(""))
	if !reflect.DeepEqual(got, []row{{"agent", "JWT_SECRET", "j"}}) {
		t.Fatalf("plan = %v", got)
	}
}

func TestCopyTakesOnlyTheNamedRowsOfTheScope(t *testing.T) {
	kek := bytes.Repeat([]byte{7}, 32)
	stored := func(scope, key, value string) envconfig.SecretRow {
		sealed, err := secretbox.Seal(kek, value)
		if err != nil {
			t.Fatal(err)
		}
		return envconfig.SecretRow{ConfigSecret: envconfig.ConfigSecret{Scope: scope, Key: key, Cipher: sealed}}
	}
	existing := []envconfig.SecretRow{
		stored("tools", "KUN_A_CLIENT_ID", "wrong"), stored("catalog", "KUN_A_CLIENT_ID", "right"),
		stored("catalog", "KUN_A_CLIENT_SECRET", "s"), stored("catalog", "KUN_B", "b"),
	}
	got, err := copyPlan(existing, kek, "catalog", "tools", []string{"KUN_A_CLIENT_ID", " KUN_A_CLIENT_SECRET"})
	if err != nil {
		t.Fatal(err)
	}
	want := []row{{"tools", "KUN_A_CLIENT_ID", "right"}, {"tools", "KUN_A_CLIENT_SECRET", "s"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %v, want %v", got, want)
	}
	if _, err := copyPlan(existing, kek, "oauth", "tools", []string{"KUN_A_CLIENT_ID"}); err == nil {
		t.Error("a scope without the row must refuse, not write nothing")
	}
}
