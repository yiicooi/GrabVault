package clipboard

import (
	"context"
	"errors"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"

	"grabvault/internal/history"
	"grabvault/internal/platform"
)

var ErrChanged = errors.New("clipboard changed while reading")
var ErrConcealed = errors.New("clipboard content is concealed")

type ClipboardSource interface {
	Watch(func()) func()
	Read(context.Context) (history.Content, error)
	Write(context.Context, history.Content) error
}
type Native struct{}

func (Native) Watch(fn func()) func() { return mygo.Clipboard.OnChanged(fn) }
func (Native) Read(ctx context.Context) (history.Content, error) {
	if err := ctx.Err(); err != nil {
		return history.Content{}, err
	}
	var content history.Content
	var err error
	mygo.RunOnMain(func() {
		if ctx.Err() != nil {
			err = ctx.Err()
			return
		}
		before := platform.ClipboardSequence()
		if platform.ClipboardConcealed() {
			err = ErrConcealed
			return
		}
		var data transfer.Data
		data, err = mygo.Clipboard.Read(transfer.PNG, transfer.Text)
		if err != nil {
			return
		}
		if format, ok := data.Preferred(transfer.PNG, transfer.Text); ok {
			content.Data, err = data.Read(format)
			if format == transfer.PNG {
				content.Kind = history.Image
			} else {
				content.Kind = history.Text
			}
		} else {
			err = history.ErrEmpty
		}
		if platform.ClipboardConcealed() {
			err = ErrConcealed
			return
		}
		if before != platform.ClipboardSequence() {
			err = ErrChanged
		}
	})
	if ctx.Err() != nil {
		return content, ctx.Err()
	}
	return content, err
}
func (Native) Write(ctx context.Context, c history.Content) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f := transfer.Text
	if c.Kind == history.Image {
		f = transfer.PNG
	}
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(f, c.Data))))
}
