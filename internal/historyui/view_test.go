package historyui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/testutil"
)

func TestHistoryViewLayout(t *testing.T) {
	a := New(Config{})
	a.selected, a.previewID, a.previewText, a.status = 0, 1, "你好，GrabVault！\n这是保存在本机的剪贴板内容。", "本地记录已开启"
	a.items = []history.Entry{{ID: 1, Kind: history.Text, Name: "你好，GrabVault！", Bytes: 72, Created: time.Date(2026, 11, 30, 18, 0, 0, 0, time.Local), Used: time.Date(2026, 11, 30, 18, 0, 0, 0, time.Local), Pinned: true, Favorite: true, Note: "项目资料：保留这段内容，后续补充使用说明。"}, {ID: 2, Kind: history.Image, Name: "截图 2026-11-30 17:56:02", Bytes: 124000}}
	a.counts = history.CategoryCounts{history.Words: 1, history.Pictures: 1}
	for _, size := range [][2]int{{1000, 680}, {800, 500}} {
		tt := ui.NewTester(a.view, float32(size[0]), float32(size[1]))
		for _, label := range []string{"GrabVault", "GrabVault 图标", "区域截图", "全屏截图", "设置", "按月份清理", "搜索历史", "全部记录", "筛选收藏", "筛选备注", "筛选置顶", "历史列表面板", "内容预览面板", "复制内容", "取消收藏", "取消置顶", "编辑备注", "删除记录"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
				t.Fatalf("%q clipped at %v: %+v %t", label, size, r, ok)
			}
		}
		list, _ := tt.Find("历史列表面板")
		preview, _ := tt.Find("内容预览面板")
		if list.X < 16 || preview.X-list.X-list.W < 12 || preview.Y != list.Y || preview.H != list.H || preview.X+preview.W > float32(size[0]-76) {
			t.Fatalf("panes lost their insets or spacing at %v: list=%+v preview=%+v", size, list, preview)
		}
		for _, label := range []string{"复制内容", "取消收藏", "取消置顶", "编辑备注", "删除记录"} {
			r, _ := tt.Find(label)
			if r.X < float32(size[0]-80) {
				t.Fatalf("action %q wasn't placed on the right rail: %+v", label, r)
			}
		}
		card, _ := tt.Find("历史记录 1")
		ordinal, ok := tt.Find("记录序号 1")
		if !ok || ordinal.X < card.X+card.W/2 || ordinal.Y < card.Y+card.H/2 || ordinal.X+ordinal.W > card.X+card.W || ordinal.Y+ordinal.H > card.Y+card.H || card.X+card.W-(ordinal.X+ordinal.W) > 12 || card.Y+card.H-(ordinal.Y+ordinal.H) > 14 {
			t.Fatalf("ordinal isn't at the card's bottom right at %v: card=%+v ordinal=%+v", size, card, ordinal)
		}
		if size[0] == 1000 {
			testutil.WritePreview(t, tt.Image(), "history-light.png")
			tt.SetDark(true)
			testutil.WritePreview(t, tt.Image(), "history-dark.png")
		} else {
			testutil.WritePreview(t, tt.Image(), "history-compact.png")
			tt.SetDark(true)
			testutil.WritePreview(t, tt.Image(), "history-compact-dark.png")
		}
	}
}

func TestEmptyHistoryView(t *testing.T) {
	a := New(Config{})
	tt := ui.NewTester(a.view, float32(1000), float32(680))
	if !tt.HasText("复制一段文字或图片\n它会出现在这里") {
		t.Fatal("empty-state instructions missing")
	}
}
