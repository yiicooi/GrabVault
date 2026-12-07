package historyui

import (
	"context"
	s "github.com/egoist/mygo/style"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

func TestCodeHighlightPreservesTextAndMultilineState(t *testing.T) {
	p := prepareCode("```go\r\npackage main\r\n/* 开始\r\n仍是注释 */\r\nfunc main() { println(\"你好😀\") }\r\n```", "go", false)
	if p.language != "Go" || strings.Contains(p.text, "```") || p.truncated {
		t.Fatalf("invalid preview: %+v", p)
	}
	var lightText, darkText strings.Builder
	commentColor := editor.DefaultTheme(historyLightTheme).Tokens[editor.TokenComment].Color
	keywordColor := editor.DefaultTheme(historyLightTheme).Tokens[editor.TokenKeyword].Color
	var comment, keyword, themeDifference bool
	for i, span := range p.light {
		lightText.WriteString(span.Text)
		darkText.WriteString(p.dark[i].Text)
		comment = comment || strings.Contains(span.Text, "仍是注释") && s.Resolve(span.Style).TextColor() == commentColor
		keyword = keyword || span.Text == "package" && s.Resolve(span.Style).TextColor() == keywordColor
		themeDifference = themeDifference || s.Resolve(span.Style).TextColor() != s.Resolve(p.dark[i].Style).TextColor()
	}
	if lightText.String() != p.text || darkText.String() != p.text || !comment || !keyword || !themeDifference {
		t.Fatal("tokenization lost text, multiline state or appearance-specific colors", lightText.String(), comment, keyword, themeDifference)
	}
	unknown := prepareCode("```unknown\nconst n = 1;\n```", "unknown", false)
	if unknown.text != "const n = 1;" || unknown.language != "unknown" || len(unknown.light) == 0 {
		t.Fatal("unknown language failed to render")
	}
}

func TestJSONAndLongCodePreviewKeepOriginalCopy(t *testing.T) {
	a, _, _ := actionTestApp(t)
	clipboard := &testutil.MemoryClipboard{}
	a.config.Clipboard = clipboard
	original := "```json\n{\"中文\":[1,2],\"active\":true}\n```"
	e, err := a.config.Store.Add(a.config.Context, history.Content{Kind: history.Text, Data: []byte(original)})
	if err != nil {
		t.Fatal(err)
	}
	a.loadPreview(e)
	if a.previewCode == nil || a.previewCode.language != "JSON" || !strings.Contains(a.previewCode.text, "\n  \"中文\"") {
		t.Fatal("JSON was not formatted in preview", a.previewCode)
	}
	a.copyEntry(e)
	got, err := clipboard.Read(context.Background())
	if err != nil || string(got.Data) != original {
		t.Fatal("preview formatting changed copied bytes", string(got.Data), err)
	}
	long := "package main\n" + strings.Repeat("// 中文😀\n", codePreviewLines+200)
	e, err = a.config.Store.Add(a.config.Context, history.Content{Kind: history.Text, Data: []byte(long)})
	if err != nil {
		t.Fatal(err)
	}
	a.loadPreview(e)
	if a.previewCode == nil || !a.previewCode.truncated || a.previewCode.lines > codePreviewLines || len([]rune(a.previewCode.text)) > 20000 {
		t.Fatal("long preview was not bounded")
	}
	a.copyEntry(e)
	got, _ = clipboard.Read(context.Background())
	if string(got.Data) != long {
		t.Fatal("preview truncation changed copied content")
	}
}

func TestCodePreviewLayoutAndWrapInBothThemes(t *testing.T) {
	a, _, _ := actionTestApp(t)
	body := "import { useState } from \"react\";\n\n// 保存剪贴板内容\nexport function Clipboard() {\n  const [text, setText] = useState(\"你好，GrabVault！\");\n  return { text, setText };\n}"
	e, err := a.config.Store.Add(a.config.Context, history.Content{Kind: history.Text, Data: []byte(body)})
	if err != nil {
		t.Fatal(err)
	}
	a.Filter(history.Query{Category: history.Code})
	for _, size := range [][2]int{{1000, 680}, {800, 500}} {
		a.loadPreview(e)
		a.codeWrap = true
		tt := ui.NewTester(a.view, float32(size[0]), float32(size[1]))
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			for _, label := range []string{"文件", "代码内容预览", "切换代码换行", "复制内容"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
					t.Fatalf("clipped %q at %v dark=%v: %+v", label, size, dark, r)
				}
			}
			if size[0] == 1000 {
				name := "history-code.png"
				if dark {
					name = "history-code-dark.png"
				}
				testutil.WritePreview(t, tt.Image(), name)
			}
		}
		if err := tt.Click("切换代码换行"); err != nil {
			t.Fatal(err)
		}
		if a.codeWrap {
			t.Fatal("wrap toggle did not disable wrapping")
		}
		if err := tt.Click("切换代码换行"); err != nil {
			t.Fatal(err)
		}
		if !a.codeWrap {
			t.Fatal("wrap toggle did not restore wrapping")
		}
	}
}
