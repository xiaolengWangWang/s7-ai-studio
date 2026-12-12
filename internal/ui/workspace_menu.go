package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// Less frequent operations live in menus, while reading, polling, import and
// connection controls remain immediately available in the workspace.
type workspaceMenu struct {
	main *fyne.MainMenu
	buttons map[*fyne.MenuItem]*widget.Button
	themes map[*fyne.MenuItem]string
	reconnect *fyne.MenuItem
}

func settingsDialogSize(parent fyne.Size, width, height float32) fyne.Size {
	return fyne.NewSize(min(width, max(1, parent.Width*0.9)), min(height, max(1, parent.Height*0.9)))
}

func newWorkspaceMenu(d *Desktop) *workspaceMenu {
	m := &workspaceMenu{buttons: make(map[*fyne.MenuItem]*widget.Button), themes: make(map[*fyne.MenuItem]string)}
	action := func(label string, b *widget.Button) *fyne.MenuItem {
		item := fyne.NewMenuItem(label, func() {
			if !b.Disabled() && b.Visible() && b.OnTapped != nil {
				b.OnTapped()
			}
		})
		m.buttons[item] = b
		return item
	}
	openPanel := func(title string, panel fyne.CanvasObject) {
		popup := dialog.NewCustom(title, "关闭", container.NewScroll(panel), d.win)
		popup.Resize(settingsDialogSize(d.win.Canvas().Size(), 1000, 650))
		popup.Show()
	}
	history := d.historyPanel()
	updates := d.updates.panel()
	var themes []*fyne.MenuItem
	systemItem := fyne.NewMenuItem(appearanceSystem, func() {
		d.appearance.selector.SetSelected(appearanceSystem)
		m.refresh(d)
	})
	m.themes[systemItem] = appearanceSystem
	themes = append(themes, systemItem)
	for _, id := range appearanceThemeIDs {
		mode := id
		item := fyne.NewMenuItem(appearancePalettes[mode].label, func() {
			d.appearance.selector.SetSelected(mode)
			m.refresh(d)
		})
		m.themes[item] = mode
		themes = append(themes, item)
	}
	appearance := fyne.NewMenuItem("界面主题", nil)
	appearance.ChildMenu = fyne.NewMenu("界面主题", themes...)
	m.reconnect = fyne.NewMenuItem("轮询断线自动重连",func(){
		d.controller.SetAutoReconnect(!d.controller.Snapshot().AutoReconnect)
		d.refresh(d.controller.Snapshot())
	})
	m.main = fyne.NewMainMenu(
		fyne.NewMenu("文件", fyne.NewMenuItem("新建设备工作区…", d.openDeviceWorkspace), fyne.NewMenuItemSeparator(), action("导入点表…", d.importBtn), action("复制结果", d.copyResultBtn),
			action("清除点表", d.clearTableBtn), fyne.NewMenuItemSeparator(), action("打开记录目录", d.openRecordBtn)),
		fyne.NewMenu("连接", fyne.NewMenuItem("保存连接配置…", d.showSaveProfile), fyne.NewMenuItem("导入连接配置…",d.importProfiles), fyne.NewMenuItem("导出连接配置…",d.exportProfiles), fyne.NewMenuItem("连接配置管理…", d.showProfiles), m.reconnect, fyne.NewMenuItemSeparator(), fyne.NewMenuItem("高级连接配置…", func() { d.showAdvanced() }),
			action("检查配置", d.configCheckBtn), fyne.NewMenuItem("分阶段通讯诊断…", d.showConnectionDiagnosis), action("查询设备连接数", d.diagnosticsBtn)),
		fyne.NewMenu("视图", appearance, fyne.NewMenuItem("收藏 / 取消收藏选中点位",d.toggleFavoritePoint), fyne.NewMenuItem("实时趋势…",d.showTrend), fyne.NewMenuItem("历史报文…", func() { openPanel("历史报文", history) })),
		fyne.NewMenu("工具", fyne.NewMenuItem("智能诊断（本地规则）…",d.showSmartDiagnosis), action("启动本机演示", d.demoBtn), action("停止演示", d.stopDemoBtn)),
		fyne.NewMenu("帮助", fyne.NewMenuItem("使用手册", func() { openPanel("S7 AI Studio 帮助手册", helpPanel()) }),
			fyne.NewMenuItem("软件更新…", func() { openPanel("软件更新", updates) })),
	)
	return m
}

func (m *workspaceMenu) refresh(d *Desktop) {
	changed := false
	if m.reconnect != nil && m.reconnect.Checked != d.snapshot.AutoReconnect {
		m.reconnect.Checked=d.snapshot.AutoReconnect
		changed=true
	}
	for item, b := range m.buttons {
		disabled := b.Disabled() || !b.Visible()
		if item.Disabled != disabled {
			item.Disabled = disabled
			changed = true
		}
	}
	for item, mode := range m.themes {
		checked := d.appearance.selector.Selected == mode
		if item.Checked != checked {
			item.Checked = checked
			changed = true
		}
	}
	if changed && m.main != nil {
		m.main.Refresh()
	}
}
