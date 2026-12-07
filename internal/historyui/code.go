package historyui

import (
	"bytes"
	"encoding/json"

	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"grabvault/internal/codeinfo"
	"grabvault/internal/l10n"
)

const codePreviewLines = 2000

type codePreview struct {
	language    string
	text        string
	lines       int
	truncated   bool
	light, dark []ui.Span
}

// Prepare on the preview worker. Both palettes are immutable, so switching
// appearance never mutates spans still referenced by a previous rendered frame.
func prepareCode(text, language string, truncated bool) *codePreview {
	body := strings.ReplaceAll(codeinfo.Unfence(text), "\r\n", "\n")
	lang := editor.LanguageNamed(language)
	name := language
	if lang != nil {
		name = lang.Name
	}
	if name == "" {
		name = "代码"
	}
	if lang == nil || lang.Tokenizer == nil {
		lang = editor.LanguageNamed("JavaScript")
	}
	if name == "JSON" && !truncated {
		var formatted bytes.Buffer
		if json.Indent(&formatted, []byte(body), "", "  ") == nil {
			body = formatted.String()
		}
	}
	body = strings.ReplaceAll(body, "\t", "    ")
	// Formatting can expand compact JSON substantially. Bound the result too.
	runes := []rune(body)
	if len(runes) > 20000 {
		body, truncated = string(runes[:20000]), true
	}
	lines := strings.SplitN(body, "\n", codePreviewLines+1)
	if len(lines) > codePreviewLines {
		lines, truncated = lines[:codePreviewLines], true
		body = strings.Join(lines, "\n")
	}
	p := &codePreview{language: name, text: body, lines: len(lines), truncated: truncated}
	light, dark := editor.DefaultTheme(historyLightTheme), editor.DefaultTheme(historyDarkTheme)
	appendSpan := func(text string, kind editor.TokenKind) {
		styleSpan := func(theme *editor.Theme) ui.Span {
			style := theme.Tokens[kind]
			color := style.Color
			if color == (s.Color{}) {
				color = theme.Text
			}
			span := ui.Span{Text: text, Style: s.Of(s.TextColor(color), s.Italic(style.Italic))}
			if style.Bold {
				span.Style = s.Of(span.Style, s.FontWeight(600))
			}
			return span
		}
		p.light = append(p.light, styleSpan(light))
		p.dark = append(p.dark, styleSpan(dark))
	}
	var state uint64
	var tokens []editor.Token
	for i, line := range lines {
		if i > 0 {
			appendSpan("\n", editor.TokenText)
		}
		if lang == nil || lang.Tokenizer == nil {
			appendSpan(line, editor.TokenText)
			continue
		}
		tokens, state = lang.Tokenizer.Tokenize(line, state, tokens[:0])
		start := 0
		for _, token := range tokens {
			appendSpan(line[start:token.End], token.Kind)
			start = token.End
		}
		if start < len(line) {
			appendSpan(line[start:], editor.TokenText)
		}
	}
	return p
}

type codeScrollKey struct {
	id   int64
	wrap bool
}

func (a *Controller) codePreviewView() {
	c := ui.Current()
	p, t := a.previewCode, c.Theme()
	ui.Row().Style(s.Padding(0, 18, 8, 18), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Textf(l10n.T("%s · %d 行"), p.language, p.lines).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		label := "开启换行"
		if a.codeWrap {
			label = "关闭换行"
		}
		ui.Button(l10n.T(label)).Label(l10n.T("切换代码换行")).Style(s.Height(26), s.Padding(0, 8, 0, 8), s.FontSize(11)).OnClick(func() {
			defer a.state.Refresh()
			a.codeWrap = !a.codeWrap
		})
	})
	var scroll ui.Element
	key := codeScrollKey{a.previewID, a.codeWrap}
	if a.codeWrap {
		scroll = ui.ScrollView().Key(key)
	} else {
		scroll = ui.ScrollView().Style(s.Overflow(s.ScrollBoth)).Key(key)
	}
	scroll.Label(l10n.T("代码预览滚动区")).Style(s.Grow(1)).Style(s.Basis(0)).Style(s.MinHeight(0)).Style(s.Padding(4, 18, 16, 18)).Children(func() {
		spans := p.light
		if t.Dark {
			spans = p.dark
		}
		code := ui.Spans(spans).Label(l10n.T("代码内容预览")).Style(s.Font("monospace"), s.FontSize(13), s.LineHeight(1.6)).Selectable()
		if !a.codeWrap {
			code.Style(s.NoWrap(true))
		}
	})
	if p.truncated {
		ui.Text(l10n.T("预览已截断，复制会保留完整内容")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(8, 18), s.MaxLines(2))
	}
}
