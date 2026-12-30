package app

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// WindowDialogs uses the dialogs of the operating system.
type WindowDialogs struct{}

func (WindowDialogs) Open(ctx context.Context, title, folder string) (string, error) {
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{Title: title, DefaultDirectory: folder, ShowHiddenFiles: true})
}

func (WindowDialogs) Folder(ctx context.Context, title, folder string) (string, error) {
	return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title, DefaultDirectory: folder, ShowHiddenFiles: true})
}

func (WindowDialogs) Save(ctx context.Context, title, name string) (string, error) {
	return runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{Title: title, DefaultFilename: name})
}
