package catalog

import (
	"embed"
	"encoding/json"
	"strconv"
)

//go:embed data/*.json
var files embed.FS
var names = func() map[string]map[string]map[string]string {
	b, e := files.ReadFile("data/names.json")
	if e != nil {
		panic(e)
	}
	var n map[string]map[string]map[string]string
	if e = json.Unmarshal(b, &n); e != nil {
		panic(e)
	}
	return n
}()
var manualTiers = func() map[string]string {
	b, e := files.ReadFile("data/manual-tiers.json")
	if e != nil {
		panic(e)
	}
	var n map[string]string
	if e = json.Unmarshal(b, &n); e != nil {
		panic(e)
	}
	return n
}()

func Name(language, domain, key, fallback string) string {
	if v := names[language][domain][key]; v != "" {
		return v
	}
	return fallback
}
func Item(language string, id int, fallback string) string {
	key := strconv.Itoa(id)
	name := Name(language, "item", key, "")
	if name == "" {
		return fallback
	}
	if tier := manualTiers[key]; tier != "" {
		name += " (" + tier + ")"
	}
	return name
}

// Appearance names come from the style tables, where some weapon styles
// reference a differently named weapon. Only use verified item translations.
type appearanceName struct {
	Item        int
	Simplified  string `json:"zh-Hans"`
	Traditional string `json:"zh-Hant"`
}

var appearanceNames = func() map[string]appearanceName {
	b, err := files.ReadFile("data/appearances.json")
	if err != nil {
		panic(err)
	}
	var n map[string]appearanceName
	if err := json.Unmarshal(b, &n); err != nil {
		panic(err)
	}
	return n
}()

func Appearance(language, name string) string {
	if language == "en" {
		return name
	}
	v := appearanceNames[name]
	if v.Item != 0 {
		return Item(language, v.Item, name)
	}
	if language == "zh-Hans" && v.Simplified != "" {
		return v.Simplified
	}
	if language == "zh-Hant" && v.Traditional != "" {
		return v.Traditional
	}
	return name
}
