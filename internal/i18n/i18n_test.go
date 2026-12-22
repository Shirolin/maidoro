package i18n

import "testing"

func TestMatchLocale(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", En},
		{"en", En},
		{"en-US", En},
		{"en_GB.UTF-8", En},
		{"zh", ZhCN},
		{"zh-CN", ZhCN},
		{"zh_CN.UTF-8", ZhCN},
		{"zh-SG", ZhCN},
		{"zh-Hans-CN", ZhCN},
		{"zh-TW", ZhTW},
		{"zh_TW", ZhTW},
		{"zh-HK", ZhTW},
		{"zh-MO", ZhTW},
		{"zh-Hant", ZhTW},
		{"ja", Ja},
		{"ja-JP", Ja},
		{"ja_JP.UTF-8", Ja},
		{"ko", Ko},
		{"ko-KR", Ko},
		{"fr-FR", En},
	}
	for _, tc := range cases {
		if got := MatchLocale(tc.in); got != tc.want {
			t.Errorf("MatchLocale(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeSetting(t *testing.T) {
	if got := NormalizeSetting(""); got != System {
		t.Fatalf("empty -> %q, want %q", got, System)
	}
	if got := NormalizeSetting("system"); got != System {
		t.Fatalf("system -> %q, want %q", got, System)
	}
	if got := NormalizeSetting("zh-tw"); got != ZhTW {
		t.Fatalf("zh-tw -> %q, want %q", got, ZhTW)
	}
	if got := NormalizeSetting("JA"); got != Ja {
		t.Fatalf("JA -> %q, want %q", got, Ja)
	}
}

func TestCatalogCompleteness(t *testing.T) {
	enDict := catalog[En]
	if len(enDict) == 0 {
		t.Fatal("english catalog is empty")
	}
	for _, loc := range SupportedLocales {
		dict, ok := catalog[loc]
		if !ok {
			t.Fatalf("missing catalog for locale %q", loc)
		}
		for k := range enDict {
			if v := dict[k]; v == "" {
				t.Errorf("locale %q missing or empty key %q", loc, k)
			}
		}
		for k := range dict {
			if _, exists := enDict[k]; !exists {
				t.Errorf("locale %q has extra key %q not in en", loc, k)
			}
		}
	}
}

func TestBondTitle(t *testing.T) {
	for _, loc := range SupportedLocales {
		for lv := 1; lv <= 5; lv++ {
			if title := BondTitle(loc, lv); title == "" || title == "bond.title.1" {
				t.Errorf("BondTitle(%q, %d) returned %q", loc, lv, title)
			}
		}
	}
}

func TestAchievementTitle(t *testing.T) {
	ids := []string{
		"first_focus", "morning_reader", "night_owl",
		"deep_flow", "streak_7", "century_focus",
	}
	for _, loc := range SupportedLocales {
		for _, id := range ids {
			if title := AchievementTitle(loc, id); title == "" || title == "achievement.title."+id {
				t.Errorf("AchievementTitle(%q, %q) returned %q", loc, id, title)
			}
		}
	}
}
