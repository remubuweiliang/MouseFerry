package main

import (
	"embed"
	"encoding/json"
	"errors"
	"strings"
)

//go:embed locales/*.json
var translations embed.FS

var catalogs = loadCatalogs()

func loadCatalogs() map[string]map[string]string {
	entries, err := translations.ReadDir("locales")
	if err != nil {
		panic(err)
	}
	result := make(map[string]map[string]string, len(entries))
	for _, entry := range entries {
		b, err := translations.ReadFile("locales/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var labels map[string]string
		if err := json.Unmarshal(b, &labels); err != nil {
			panic(err)
		}
		result[strings.TrimSuffix(entry.Name(), ".json")] = labels
	}
	return result
}

// 按系统偏好顺序选择。中文显式指定的字形优先于地区，例如 zh-Hans-TW。
func selectLanguage(preferred ...string) string {
	for _, tag := range preferred {
		parts := strings.Split(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(tag)), "_", "-"), "-")
		if parts[0] == "zh" {
			traditional := false
			for _, sub := range parts[1:] {
				if len(sub) == 1 {
					break
				}
				switch sub {
				case "hans":
					return "zh-Hans"
				case "hant":
					return "zh-Hant"
				case "tw", "hk", "mo":
					traditional = true
				}
			}
			if traditional {
				return "zh-Hant"
			}
			return "zh-Hans"
		}
		if _, ok := catalogs[parts[0]]; ok {
			return parts[0]
		}
	}
	return "en"
}

func tr(lang, key string) string {
	if s := catalogs[lang][key]; s != "" {
		return s
	}
	if s := catalogs["en"][key]; s != "" {
		return s
	}
	return catalogs["en"]["genericError"]
}

func (a *station) localeLocked() string {
	if a.Language != "" {
		return a.Language
	}
	return a.systemLocale
}

func (a *station) localize(key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return tr(a.localeLocked(), key)
}

func (a *station) changeLanguage(lang string) error {
	if lang != "" && catalogs[lang] == nil {
		return errors.New("invalidLanguage")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Language == lang {
		return nil
	}
	cfg := a.settings
	cfg.Language = lang
	if a.save(cfg) != nil {
		return errors.New("languageSaveError")
	}
	return nil
}
