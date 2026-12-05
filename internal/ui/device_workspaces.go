package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/dialog"
	"s7-ai-studio/internal/service"
)

const maxDeviceWorkspaces = 8

func (d *Desktop) rootWorkspace() *Desktop {
	if d.parent != nil { return d.parent }
	return d
}

// The root owns all child lifecycles. Each child owns its own controller,
// recorder directory, poll loop, point table and write permissions.
func (d *Desktop) newDeviceWorkspace() (*Desktop,error) {
	root := d.rootWorkspace()
	root.childrenMu.Lock()
	defer root.childrenMu.Unlock()
	if root.childrenClosed || root.updates.pending || root.updates.restarting {
		return nil,errors.New("正在退出或更新，不能新建设备")
	}
	if len(root.children) >= maxDeviceWorkspaces-1 {
		return nil,fmt.Errorf("最多同时打开 %d 个设备工作区",maxDeviceWorkspaces)
	}
	dir := root.controller.Snapshot().RecordDir
	if dir == "" { return nil,errors.New("主工作区记录目录不可用") }
	base := filepath.Join(dir,"devices")
	if err := os.MkdirAll(base,0700); err != nil { return nil,err }
	recordDir,err := os.MkdirTemp(base,"device-")
	if err != nil { return nil,err }
	child := newDesktop(root.app,service.New(service.Options{RecordDir:recordDir}),root.version,root)
	root.children[child] = struct{}{}
	return child,nil
}

func (d *Desktop) openDeviceWorkspace() {
	child,err := d.newDeviceWorkspace()
	if err != nil { dialog.ShowError(err,d.win);return }
	child.Show()
	d.rootWorkspace().updates.refresh()
}

func (d *Desktop) removeDeviceWorkspace(child *Desktop) {
	d.childrenMu.Lock()
	delete(d.children,child)
	closed := d.childrenClosed
	d.childrenMu.Unlock()
	if !closed { d.updates.refresh() }
}

func (d *Desktop) canUpdateWorkspace() bool {
	if d.parent != nil { return false }
	d.childrenMu.Lock()
	defer d.childrenMu.Unlock()
	return !d.childrenClosed && len(d.children)==0
}

func (d *Desktop) closeDeviceWorkspaces() error {
	d.childrenMu.Lock()
	d.childrenClosed = true
	children := make([]*Desktop,0,len(d.children))
	for child := range d.children { children=append(children,child) }
	d.childrenMu.Unlock()
	var err error
	for _,child := range children { err=errors.Join(err,child.Shutdown()) }
	return err
}
