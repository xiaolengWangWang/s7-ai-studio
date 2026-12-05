package ui

import (
	"testing"

	"fyne.io/fyne/v2"
)

func findMenuItem(menu *fyne.MainMenu, label string) *fyne.MenuItem {
	var find func([]*fyne.MenuItem) *fyne.MenuItem
	find = func(items []*fyne.MenuItem) *fyne.MenuItem {
		for _, item := range items {
			if item.Label == label {
				return item
			}
			if item.ChildMenu != nil {
				if got := find(item.ChildMenu.Items); got != nil {
					return got
				}
			}
		}
		return nil
	}
	for _, group := range menu.Items {
		if item := find(group.Items); item != nil {
			return item
		}
	}
	return nil
}

func TestWorkspaceMenusAndCommonOperations(t *testing.T) {
	d, _ := desktop(t, "")
	menu := d.win.MainMenu()
	if menu == nil || len(d.tabs.Items) != 3 {
		t.Fatal("missing menu or extra low-frequency tabs")
	}
	for _, label := range []string{"智能诊断（本地规则）…", "高级连接配置…", "导入连接配置…", "导出连接配置…", "检查配置", "查询设备连接数", "历史报文…", "软件更新…", "使用手册", "深海夜色", "清除点表"} {
		if findMenuItem(menu, label) == nil {
			t.Errorf("missing menu item %s", label)
		}
	}
	if d.connectBtn.Hidden || d.readBtn.Hidden || d.writeBtn.Hidden || d.importBtn.Hidden {
		t.Fatal("frequent controls must remain visible")
	}
	item := findMenuItem(menu, "查询设备连接数")
	if item == nil || !item.Disabled {
		t.Fatal("disconnected diagnostics must be disabled")
	}
	item = findMenuItem(menu, appearancePalettes[appearanceDark].label)
	if item == nil || item.Action == nil {
		t.Fatal("missing theme action")
	}
	item.Action()
	if !item.Checked || d.appearance.selector.Selected != appearanceDark {
		t.Fatal("theme menu state not synchronized")
	}
}

func TestWorkspaceMenuListsAllTenThemes(t *testing.T) {
	d, _ := desktop(t, "")
	menu := d.win.MainMenu()
	if findMenuItem(menu, appearanceSystem) == nil {
		t.Fatal("missing follow-system theme")
	}
	for _, id := range appearanceThemeIDs {
		label := appearancePalettes[id].label
		item := findMenuItem(menu, label)
		if item == nil || item.Action == nil {
			t.Errorf("missing theme menu item %q", label)
		}
	}
	item := findMenuItem(menu, appearancePalettes[appearanceSeaSaltBlue].label)
	item.Action()
	if d.appearance.selector.Selected != appearanceSeaSaltBlue || !item.Checked {
		t.Fatal("theme menu did not switch live or synchronize checked state")
	}
}
