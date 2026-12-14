package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"api/pkg/llmclient"
)

func sceneGateway(t *testing.T, answer map[string]func(w http.ResponseWriter)) (*llmclient.Client, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, body.Model)
		answer[body.Model](w)
	}))
	t.Cleanup(srv.Close)
	return llmclient.New(srv.URL+"/v1", "nmk_test"), &asked
}

func gatewayError(status int, code string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":{"message":"x","type":"invalid_request_error","code":"` + code + `"}}`))
	}
}

func TestOnlyAMissingSceneFallsBack(t *testing.T) {
	ctx := context.Background()
	vectors := func(w http.ResponseWriter) { _, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[3,4]}]}`)) }
	for _, tc := range []struct {
		name     string
		agent    func(w http.ResponseWriter)
		fallback bool
	}{
		{"scene missing", gatewayError(http.StatusNotFound, "model_not_found"), true},
		{"scene without routes", gatewayError(http.StatusServiceUnavailable, "no_route"), true},
		{"key not allowed", gatewayError(http.StatusForbidden, "model_not_allowed"), false},
		{"upstream down", gatewayError(http.StatusBadGateway, "upstream"), false},
	} {
		gw, asked := sceneGateway(t, map[string]func(http.ResponseWriter){SceneEmbed: tc.agent, SceneCatalogEmbed: vectors})
		vecs, err := embed(ctx, gw, []string{"a"})
		if tc.fallback && (err != nil || len(vecs) != 1 || vecs[0][0] != 0.6) {
			t.Fatalf("%s: must embed with %s: %v %v", tc.name, SceneCatalogEmbed, vecs, err)
		}
		if !tc.fallback && (err == nil || len(*asked) != 1) {
			t.Fatalf("%s: must fail without touching %s: asked %v, err %v", tc.name, SceneCatalogEmbed, *asked, err)
		}
	}

	gw, asked := sceneGateway(t, map[string]func(http.ResponseWriter){
		SceneSummary: gatewayError(http.StatusNotFound, "model_not_found"),
		SceneAssistant: func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"摘要"},"finish_reason":"stop"}]}`))
		},
	})
	res, err := chatOr(ctx, gw, llmclient.Call{Scene: SceneSummary, Messages: []llmclient.Message{{Role: llmclient.RoleUser, Content: "x"}}}, SceneAssistant)
	if err != nil || res.Text != "摘要" || len(*asked) != 2 {
		t.Fatalf("chat fallback = %+v %v, asked %v", res, err, *asked)
	}
}
