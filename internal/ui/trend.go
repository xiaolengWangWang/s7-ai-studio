package ui

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/service"
)

const maxTrendPoints=32
const maxTrendSamples=600
const maxTrendOverlay=6

type trendSample struct {
	At time.Time
	Raw string
	Value float64
	Valid bool
	Quality string
}
type trendBuffer struct {
	generation uint64
	target string
	order []device.Address
	series map[device.Address][]trendSample
	units map[device.Address]string
	truncated bool
}
func trendNumeric(r device.ReadResult)(float64,bool){
	if r.Quality!="GOOD"||r.Address.Count!=1{return 0,false}
	v:=r.Value
	switch v.Type{
	case "BOOL":if v.Boolean{return 1,true};return 0,true
	case "REAL","LREAL":return v.Real,!math.IsNaN(v.Real)&&!math.IsInf(v.Real,0)
	case "BYTE","SINT","USINT","WORD","INT","UINT","DWORD","DINT","UDINT","LWORD","LINT","ULINT":
		n,e:=strconv.ParseFloat(v.Integer,64);return n,e==nil&&!math.IsInf(n,0)&&!math.IsNaN(n)
	}
	return 0,false
}
func newTrendBuffer(target string,generation uint64)*trendBuffer{
	return &trendBuffer{generation:generation,target:target,series:make(map[device.Address][]trendSample),units:make(map[device.Address]string)}
}
func(t *trendBuffer) appendResults(results []device.ReadResult){
	if t.series==nil{t.series=make(map[device.Address][]trendSample)}
	for _,r:=range results{
		if r.Time.IsZero()||r.Address.Count!=1{continue}
		n,ok:=trendNumeric(r)
		if !ok&&r.Quality=="GOOD"{continue}
		series,exists:=t.series[r.Address]
		if !exists{
			if len(t.order)>=maxTrendPoints{continue}
			t.order=append(t.order,r.Address)
		}
		if len(series)>0&&!r.Time.After(series[len(series)-1].At){continue}
		raw:=""
		if r.Quality=="GOOD"{raw=device.FormatValue(r.Value)}
		series=append(series,trendSample{At:r.Time,Raw:raw,Value:n,Valid:ok,Quality:r.Quality})
		if len(series)>maxTrendSamples{series=append([]trendSample(nil),series[len(series)-maxTrendSamples:]...)}
		t.series[r.Address]=series
	}
}
func trendFromPackets(target string,generation uint64,packets []device.Event)*trendBuffer{
	t:=newTrendBuffer(target,generation)
	for _,packet:=range packets{
		for _,result:=range packet.Results{
			if result.Read==nil{continue}
			r:=*result.Read
			if r.Time.IsZero(){r.Time=packet.Time}
			t.appendResults([]device.ReadResult{r})
		}
	}
	return t
}
func(d *Desktop) captureTrend(s service.Snapshot){
	if s.Generation==0||s.State!="connected"{
		if d.trendRefresh!=nil{d.trendRefresh()}
		return
	}
	if d.trends==nil||d.trends.generation!=s.Generation{
		d.trends=newTrendBuffer(s.Target,s.Generation)
	}
	for _,r:=range s.Results{
		if m,ok:=d.meta[pointKey(r.Address.Original)];ok{d.trends.units[r.Address]=m.Unit}
	}
	d.trends.appendResults(s.Results)
	if d.trendRefresh!=nil{d.trendRefresh()}
}
func trendStats(samples []trendSample)(lo,hi,mean float64,n int){
	for _,s:=range samples{
		if !s.Valid{continue}
		if n==0{lo,hi=s.Value,s.Value}else{lo=min(lo,s.Value);hi=max(hi,s.Value)}
		n++
		mean=mean*(float64(n-1)/float64(n))+s.Value/float64(n)
	}
	return
}
func trendCompatible(t *trendBuffer,anchor device.Address)[]device.Address{
	// Do not infer engineering-unit equivalence when the point table did not
	// supply units. Unknown is not the same as a confirmed shared unit.
	unit:=t.units[anchor]
	if unit==""{return []device.Address{anchor}}
	var out []device.Address
	for _,a:=range t.order{if a.Type==anchor.Type&&t.units[a]==unit{out=append(out,a)}}
	return out
}
func trendSelected(t *trendBuffer,selected []string,labels map[string]device.Address)[]device.Address{
	out:=make([]device.Address,0,min(len(selected),maxTrendOverlay))
	for _,label:=range selected{if a,ok:=labels[label];ok&&!containsAddress(out,a)&&len(out)<maxTrendOverlay{out=append(out,a)}}
	return out
}
func containsAddress(list []device.Address,a device.Address)bool{for _,x:=range list{if x==a{return true}};return false}
var trendPalette=[]color.NRGBA{
	{R:0x35,G:0x68,B:0x4F,A:0xff},{R:0x52,G:0x6F,B:0x82,A:0xff},
	{R:0xB0,G:0x78,B:0x3C,A:0xff},{R:0x8A,G:0x62,B:0x91,A:0xff},
	{R:0xB0,G:0x58,B:0x58,A:0xff},{R:0x45,G:0x88,B:0x85,A:0xff},
}
func trendImageMulti(t *trendBuffer,addresses []device.Address)fyne.CanvasObject{
	const w,h float32=720,260
	items:=[]fyne.CanvasObject{canvas.NewRectangle(color.NRGBA{R:0xF4,G:0xF6,B:0xF5,A:0xff})}
	var lo,hi float64
	var start,end time.Time
	n:=0
	for _,a:=range addresses{for _,s:=range t.series[a]{
		if start.IsZero()||s.At.Before(start){start=s.At};if end.IsZero()||s.At.After(end){end=s.At}
		if !s.Valid{continue};if n==0{lo,hi=s.Value,s.Value}else{lo=min(lo,s.Value);hi=max(hi,s.Value)};n++
	}}
	for i:=0;i<5;i++{
		y:=float32(i+1)*(h-24)/5+12
		line:=canvas.NewLine(color.NRGBA{R:0xD8,G:0xDF,B:0xDC,A:0xff});line.Position1=fyne.NewPos(12,y);line.Position2=fyne.NewPos(w-12,y);items=append(items,line)
	}
	if n>0{
		scale:=max(1,math.Abs(lo),math.Abs(hi));a,b:=lo/scale,hi/scale;if a==b{a-=0.05;b+=0.05}
		duration:=end.Sub(start).Seconds()
		for seriesIndex,address:=range addresses{
			var prev fyne.Position;hasPrev:=false
			for _,s:=range t.series[address]{
				if !s.Valid{hasPrev=false;continue}
				x:=float32(0);if duration>0{x=float32(s.At.Sub(start).Seconds()/duration)*(w-24)+12}else{x=w/2}
				y:=h-12-float32((s.Value/scale-a)/(b-a))*(h-24);pos:=fyne.NewPos(x,y)
				if hasPrev{line:=canvas.NewLine(trendPalette[seriesIndex%len(trendPalette)]);line.Position1=prev;line.Position2=pos;line.StrokeWidth=2;items=append(items,line)}
				dot:=canvas.NewCircle(trendPalette[seriesIndex%len(trendPalette)]);dot.Move(fyne.NewPos(x-2,y-2));dot.Resize(fyne.NewSize(4,4));items=append(items,dot)
				prev,hasPrev=pos,true
			}
		}
	}
	plot:=container.NewWithoutLayout(items...);plot.Resize(fyne.NewSize(w,h));return plot
}
func trendCSVMany(t *trendBuffer,addresses []device.Address)string{
	var b bytes.Buffer;b.WriteString("\ufeff")
	w:=csv.NewWriter(&b);w.UseCRLF=true
	_ = w.Write([]string{"target","generation","address","type","unit","timestamp","quality","value"})
	for _,a:=range addresses{for _,s:=range t.series[a]{_ = w.Write([]string{t.target,strconv.FormatUint(t.generation,10),a.String(),string(a.Type),t.units[a],s.At.Format(time.RFC3339Nano),s.Quality,s.Raw})}}
	w.Flush();return b.String()
}
func trendCSV(t *trendBuffer,a device.Address)string{return trendCSVMany(t,[]device.Address{a})}
func(d *Desktop) showTrend(){
	if d.trends==nil||len(d.trends.order)==0{dialog.ShowInformation("实时趋势","请先读取数值或 BOOL 点位，建议启动轮询。",d.win);return}
	d.showTrendBuffer(d.trends,true,"实时采集")
}
func(d *Desktop) showTrendBuffer(t *trendBuffer,live bool,source string){
	if d.trendDialogOpen||t==nil||len(t.order)==0{return}
	d.trendDialogOpen=true
	allChoices:=make([]string,len(t.order));addressByLabel:=make(map[string]device.Address,len(t.order))
	for i,a:=range t.order{label:=fmt.Sprintf("%d · %s · %s",i+1,a.String(),a.Type);if t.units[a]!=""{label+=" · "+t.units[a]};allChoices[i]=label;addressByLabel[label]=a}
	anchor:=widget.NewSelect(allChoices,nil);anchor.SetSelectedIndex(0)
	checks:=widget.NewCheckGroup(nil,nil)
	stats:=widget.NewLabel("");stats.Wrapping=fyne.TextWrapWord
	plot:=container.NewStack();plotScroll:=container.NewScroll(plot);plotScroll.SetMinSize(fyne.NewSize(720,260))
	pause:=widget.NewCheck("暂停刷新",nil)
	labels:=make(map[string]device.Address)
	var refresh func()
	refresh=func(){
		if pause.Checked{return}
		selected:=trendSelected(t,checks.Selected,labels)
		if len(selected)==0{stats.SetText("请选择至少一个点位。");plot.Objects=nil;plot.Refresh();return}
		var summary strings.Builder
		for i,a:=range selected{lo,hi,avg,n:=trendStats(t.series[a]);if i>0{summary.WriteString("\n")};fmt.Fprintf(&summary,"%s：%d 个有效样本 · 最小 %.6g · 最大 %.6g · 平均 %.6g",a.String(),n,lo,hi,avg)}
		if live&&d.trends!=t{summary.WriteString("\n原连接已变化；当前展示旧会话缓存，不再更新。")}
		if t.truncated{summary.WriteString("\n历史查询达到上限，结果可能不完整。")}
		stats.SetText(summary.String());plot.Objects=[]fyne.CanvasObject{trendImageMulti(t,selected)};plot.Refresh()
	}
	updateCompatible:=func(){
		i:=anchor.SelectedIndex();if i<0||i>=len(t.order){return}
		compatible:=trendCompatible(t,t.order[i]);options:=make([]string,0,len(compatible));labels=make(map[string]device.Address,len(compatible))
		for _,a:=range compatible{for _,label:=range allChoices{if addressByLabel[label]==a{options=append(options,label);labels[label]=a;break}}}
		checks.Options=options;checks.Refresh();if len(options)>0{checks.SetSelected([]string{options[0]})};refresh()
	}
	anchor.OnChanged=func(string){updateCompatible()}
	checks.OnChanged=func(selected []string){if len(selected)>maxTrendOverlay{checks.SetSelected(selected[:maxTrendOverlay])};refresh()}
	pause.OnChanged=func(bool){refresh()}
	updateCompatible()
	export:=widget.NewButton("导出所选 CSV…",func(){
		selected:=trendSelected(t,checks.Selected,labels);if len(selected)==0{return};content:=trendCSVMany(t,selected)
		save:=dialog.NewFileSave(func(w fyne.URIWriteCloser,err error){if err!=nil{dialog.ShowError(err,d.win);return};if w==nil{return};_,err=w.Write([]byte(content));closeErr:=w.Close();if err==nil{err=closeErr};if err!=nil{dialog.ShowError(err,d.win)}},d.win)
		save.SetFileName("多点趋势.csv");save.SetFilter(storage.NewExtensionFileFilter([]string{".csv"}));save.Show()
	})
	refreshBtn:=widget.NewButton("刷新",refresh)
	content:=container.NewVBox(widget.NewLabel("选择基准点位后，可叠加同类型、同单位的最多 6 个点位。"),anchor,checks,container.NewHBox(pause,refreshBtn,export),stats,plotScroll,widget.NewLabel(source+" · 每点最多 600 个样本；趋势缓存不是完整历史归档。"))
	popup:=dialog.NewCustom("趋势分析","关闭",content,d.win)
	popup.SetOnClosed(func(){d.trendDialogOpen=false;if live&&d.trendRefresh!=nil{d.trendRefresh=nil}})
	if live{d.trendRefresh=refresh}
	refresh();popup.Resize(settingsDialogSize(d.win.Canvas().Size(),860,600));popup.Show()
}
