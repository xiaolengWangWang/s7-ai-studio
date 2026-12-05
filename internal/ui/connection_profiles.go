package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/service"
)

const profilesKey="connection.profiles.v1"
const maxConnectionProfiles=100
type savedConnection struct {
	Name string
	Config service.Config
}

func (d *Desktop) profiles() ([]savedConnection,error) {
	raw:=d.app.Preferences().String(profilesKey)
	if raw=="" { return nil,nil }
	var profiles []savedConnection
	if err:=json.Unmarshal([]byte(raw),&profiles);err!=nil { return nil,fmt.Errorf("连接配置读取失败：%w",err) }
	return profiles,nil
}

func (d *Desktop) saveProfile(name string,cfg service.Config) error {
	name=strings.TrimSpace(name)
	if name=="" || len([]rune(name))>80 { return fmt.Errorf("配置名称须为 1..80 个字符") }
	if _,err:=cfg.CheckConnectionConfig();err!=nil { return err }
	if s:=d.controller.Snapshot();s.DemoTarget!="" && cfg.Target==s.DemoTarget {
		return fmt.Errorf("不能保存本机演示的临时端口")
	}
	profiles,err:=d.profiles()
	if err!=nil { return err }
	for _,p:=range profiles { if p.Name==name { return fmt.Errorf("配置名称已存在，请先删除旧配置") } }
	if len(profiles)>=maxConnectionProfiles { return fmt.Errorf("最多保存 %d 个配置",maxConnectionProfiles) }
	profiles=append(profiles,savedConnection{name,cfg})
	sort.Slice(profiles,func(i,j int)bool{return profiles[i].Name<profiles[j].Name})
	return d.storeProfiles(profiles)
}
func (d *Desktop) storeProfiles(profiles []savedConnection) error {
	raw,err:=json.Marshal(profiles)
	if err!=nil { return err }
	d.app.Preferences().SetString(profilesKey,string(raw))
	return nil
}
func (d *Desktop) applyProfile(p savedConnection) error {
	s:=d.controller.Snapshot()
	if d.busy!=0 || s.State=="connected" || s.State=="connecting" || s.Reconnecting || s.DemoTarget!="" {
		return fmt.Errorf("请先断开当前设备并停止演示")
	}
	cfg:=p.Config
	if _,err:=cfg.CheckConnectionConfig();err!=nil { return err }
	d.allowWrite.SetChecked(false)
	d.useReadControl()
	d.family.SetSelected(cfg.Family)
	d.target.SetText(cfg.Target)
	d.rack.SetText(strconv.Itoa(cfg.Rack))
	d.slot.SetText(strconv.Itoa(cfg.Slot))
	d.timeout.SetText(strconv.FormatInt(cfg.Timeout.Milliseconds(),10))
	d.localTSAP.SetText(cfg.LocalTSAP)
	d.remoteTSAP.SetText(cfg.RemoteTSAP)
	d.vdb.SetText(strconv.Itoa(cfg.VDB))
	d.voffset.SetText(strconv.FormatUint(uint64(cfg.VOffset),10))
	return nil
}
func (d *Desktop) showSaveProfile() {
	cfg,err:=d.config()
	if err!=nil { dialog.ShowError(err,d.win);return }
	name:=widget.NewEntry()
	name.SetPlaceHolder("例如：1 号换热站")
	dialog.ShowForm("保存连接配置","保存","取消",[]*widget.FormItem{widget.NewFormItem("名称",name)},func(ok bool){
		if ok { if err:=d.saveProfile(name.Text,cfg);err!=nil { dialog.ShowError(err,d.win) } }
	},d.win)
}
func (d *Desktop) showProfiles() {
	profiles,err:=d.profiles()
	if err!=nil { dialog.ShowError(err,d.win);return }
	if len(profiles)==0 { dialog.ShowInformation("连接配置","尚未保存连接配置。",d.win);return }
	names:=make([]string,len(profiles))
	for i,p:=range profiles { names[i]=p.Name }
	selected:=widget.NewSelect(names,nil)
	selected.SetSelected(names[0])
	details:=widget.NewLabel("")
	details.Wrapping=fyne.TextWrapWord
	update:=func(string){ i:=selected.SelectedIndex();if i>=0 { p:=profiles[i];details.SetText(p.Config.Target+" · "+p.Config.Family) } }
	selected.OnChanged=update
	update(selected.Selected)
	var popup *dialog.CustomDialog
	load:=widget.NewButton("加载到当前工作区",func(){
		i:=selected.SelectedIndex();if i<0 { return }
		if err:=d.applyProfile(profiles[i]);err!=nil { dialog.ShowError(err,d.win);return }
		popup.Hide()
	})
	remove:=widget.NewButton("删除配置…",func(){
		i:=selected.SelectedIndex();if i<0 { return }
		name:=profiles[i].Name
		popup.Hide()
		dialog.ShowConfirm("删除连接配置","删除 "+name+"？",func(ok bool){
			if !ok { return }
			current,err:=d.profiles();if err!=nil { dialog.ShowError(err,d.win);return }
			out:=make([]savedConnection,0,len(current))
			for _,p:=range current { if p.Name!=name { out=append(out,p) } }
			if err:=d.storeProfiles(out);err!=nil { dialog.ShowError(err,d.win) }
		},d.win)
	})
	popup=dialog.NewCustom("连接配置管理","关闭",container.NewVBox(selected,details,widget.NewLabel("加载仅填充参数，不会自动连接或控制设备。"),container.NewGridWithColumns(2,load,remove)),d.win)
	popup.Resize(settingsDialogSize(d.win.Canvas().Size(),520,250))
	popup.Show()
}
