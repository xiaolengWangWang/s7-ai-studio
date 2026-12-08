package ui

import (
	"encoding/json"
	"bytes"
	"io"
	"path/filepath"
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
	d.readMode.SetSelected(readModeLabel(cfg.ReadMode))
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

const maxProfileExportBytes=1<<20
type profileExport struct {
	Version int `json:"version"`
	Profiles []savedConnection `json:"profiles"`
}
type profileJSONFilter struct{}
func(profileJSONFilter) Matches(uri fyne.URI)bool{return uri!=nil&&strings.EqualFold(filepath.Ext(uri.Name()),".json")}

func validateProfileList(profiles []savedConnection)error{
	if len(profiles)>maxConnectionProfiles{return fmt.Errorf("连接配置最多 %d 组",maxConnectionProfiles)}
	seen:=make(map[string]bool,len(profiles))
	for i,p:=range profiles{
		name:=strings.TrimSpace(p.Name)
		if name==""||len([]rune(name))>80{return fmt.Errorf("第 %d 组配置名称无效",i+1)}
		if name!=p.Name{return fmt.Errorf("第 %d 组配置名称含首尾空格",i+1)}
		if seen[name]{return fmt.Errorf("配置名称重复：%s",name)}
		seen[name]=true
		if _,err:=p.Config.CheckConnectionConfig();err!=nil{return fmt.Errorf("配置 %q 无效：%w",name,err)}
	}
	return nil
}
func encodeProfileExport(profiles []savedConnection)([]byte,error){
	if err:=validateProfileList(profiles);err!=nil{return nil,err}
	data,err:=json.MarshalIndent(profileExport{Version:1,Profiles:profiles},"","  ")
	if err!=nil{return nil,err}
	if len(data)>maxProfileExportBytes{return nil,fmt.Errorf("导出文件超过 1 MB")}
	return append(data,'\n'),nil
}
func decodeProfileExport(data []byte)([]savedConnection,error){
	if len(data)==0||len(data)>maxProfileExportBytes{return nil,fmt.Errorf("配置文件为空或超过 1 MB")}
	dec:=json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc profileExport
	if err:=dec.Decode(&doc);err!=nil{return nil,fmt.Errorf("配置 JSON 格式错误：%w",err)}
	var extra any
	if err:=dec.Decode(&extra);err!=io.EOF{return nil,fmt.Errorf("配置文件包含多余内容")}
	if doc.Version!=1{return nil,fmt.Errorf("不支持的配置文件版本：%d",doc.Version)}
	if err:=validateProfileList(doc.Profiles);err!=nil{return nil,err}
	return doc.Profiles,nil
}
func mergeImportedProfiles(existing,incoming []savedConnection)([]savedConnection,error){
	if err:=validateProfileList(existing);err!=nil{return nil,err}
	if err:=validateProfileList(incoming);err!=nil{return nil,err}
	merged:=append([]savedConnection(nil),existing...)
	seen:=make(map[string]bool,len(existing)+len(incoming))
	for _,p:=range existing{seen[p.Name]=true}
	for _,p:=range incoming{
		if seen[p.Name]{return nil,fmt.Errorf("配置名称已存在：%s；未导入任何配置",p.Name)}
		seen[p.Name]=true
		merged=append(merged,p)
	}
	if len(merged)>maxConnectionProfiles{return nil,fmt.Errorf("导入后超过 %d 组配置；未导入任何配置",maxConnectionProfiles)}
	sort.Slice(merged,func(i,j int)bool{return merged[i].Name<merged[j].Name})
	return merged,nil
}
func(d *Desktop) exportProfiles(){
	profiles,err:=d.profiles();if err!=nil{dialog.ShowError(err,d.win);return}
	data,err:=encodeProfileExport(profiles);if err!=nil{dialog.ShowError(err,d.win);return}
	save:=dialog.NewFileSave(func(w fyne.URIWriteCloser,err error){
		if err!=nil{dialog.ShowError(err,d.win);return};if w==nil{return}
		_,writeErr:=w.Write(data);closeErr:=w.Close();if writeErr==nil{writeErr=closeErr}
		if writeErr!=nil{dialog.ShowError(writeErr,d.win);return}
		dialog.ShowInformation("导出完成",fmt.Sprintf("已导出 %d 组连接配置。文件仅包含连接参数，不包含密码。",len(profiles)),d.win)
	},d.win)
	save.SetFileName("S7-AI-Studio-连接配置.json")
	save.SetFilter(profileJSONFilter{})
	save.Show()
}
func(d *Desktop) importProfiles(){
	open:=dialog.NewFileOpen(func(r fyne.URIReadCloser,err error){
		if err!=nil{if r!=nil{_ = r.Close()};dialog.ShowError(err,d.win);return};if r==nil{return}
		defer r.Close()
		if !(profileJSONFilter{}).Matches(r.URI()){dialog.ShowError(fmt.Errorf("请选择 JSON 配置文件"),d.win);return}
		data,err:=io.ReadAll(io.LimitReader(r,maxProfileExportBytes+1));if err!=nil{dialog.ShowError(err,d.win);return}
		incoming,err:=decodeProfileExport(data);if err!=nil{dialog.ShowError(err,d.win);return}
		existing,err:=d.profiles();if err!=nil{dialog.ShowError(err,d.win);return}
		merged,err:=mergeImportedProfiles(existing,incoming);if err!=nil{dialog.ShowError(err,d.win);return}
		if err=d.storeProfiles(merged);err!=nil{dialog.ShowError(err,d.win);return}
		dialog.ShowInformation("导入完成",fmt.Sprintf("成功导入 %d 组连接配置。不会自动连接 PLC。",len(incoming)),d.win)
	},d.win)
	open.SetTitleText("导入连接配置 JSON")
	open.SetConfirmText("导入")
	open.SetFilter(profileJSONFilter{})
	open.Show()
}
