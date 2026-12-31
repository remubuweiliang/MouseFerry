package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLanguageSelection(t *testing.T) {
	for _, tc := range []struct{ list, want string }{
		{"", "en"}, {"xx-CA-unknown-language,zh-Hans-CN", "zh-Hans"},
		{"en-US,zh-Hant", "en"}, {"zh", "zh-Hans"}, {"zh_CN", "zh-Hans"},
		{"zh-hant-HK", "zh-Hant"}, {"zh_TW", "zh-Hant"}, {"zh-HK", "zh-Hant"}, {"zh-MO", "zh-Hant"},
		{"zh-SG", "zh-Hans"}, {"zh-Hans-TW", "zh-Hans"}, {"zh-Hant-CN", "zh-Hant"},
		{"xx-XX,zh-TW,en", "zh-Hant"}, {"invalid", "en"},
	} {
		if got := selectLanguage(strings.Split(tc.list, ",")...); got != tc.want {
			t.Errorf("%q resolved to %q, want %q", tc.list, got, tc.want)
		}
	}
}

func TestLanguageSettingKeepsPairingAndSurvivesRestart(t *testing.T) {
	a, b := stations(t)
	a.systemLocale = "zh-Hans"
	b.systemLocale = "en"
	pairStations(t, a, b)
	done, _ := startLink(t, a, b)
	until(t, "online", func() bool { return a.view().Online && b.view().Online })
	before := a.view()
	state := func(raw string) map[string]any {
		t.Helper()
		var v map[string]any
		if err := json.Unmarshal([]byte(a.dispatch(raw)), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := state(`{"op":"state"}`); v["locale"] != "zh-Hans" || v["language"] != nil {
		t.Fatal(v)
	}
	if v := state(`{"op":"language","language":"zh-Hant"}`); v["locale"] != "zh-Hant" || v["language"] != "zh-Hant" || v["error"] != nil {
		t.Fatal(v)
	}
	if after := a.view(); !after.Online || after.Desk.Revision != before.Desk.Revision || after.Peers[0] != before.Peers[0] || b.view().Locale != "en" {
		t.Fatal("language changed the session")
	}
	s, err := openStore(a.dir)
	if err != nil || s.Language != "zh-Hant" || s.Trusted[0].Device.ID != b.id {
		t.Fatal("lost language or peer", err)
	}
	if v := state(`{"op":"language","language":"../../en"}`); v["locale"] != "zh-Hant" || v["error"] != tr("zh-Hant", "invalidLanguage") {
		t.Fatal(v)
	}
	if v := state(`{"op":"language","language":""}`); v["locale"] != "zh-Hans" || v["language"] != nil {
		t.Fatal(v)
	}
	if v := state(`{"op":"open"}`); v["error"] != tr("zh-Hans", "cannotOpen") {
		t.Fatal(v)
	}
	if v := state(`{"op":"language","language":"en"}`); v["locale"] != "en" {
		t.Fatal(v)
	}
	if v := state(`{"op":"open"}`); v["error"] != tr("en", "cannotOpen") {
		t.Fatal(v)
	}
	if r := b.dispatch(`{"op":"language","language":"zh-Hant"}`); !strings.Contains(r, `"locale":"zh-Hant"`) {
		t.Fatal(r)
	}
	a.close()
	finished(t, done)
}

func TestLanguageUpgradeAndFallback(t *testing.T) {
	dir := t.TempDir()
	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.settings
	cfg.Paused = true
	cfg.Language = "not-supported"
	raw, _ := json.Marshal(cfg)
	if err = os.WriteFile(filepath.Join(dir, "settings.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	restored, err := openStore(dir)
	if err != nil || restored.Language != "" || !restored.Paused || restored.id != s.id {
		t.Fatal("fallback affected existing settings", err)
	}
	if tr("zz", "pause") != tr("en", "pause") || tr("en", "pause") == "" {
		t.Fatal("missing fallback")
	}
}

func TestAllTranslationsHaveMatchingPlaceholders(t *testing.T) {
	for _, lang := range []string{"en", "zh-Hans", "zh-Hant"} {
		if len(catalogs[lang]) == 0 {
			t.Fatalf("missing %s", lang)
		}
	}
	for lang, dict := range catalogs {
		if len(dict) != len(catalogs["en"]) {
			t.Errorf("%s has %d entries, expected %d", lang, len(dict), len(catalogs["en"]))
		}
		for key, base := range catalogs["en"] {
			v := dict[key]
			if strings.TrimSpace(v) == "" || strings.Count(v, "{seconds}") != strings.Count(base, "{seconds}") {
				t.Errorf("invalid translation %s / %s", lang, key)
			}
		}
	}
}

func TestLanguageChangePreservesPairingPrompt(t *testing.T) {
	mac, pc := stations(t)
	done := propose(t, mac, pc)
	prompt := pc.view()
	if err := pc.changeLanguage("zh-Hant"); err != nil {
		t.Fatal(err)
	}
	current := pc.view()
	if current.Code != prompt.Code || current.Ticket != prompt.Ticket || current.Stage != "show" || current.Locale != "zh-Hant" {
		t.Fatal("UI language replaced an in-progress request")
	}
	pc.cancelPairing()
	finished(t, done)
	mac.mu.Lock()
	mac.networkError = "offline"
	mac.mu.Unlock()
	if mac.view().Message != tr("en", "offline") {
		t.Fatal(mac.view().Message)
	}
	if err := mac.changeLanguage("zh-Hans"); err != nil {
		t.Fatal(err)
	}
	if mac.view().Message != tr("zh-Hans", "offline") {
		t.Fatal("stale network message")
	}
}

func TestPanelEmbedsTranslations(t *testing.T) {
	page := panelHTML()
	if !strings.Contains(page, `aria-controls="languageMenu"`) {
		t.Fatal("missing language selector")
	}
	for lang, dict := range catalogs {
		if !strings.Contains(page, dict["languageName"]) || !strings.Contains(page, dict["accessHint"]) {
			t.Errorf("catalog missing %s", lang)
		}
	}
	for _, key := range regexp.MustCompile(`data-(?:i18n|label|tip|placeholder)="(\w+)"`).FindAllStringSubmatch(panel, -1) {
		if catalogs["en"][key[1]] == "" {
			t.Errorf("missing UI translation %s", key[1])
		}
	}
	for _, key := range regexp.MustCompile(`\bt\("([a-zA-Z0-9]+)"\)`).FindAllStringSubmatch(panelScript, -1) {
		if catalogs["en"][key[1]] == "" {
			t.Errorf("missing dynamic label %s", key[1])
		}
	}
	for _, stage := range []string{"connecting", "enter", "show", "compare", "approve", "saving"} {
		if catalogs["en"]["pair_"+stage] == "" || catalogs["en"]["detail_"+stage] == "" {
			t.Errorf("incomplete dialog %s", stage)
		}
	}
	if regexp.MustCompile(`\p{Han}`).MatchString(panel + panelScript) {
		t.Fatal("hardcoded interface copy outside the catalogs")
	}
}

func TestBuildDetailsInHelp(t *testing.T) {
	dir := `D:\常用工具\Games & Apps\MouseFerry`
	page := renderPanel("0.3.3-test", dir)
	for _, expected := range []string{"0.3.3-test", `D:\常用工具\Games &amp; Apps\MouseFerry`} {
		if strings.Count(page, expected) != 1 {
			t.Fatal("missing or repeated build information", expected)
		}
	}
	if strings.Contains(page, dir) || strings.Contains(page, "<!--INSTALL_DIR-->") || strings.Contains(page, "<!--VERSION-->") {
		t.Fatal("unescaped or unresolved build information")
	}
	if strings.Contains(renderPanel("dev", ""), "Games &amp; Apps") {
		t.Fatal("another installation inherited this path")
	}
}

func TestWindowsSetupPagesAndTranslations(t *testing.T) {
	b, err := os.ReadFile("installer.nsi")
	if err != nil {
		t.Fatal(err)
	}
	var pages []string
	for _, match := range regexp.MustCompile(`(?m)^\s*!insertmacro MUI_PAGE_(\w+)`).FindAllSubmatch(b, -1) {
		pages = append(pages, string(match[1]))
	}
	if strings.Join(pages, " ") != "WELCOME DIRECTORY INSTFILES FINISH" {
		t.Errorf("expected a destination folder before installing, got %v", pages)
	}
	for _, match := range regexp.MustCompile(`\$\((setup\w+)\)`).FindAllSubmatch(b, -1) {
		for lang, dict := range catalogs {
			if dict[string(match[1])] == "" {
				t.Errorf("missing %s installer translation for %s", lang, match[1])
			}
		}
	}
}

func TestFailedLanguageRequestKeepsCurrentSelection(t *testing.T) {
	a, _ := stations(t)
	if err := a.changeLanguage("zh-Hant"); err != nil {
		t.Fatal(err)
	}
	// 使用普通文件代替设置目录，触发真实的写入失败。
	a.dir = filepath.Join(a.dir, "settings.json")
	for _, tc := range []struct{ raw, key string }{
		{`{"op":"language"}`, "invalidLanguage"},
		{`{"op":"language","language":null}`, "invalidLanguage"},
		{`{"op":"language","language":"en"}`, "languageSaveError"},
	} {
		var v struct {
			Language string `json:"language"`
			Locale   string `json:"locale"`
			Error    string `json:"error"`
		}
		if err := json.Unmarshal([]byte(a.dispatch(tc.raw)), &v); err != nil {
			t.Fatal(err)
		}
		if v.Locale != "zh-Hant" || v.Language != "zh-Hant" || v.Error != tr("zh-Hant", tc.key) {
			t.Fatalf("lost previous language %+v", v)
		}
	}
}
