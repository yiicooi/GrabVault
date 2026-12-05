package clipboard

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/transfer"
	"grabvault/internal/history"
)

func TestNativeFileRepresentationsRoundTripAndTakePriority(t *testing.T) {
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "中文 空格 #%.txt"), filepath.Join(dir, "folder")}
	if err := os.WriteFile(paths[0], []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths[1], 0700); err != nil {
		t.Fatal(err)
	}
	c, err := history.NewFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	data, err := contentData(c)
	if err != nil {
		t.Fatal(err)
	}
	gotPaths, err := data.Files()
	if err != nil || !reflect.DeepEqual(gotPaths, paths) {
		t.Fatal("native files not restored", gotPaths, err)
	}
	items := append(data.Items(), transfer.NewItem(transfer.Bytes(transfer.Text, []byte("fallback"))))
	got, err := readContent(transfer.New(items...))
	if err != nil || got.Kind != history.Files {
		t.Fatal("files were mistaken for text", got, err)
	}
	gotPaths, err = got.FilePaths()
	if err != nil || !reflect.DeepEqual(gotPaths, paths) {
		t.Fatal("read lost file paths", gotPaths, err)
	}
	if err := os.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := contentData(c); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing file was copied", err)
	}
	if err := (Native{}).Write(context.Background(), c); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("native write did not fail before replacing clipboard", err)
	}
}

func TestURIAndTextImageClipboardFallbacks(t *testing.T) {
	url, _ := transfer.URLData("https://example.com/page")
	got, err := readContent(url)
	if err != nil || got.Kind != history.Text || string(got.Data) != "https://example.com/page" {
		t.Fatal("web URL became a file", got, err)
	}
	imageAndText := transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, []byte("png")), transfer.Bytes(transfer.Text, []byte("text"))))
	got, err = readContent(imageAndText)
	if err != nil || got.Kind != history.Image {
		t.Fatal("image priority regressed", got, err)
	}
	if _, err := readContent(transfer.New()); !errors.Is(err, history.ErrEmpty) {
		t.Fatal("empty clipboard accepted", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (Native{}).Write(ctx, history.Content{Kind: history.Text, Data: []byte("unchanged")}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled write entered native clipboard", err)
	}
}
