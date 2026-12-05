package ui

import (
	"context"
	"testing"

	"s7-ai-studio/internal/service"
)

func TestIndependentDeviceWorkspaces(t *testing.T) {
	root,c:=desktop(t,"")
	child,err:=root.newDeviceWorkspace()
	if err!=nil {t.Fatal(err)}
	t.Cleanup(func(){child.Shutdown();child.Window().Close()})
	if root.canUpdateWorkspace() || child.canUpdateWorkspace() || child.controller==c ||
		child.controller.Snapshot().RecordDir==c.Snapshot().RecordDir {
		t.Fatal("workspace isolation or update guard failed")
	}
	if err:=c.StartDemo(context.Background());err!=nil {t.Fatal(err)}
	root.refresh(c.Snapshot())
	if err:=child.controller.StartDemo(context.Background());err!=nil {t.Fatal(err)}
	child.refresh(child.controller.Snapshot())
	root.allowWrite.SetChecked(true)
	root.writeValue.SetText("987")
	if child.allowWrite.Checked || child.writeValue.Text!="" || child.target.Text==root.target.Text {
		t.Fatal("write intent or endpoint leaked between workspaces")
	}
	if err:=root.Shutdown();err!=nil {t.Fatal(err)}
	if child.controller.Snapshot().State!="closed" {t.Fatal("child session not closed")}
}
func TestSavedConnectionLoadsWithoutDialOrWriteIntent(t *testing.T) {
	d,c:=desktop(t,"")
	cfg:=service.DefaultConfig()
	cfg.Target="192.0.2.1:102"
	if err:=d.saveProfile("test",cfg);err!=nil {t.Fatal(err)}
	if err:=d.saveProfile("test",cfg);err==nil {t.Fatal("silent overwrite")}
	p,err:=d.profiles()
	if err!=nil || len(p)!=1 {t.Fatalf("profiles %v: %v",p,err)}
	d.allowWrite.SetChecked(true)
	d.writeValue.SetText("123")
	if err:=d.applyProfile(p[0]);err!=nil {t.Fatal(err)}
	if c.Snapshot().State!="disconnected" || d.target.Text!=cfg.Target || d.allowWrite.Checked || d.writeValue.Text!="" {
		t.Fatal("profile load unexpectedly connected or preserved write intent")
	}
}
