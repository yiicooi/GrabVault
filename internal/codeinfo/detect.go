// Package codeinfo recognizes snippets without modifying clipboard payloads.
package codeinfo

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

const DetectLimit = 16 * 1024

var rules = []struct {
	language string
	pattern  *regexp.Regexp
}{
	{"PHP", regexp.MustCompile(`<\?php\b`)},
	{"Swift", regexp.MustCompile(`(?m)^\s*(import\s+(SwiftUI|UIKit|Foundation)\b|func\s+\w+[^\n]*->)`)},
	{"Go", regexp.MustCompile(`(?m)^\s*(package\s+\w+|func\s+|type\s+\w+\s+(struct|interface)\b|\w+\s*:=)`)},
	{"Rust", regexp.MustCompile(`(?m)^\s*((pub\s+)?(async\s+)?fn\s+\w+|use\s+\w+::|impl\s+\w+|let\s+mut\s+)`)},
	{"Python", regexp.MustCompile(`(?m)^\s*((async\s+)?def\s+\w+\s*\(|from\s+[\w.]+\s+import\s+|import\s+[\w.]+\s*$|class\s+\w+[^\n]*:)`)},
	{"C#", regexp.MustCompile(`(?m)^\s*(using\s+(System|Microsoft)\b|namespace\s+\w+)|\bConsole\.Write`)},
	{"Java", regexp.MustCompile(`(?m)^\s*(import\s+java\.|public\s+(class|static)\s+)|\bSystem\.out\.`)},
	{"Kotlin", regexp.MustCompile(`(?m)^\s*(suspend\s+)?fun\s+\w+\s*\(`)},
	{"TypeScript", regexp.MustCompile(`(?m)^\s*(export\s+)?(interface\s+\w+|type\s+\w+\s*=|(const|let)\s+\w+\s*:\s*\w+)`)},
	{"JavaScript", regexp.MustCompile(`(?m)^\s*(export\s+(default\s+)?)?((async\s+)?function\b|(const|let|var)\s+\w+\s*=|import\s+.+\s+from\s+|class\s+\w+\s*\{)|=>\s*\{|\bconsole\.\w+\(`)},
	{"C++", regexp.MustCompile(`(?m)^\s*(#include\s*[<"]|template\s*<|using\s+namespace\b)|\bstd::`)},
	{"C", regexp.MustCompile(`(?m)^\s*(int|void|char|double|float)\s+\**\w+\s*\([^\n;]*\)\s*\{`)},
	{"SQL", regexp.MustCompile(`(?is)^\s*(select\s+.+\s+from\s+|insert\s+into\s+|create\s+table\s+|update\s+.+\s+set\s+|delete\s+from\s+|alter\s+table\s+)`)},
	{"Shell", regexp.MustCompile(`(?m)^#![^\n]+|^\s*export\s+\w+=|^\s*if\s+\[.+;\s*then`)},
	{"XML", regexp.MustCompile(`(?i)^\s*<\?xml\b|^\s*<svg\b`)},
	{"HTML", regexp.MustCompile(`(?i)^\s*<!doctype\b|^\s*<(html|div|span|body|head|script|style|button|input)\b`)},
	{"CSS", regexp.MustCompile(`(?s)^\s*[.#@\w][^{}\n]*\{\s*[\w-]+\s*:[^{}]+[;}]`)},
	{"Go", regexp.MustCompile(`(?m)^\s*import\s*(\(|")`)},
}

// Detect bounds classification work even when a clipboard item is enormous.
func Detect(text string) (string, bool) {
	if len(text) > DetectLimit {
		end := DetectLimit
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		text = text[:end]
	}
	s := strings.TrimSpace(text)
	if _, hint, body, ok := fence(s); ok {
		if strings.TrimSpace(body) == "" {
			return "", false
		}
		if hint != "" {
			return hint, true
		}
		language, _ := detectPlain(strings.TrimSpace(body))
		return language, true
	}
	return detectPlain(s)
}

func detectPlain(s string) (string, bool) {
	if strings.HasPrefix(s, "#!") {
		line, _, _ := strings.Cut(s, "\n")
		for _, interpreter := range []struct{ name, language string }{{"python", "Python"}, {"node", "JavaScript"}, {"ruby", "Ruby"}} {
			if strings.Contains(line, interpreter.name) {
				return interpreter.language, true
			}
		}
	}
	if len(s) >= 2 && (s[0] == '{' || s[0] == '[') && json.Valid([]byte(s)) {
		return "JSON", true
	}
	// Long or truncated JSON can still be recognized by an object key.
	if strings.HasPrefix(s, "{") && regexpJSONKey.MatchString(s) {
		return "JSON", true
	}
	for _, rule := range rules {
		if rule.pattern.MatchString(s) {
			return rule.language, true
		}
	}
	return "", false
}

var regexpJSONKey = regexp.MustCompile(`^\{\s*"[^"\n]+"\s*:`)

func fence(s string) (marker, hint, body string, ok bool) {
	if !strings.HasPrefix(s, "```") && !strings.HasPrefix(s, "~~~") {
		return
	}
	header, rest, found := strings.Cut(s, "\n")
	if !found {
		return
	}
	marker, hint, body, ok = s[:3], strings.TrimSpace(header[3:]), rest, true
	if i := strings.LastIndex(body, "\n"); i >= 0 && strings.TrimSpace(body[i+1:]) == marker {
		body = strings.TrimRight(body[:i], "\r\n")
	} else if strings.TrimSpace(body) == marker {
		body = ""
	}
	return
}

func Unfence(text string) string {
	if _, _, body, ok := fence(strings.TrimSpace(text)); ok {
		return body
	}
	return strings.Trim(text, "\r\n")
}
