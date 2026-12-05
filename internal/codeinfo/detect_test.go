package codeinfo

import (
	"strings"
	"testing"
)

func TestDetectLanguageAndOrdinaryText(t *testing.T) {
	for _, tc := range []struct {
		text, language string
		code           bool
	}{
		{"普通文字与中文😀", "", false},
		{"from today we start", "", false},
		{"hello = world", "", false},
		{"12345", "", false},
		{"package main\nfunc main() {}", "Go", true},
		{"// 说明\nfunc main() {}", "Go", true},
		{"#!/usr/bin/env python3\nprint('你好')", "Python", true},
		{"from pathlib import Path", "Python", true},
		{"const message = '你好';", "JavaScript", true},
		{"interface User { name: string }", "TypeScript", true},
		{"pub fn main() {}", "Rust", true},
		{"func greet() -> String { return \"hi\" }", "Swift", true},
		{"SELECT * FROM clips;", "SQL", true},
		{"body { color: red; }", "CSS", true},
		{"{\"中文\": [1,2]}", "JSON", true},
		{"```python\nprint('你好')\n```", "python", true},
		{"~~~\nconst n = 1;\n~~~", "JavaScript", true},
		{"```custom\nanything\n```", "custom", true},
		{"```go\n```", "", false},
	} {
		language, ok := Detect(tc.text)
		if language != tc.language || ok != tc.code {
			t.Fatalf("%q: got %q %v, want %q %v", tc.text, language, ok, tc.language, tc.code)
		}
	}
}

func TestDetectionLimitAndUnfence(t *testing.T) {
	if _, ok := Detect(strings.Repeat("说明", DetectLimit) + "\npackage main"); ok {
		t.Fatal("detection scanned beyond the byte limit")
	}
	if got := Unfence("```go\r\nfunc main() {}\r\n```\r\n"); got != "func main() {}" {
		t.Fatalf("fence leaked into preview: %q", got)
	}
}
