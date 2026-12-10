package llmclient

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

func (c *Client) Embed(ctx context.Context, scene string, texts []string) ([][]float32, error) {
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := c.postJSON(ctx, "/embeddings", map[string]any{"model": scene, "input": texts}, &out); err != nil {
		return nil, err
	}
	if len(out.Data) != len(texts) {
		return nil, &Error{Kind: ErrKindMalformed, Msg: fmt.Sprintf("%d embeddings for %d texts", len(out.Data), len(texts))}
	}
	vecs := make([][]float32, len(texts))
	for i, d := range out.Data {
		idx := d.Index
		if idx < 0 || idx >= len(vecs) {
			idx = i
		}
		vecs[idx] = d.Embedding
	}
	return vecs, nil
}

type ModerationResult struct {
	Flagged        bool               `json:"flagged"`
	Categories     map[string]bool    `json:"categories"`
	CategoryScores map[string]float64 `json:"category_scores"`
}

type Moderation struct {
	Model   string             `json:"model"`
	Results []ModerationResult `json:"results"`
}

func (c *Client) Moderate(ctx context.Context, scene, input string) (Moderation, error) {
	var out Moderation
	if err := c.postJSON(ctx, "/moderations", map[string]any{"model": scene, "input": input}, &out); err != nil {
		return Moderation{}, err
	}
	if len(out.Results) == 0 {
		return Moderation{}, &Error{Kind: ErrKindMalformed, Msg: "moderation returned no results"}
	}
	return out, nil
}

type Citation struct {
	URL   string
	Title string
}

type SearchResult struct {
	Text      string
	Citations []Citation
}

func (c *Client) WebSearch(ctx context.Context, scene, query, instructions string) (SearchResult, error) {
	body := map[string]any{"model": scene, "input": query, "tools": []map[string]string{{"type": "web_search"}}}
	if instructions != "" {
		body["instructions"] = instructions
	}
	var out responsesBody
	if err := c.postJSON(ctx, "/responses", body, &out); err != nil {
		return SearchResult{}, err
	}
	return out.result(), nil
}

type responsesBody struct {
	Output []struct {
		Type    string `json:"type"`
		Content []struct {
			Type        string `json:"type"`
			Text        string `json:"text"`
			Annotations []struct {
				Type  string `json:"type"`
				URL   string `json:"url"`
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"content"`
	} `json:"output"`
}

func (r responsesBody) result() SearchResult {
	var out SearchResult
	var text strings.Builder
	seen := map[string]bool{}
	for _, item := range r.Output {
		if item.Type != "message" {
			continue
		}
		for _, c := range item.Content {
			if c.Type != "output_text" {
				continue
			}
			text.WriteString(c.Text)
			for _, a := range c.Annotations {
				if a.Type != "url_citation" || a.URL == "" || seen[a.URL] {
					continue
				}
				seen[a.URL] = true
				out.Citations = append(out.Citations, Citation{URL: a.URL, Title: citationTitle(a.Title, a.URL)})
			}
		}
	}
	out.Text = strings.TrimSpace(text.String())
	return out
}

func citationTitle(title, raw string) string {
	t := strings.TrimSpace(title)
	if t != "" && t != raw && strings.Trim(t, "0123456789[]") != "" {
		return t
	}
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return strings.TrimPrefix(u.Host, "www.")
	}
	return raw
}
