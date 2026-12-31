package service

import (
	_ "embed"
	"encoding/json"
	"strings"

	"api/internal/platform/chat/dto"
)

// reactions.json holds Telegram's animated emoji. The first 33 mirror
// kun-galgame-forum app/constants/reaction.ts (the forum's topic reactions) and
// keep the keys stored since the import. Every other key is the emoji itself:
// a client that only knows the 33 prints an unknown key as it is.
//
//go:embed reactions.json
var reactionsJSON []byte

const classicReactions = 33

type reactionEntry struct {
	Key      string   `json:"key"`
	File     string   `json:"file"`
	Emoji    string   `json:"emoji"`
	Label    string   `json:"label"`
	Category string   `json:"category"`
	Keywords []string `json:"keywords"`
}

var reactionVocabulary = func() []reactionEntry {
	var all []reactionEntry
	if err := json.Unmarshal(reactionsJSON, &all); err != nil {
		panic("chat: reactions.json: " + err.Error())
	}
	return all
}()

var reactionKeys = func() map[string]bool {
	m := make(map[string]bool, len(reactionVocabulary))
	for _, r := range reactionVocabulary {
		m[r.Key] = true
	}
	return m
}()

func knownReaction(key string) bool { return reactionKeys[key] }

func (s *Service) Reactions(all bool) []dto.ReactionOption { return ReactionOptions(all, s.emojiBase) }

func ReactionOptions(all bool, base string) []dto.ReactionOption {
	from := reactionVocabulary
	if !all {
		from = from[:classicReactions]
	}
	out := make([]dto.ReactionOption, len(from))
	for i, r := range from {
		out[i] = dto.ReactionOption{Key: r.Key, Emoji: r.Emoji, Label: r.Label, Category: r.Category, Keywords: r.Keywords}
		if base != "" && r.File != "" {
			moving, still := base+r.File+".webp", base+"still/"+r.File+".webp"
			out[i].ImageURL, out[i].StillURL = &moving, &still
		}
	}
	return out
}

func emojiBase(raw string) string {
	if raw == "" {
		return ""
	}
	return strings.TrimRight(raw, "/") + "/"
}
