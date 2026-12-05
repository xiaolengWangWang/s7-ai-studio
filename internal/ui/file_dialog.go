package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
)

const pointTableFolderKey = "pointTable.lastSuccessfulFolder"
const maxPointTableBytes = 16 << 20

// Size is in Fyne logical units, not screen pixels.
func pointTableDialogSize(parent fyne.Size) fyne.Size {
	return fyne.NewSize(min(1100, max(1, parent.Width*0.92)), min(720, max(1, parent.Height*0.90)))
}

type pointTableFilter struct{}

func (pointTableFilter) Matches(uri fyne.URI) bool {
	if uri == nil {
		return false
	}
	switch strings.ToLower(filepath.Ext(uri.Name())) {
	case ".csv", ".xlsx":
		return true
	}
	return false
}

func pointTableStartFolder(last, home string) fyne.ListableURI {
	paths := []string{last}
	if home != "" {
		paths = append(paths, filepath.Join(home, "Downloads"), filepath.Join(home, "Documents"), home)
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			continue
		}
		if dir, err := storage.ListerForURI(storage.NewFileURI(path)); err == nil && dir != nil {
			return dir
		}
	}
	return nil
}

func (d *Desktop) newPointTableDialog() *dialog.FileDialog {
	open := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			if r != nil {
				_ = r.Close()
			}
			dialog.ShowError(err, d.win)
			return
		}
		if err := d.importPointTableReader(r); err != nil {
			dialog.ShowError(err, d.win)
		}
	}, d.win)
	open.SetTitleText("打开点表文件（CSV / XLSX）")
	open.SetConfirmText("导入")
	open.SetDismissText("取消")
	open.SetFilter(pointTableFilter{})
	open.SetView(dialog.ListView)
	home, _ := os.UserHomeDir()
	if dir := pointTableStartFolder(d.app.Preferences().String(pointTableFolderKey), home); dir != nil {
		open.SetLocation(dir)
	}
	open.Resize(pointTableDialogSize(d.win.Canvas().Size()))
	return open
}

func (d *Desktop) openTable() {
	d.newPointTableDialog().Show()
}

func (d *Desktop) importPointTableReader(r fyne.URIReadCloser) error {
	if r == nil {
		return nil
	}
	defer r.Close()
	uri := r.URI()
	if !(pointTableFilter{}).Matches(uri) {
		return fmt.Errorf("请选择 CSV 或 XLSX 点表文件")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxPointTableBytes+1))
	if err != nil {
		return fmt.Errorf("读取点表失败：%w", err)
	}
	if len(data) > maxPointTableBytes {
		return fmt.Errorf("点表文件超过 16 MB")
	}
	if err := d.importTable(uri.Name(), data); err != nil {
		return err
	}
	if uri.Scheme() == "file" {
		// URI.Path may include a leading slash before a Windows drive letter.
		path := uri.Path()
		if len(path) >= 4 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		parent := filepath.Dir(filepath.FromSlash(path))
		if filepath.IsAbs(parent) {
			d.app.Preferences().SetString(pointTableFolderKey, parent)
		}
	}
	return nil
}
