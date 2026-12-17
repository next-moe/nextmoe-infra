package registry

// Source is a place evidence may come from. Fanin grades every value by its
// evidence's source here and ignores the tier a pool row claims (plan 05 §15).
type Source struct {
	Key      string   `json:"key"`
	Kind     string   `json:"kind" enum:"record,host"`
	Hosts    []string `json:"hosts,omitempty"`
	Tier     Tier     `json:"tier,omitempty"`
	Excluded bool     `json:"excluded,omitempty"`
	// MinDelaySeconds is the least gap between two requests to the source,
	// never below its robots.txt Crawl-delay.
	MinDelaySeconds int    `json:"min_delay_seconds,omitempty"`
	Note            string `json:"note"`
}

// Sources registers every allowed record and web host source ordered by
// authority tier (official > registry > retailer > community). Rights-holder
// takedowns are enforced dynamically via host_exclusion / blocklist (notice
// and takedown).
var Sources = []Source{
	// Authoritative bibliographic and industry registries.
	{Key: "ndl", Kind: "record", Tier: TierRegistry, MinDelaySeconds: 3, Note: "NDL Search, NDL bibliographic data; credit 出典：国立国会図書館書誌データ"},
	{Key: "jpro", Kind: "record", Tier: TierRegistry, MinDelaySeconds: 3, Note: "JPRO data relayed by NDL Search"},
	{Key: "openbd", Kind: "record", Hosts: []string{"api.openbd.jp"}, Tier: TierRegistry, MinDelaySeconds: 1, Note: "openBD auxiliary book API (participating publishers & NDL CC-BY)"},
	{Key: "madb", Kind: "record", Tier: TierRegistry, MinDelaySeconds: 2, Note: "Japan Media Arts Database (CC-BY) for manga, anime, and games"},
	{Key: "moepedia", Kind: "record", Tier: TierRegistry, MinDelaySeconds: 2, Note: "Moepedia visual novel registry (WP REST incremental)"},
	{Key: "steam", Kind: "record", Tier: TierOfficial, MinDelaySeconds: 2, Note: "Steam Web API publisher-maintained store metadata"},
	{Key: "bangumi", Kind: "record", Tier: TierCommunity, MinDelaySeconds: 2, Note: "Bangumi Archive / API cross-ACGN community database"},
	{Key: "vndb", Kind: "record", Tier: TierCommunity, MinDelaySeconds: 2, Note: "VNDB database dump / Kana API for visual novels"},
	{Key: "anilist", Kind: "record", Tier: TierCommunity, MinDelaySeconds: 2, Note: "AniList GraphQL API for anime and manga"},
	{Key: "tmdb", Kind: "record", Tier: TierCommunity, MinDelaySeconds: 1, Note: "TMDB API for anime series and films"},

	// Official publisher and authoritative vertical release sites.
	{Key: "kadokawa", Kind: "host", Hosts: []string{"kadokawa.co.jp", "dengekibunko.jp", "mfbunkoj.jp", "fantasiabunko.jp", "sneakerbunko.jp"}, Tier: TierOfficial, MinDelaySeconds: 20, Note: "KADOKAWA official sites; Crawl-delay 20"},
	{Key: "shogakukan", Kind: "host", Hosts: []string{"shogakukan.co.jp", "gagagabunko.jp"}, Tier: TierOfficial, MinDelaySeconds: 10, Note: "Shogakukan official sites; Crawl-delay 10"},
	{Key: "shueisha_dash", Kind: "host", Hosts: []string{"dash.shueisha.co.jp", "shueisha.co.jp"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Shueisha official sites"},
	{Key: "overlap", Kind: "host", Hosts: []string{"over-lap.co.jp"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Overlap official site"},
	{Key: "sbcr", Kind: "host", Hosts: []string{"ga.sbcr.jp", "sbcr.jp"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "SB Creative / GA Bunko official sites"},
	{Key: "kodansha", Kind: "host", Hosts: []string{"kodansha.co.jp", "kc.kodansha.co.jp", "lanove.kodansha.co.jp"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Kodansha official sites; notice-and-takedown"},
	{Key: "hobbyjapan", Kind: "host", Hosts: []string{"firecross.jp", "hobbyjapan.co.jp"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Hobby Japan official sites; stop on WAF challenge"},
	{Key: "tobooks", Kind: "host", Hosts: []string{"tobooks.jp"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "TO Books official site"},
	{Key: "ichijinsha", Kind: "host", Hosts: []string{"ichijinsha.co.jp"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Ichijinsha official site"},
	{Key: "kadokawa_tw", Kind: "host", Hosts: []string{"kadokawa.com.tw"}, Tier: TierOfficial, MinDelaySeconds: 5, Note: "Taiwan Kadokawa official site; Crawl-delay 5"},
	{Key: "chingwin", Kind: "host", Hosts: []string{"ching-win.com.tw"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Chingwin official site; credit 資料提供：青文出版社"},
	{Key: "tongli", Kind: "host", Hosts: []string{"tongli.com.tw"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Tongli official site"},
	{Key: "spp_tw", Kind: "host", Hosts: []string{"spp.com.tw"}, Tier: TierOfficial, MinDelaySeconds: 15, Note: "Sharp Point Press official site"},
	{Key: "ncl_tw", Kind: "host", Hosts: []string{"isbn.ncl.edu.tw"}, Tier: TierRegistry, MinDelaySeconds: 60, Note: "Taiwan National Central Library ISBN registry (全國新書資訊網); ISBN evidence for Taiwanese editions"},
	{Key: "ln_news", Kind: "host", Hosts: []string{"ln-news.com"}, Tier: TierRegistry, MinDelaySeconds: 10, Note: "Authoritative Japanese light-novel release index & news"},

	// Retail channels (fallback tier when official pages lack fields or are offline).
	{Key: "stores", Kind: "host", Hosts: []string{"bookwalker.jp", "amazon.co.jp", "books.rakuten.co.jp"}, Tier: TierRetailer, MinDelaySeconds: 15, Note: "Retail product pages; notice-and-takedown, stop on WAF/CAPTCHA"},
	{Key: "doujin_stores", Kind: "host", Hosts: []string{"dlsite.com", "booth.pm", "getchu.com", "melonbooks.co.jp"}, Tier: TierRetailer, MinDelaySeconds: 10, Note: "Doujin / visual novel storefronts; notice-and-takedown"},

	{Key: "hanmoto", Kind: "host", Hosts: []string{"hanmoto.com", "books.or.jp"}, Excluded: true, Note: "robots forbid"},
	{Key: "books_com_tw", Kind: "host", Hosts: []string{"books.com.tw"}, Excluded: true, Note: "WAF challenge on nearly every request: 195 blocked, 13 circuit trips by 2026-12-17"},
}

func SourceForRecord(key string) (Source, bool) {
	for _, s := range Sources {
		if s.Kind == "record" && s.Key == key {
			return s, true
		}
	}
	return Source{}, false
}

func SourceForHost(host string) (Source, bool) {
	for _, s := range Sources {
		for _, h := range s.Hosts {
			if host == h || len(host) > len(h) && host[len(host)-len(h)-1:] == "."+h {
				return s, true
			}
		}
	}
	return Source{}, false
}
