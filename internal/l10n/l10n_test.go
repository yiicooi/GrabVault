package l10n

import (
	"fmt"
	"testing"
)

func TestTranslationsAndDynamicMessages(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"保存设置", "Save settings"}, {"设置已保存", "Settings saved"},
		{fmt.Sprintf("已加载 %d–%d 条", 1, 100), "Loaded records 1–100"},
		{"已加载 1–100 条 · 下滑继续加载", "Loaded records 1–100 · Scroll for more"},
		{"已清理 7 条记录，释放约 12 MB。", "Removed 7 records, freeing about 12 MB."},
		{"已保存：C:\\截图\\中文.png", "Saved: C:\\截图\\中文.png"},
		{"读取失败：native error", "Read failed: native error"},
		{"arbitrary clipboard 内容", "arbitrary clipboard 内容"},
	} {
		if got := Tr("en-US", tc.in); got != tc.want {
			t.Errorf("Tr(%q)=%q; want %q", tc.in, got, tc.want)
		}
		if got := Tr("zh-Hans", tc.in); got != tc.in {
			t.Fatal("Chinese text changed")
		}
	}
}
func TestCatalogPreservesFormattingArguments(t *testing.T) {
	for key, value := range english {
		if value == "" {
			t.Errorf("empty translation: %q", key)
		}
		a, b := verbs.FindAllString(key, -1), verbs.FindAllString(value, -1)
		if fmt.Sprint(a) != fmt.Sprint(b) {
			t.Errorf("format verbs changed: %q => %q", key, value)
		}
	}
}

func TestPreferredLanguageOrder(t *testing.T) {
	for _, tc := range []struct {
		tags []string
		want string
	}{
		{[]string{"ja-JP", "en-US", "zh-CN"}, "en"},
		{[]string{"zh-TW", "en-US"}, "zh-Hans"},
		{[]string{"de-DE"}, "zh-Hans"}, {nil, "zh-Hans"},
	} {
		if got := Preferred(tc.tags); got != tc.want {
			t.Errorf("Preferred(%v)=%s, want %s", tc.tags, got, tc.want)
		}
	}
}
