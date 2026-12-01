//go:build windows && integration

package historyui

import (
	"testing"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/history"
)

func TestWindowsFavoriteNoteAndDeleteConfirmation(t *testing.T) {
	a := testApp
	entries, err := a.config.Store.List(a.ctx, history.Query{})
	if err != nil || len(entries) == 0 {
		t.Fatal("test history unavailable", err)
	}
	e := entries[0]
	mygo.RunOnMain(func() { a.show(); a.favoriteEntry(e) })
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		entries, err = a.config.Store.List(a.ctx, history.Query{Favorite: true})
		if err == nil && len(entries) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(entries) == 0 {
		t.Fatal("favorite wasn't saved")
	}
	mygo.RunOnMain(func() { a.editNote(entries[0]); a.noteDraft = "Windows 原生备注测试"; a.saveNote() })
	waitWindows(t, func() bool { return !a.noteSaving && !a.noteOpen })
	entries, err = a.config.Store.List(a.ctx, history.Query{Search: "原生备注"})
	if err != nil || len(entries) != 1 {
		t.Fatal("note wasn't saved or searchable", err)
	}
	mygo.RunOnMain(func() { a.deleteEntry(entries[0]) })
	waitWindows(t, func() bool { return a.confirmOpen })
	if _, err = a.config.Store.Read(a.ctx, e.ID); err != nil {
		t.Fatal("opening confirmation deleted the record")
	}
	if image, err := a.win.CapturePage(); err != nil || len(image) == 0 {
		t.Fatal("native confirmation failed to draw", err)
	}
	mygo.RunOnMain(func() { a.confirmOpen = false; a.confirmation = nil; a.win.Invalidate() })
}
