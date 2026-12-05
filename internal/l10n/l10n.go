// Package l10n translates application-owned UI text. Clipboard data is never translated.
package l10n

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
)

//go:embed en.json
var englishJSON []byte
var english = func() map[string]string {
	var m map[string]string
	if err := json.Unmarshal(englishJSON, &m); err != nil {
		panic(err)
	}
	return m
}()
var active atomic.Value

func SetLanguage(language string) { active.Store(language) }
func Language() string {
	if v := active.Load(); v != nil {
		return v.(string)
	}
	return "zh-Hans"
}
func T(text string) string { return Tr(Language(), text) }

// Preferred chooses from the languages shipped by GrabVault, in OS preference order.
func Preferred(languages []string) string {
	for _, tag := range languages {
		tag = strings.ToLower(tag)
		if tag == "en" || strings.HasPrefix(tag, "en-") {
			return "en"
		}
		if tag == "zh" || strings.HasPrefix(tag, "zh-") {
			return "zh-Hans"
		}
	}
	return "zh-Hans"
}

var verbs = regexp.MustCompile(`%[-+0-9.#]*[dsfvqwXx]`)

type pattern struct {
	expression  *regexp.Regexp
	translation string
}

var patterns = func() []pattern {
	var keys []string
	for key := range english {
		if verbs.MatchString(key) {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) == len(keys[j]) {
			return keys[i] < keys[j]
		}
		return len(keys[i]) > len(keys[j])
	})
	var out []pattern
	for _, key := range keys {
		indices := verbs.FindAllStringIndex(key, -1)
		var b strings.Builder
		b.WriteString("(?s)^")
		start := 0
		for _, index := range indices {
			b.WriteString(regexp.QuoteMeta(key[start:index[0]]))
			b.WriteString("(.*?)")
			start = index[1]
		}
		b.WriteString(regexp.QuoteMeta(key[start:]))
		b.WriteString("$")
		out = append(out, pattern{regexp.MustCompile(b.String()), english[key]})
	}
	return out
}()

func Tr(language, text string) string {
	if !strings.HasPrefix(strings.ToLower(language), "en") {
		return text
	}
	if value, ok := english[text]; ok {
		return value
	}
	// Status fields can append a native error or path. Keep that payload intact.
	for key, value := range english {
		if strings.HasSuffix(key, "：") && strings.HasPrefix(text, key) {
			return value + text[len(key):]
		}
		if (strings.HasPrefix(key, " · ") || strings.HasPrefix(key, "；")) && strings.HasSuffix(text, key) {
			return Tr(language, strings.TrimSuffix(text, key)) + value
		}
	}
	for _, p := range patterns {
		if match := p.expression.FindStringSubmatch(text); match != nil {
			i := 0
			return verbs.ReplaceAllStringFunc(p.translation, func(string) string {
				i++
				if i < len(match) {
					return match[i]
				}
				return ""
			})
		}
	}
	return text
}
