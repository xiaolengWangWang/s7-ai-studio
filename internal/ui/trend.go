package ui

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"image/color"
	"math"
	"strconv"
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
type trendSample struct{
	At time.Time
	Raw string
	Value float64
	Valid bool
	Quality string
}
type trendBuffer struct{
	generation uint64
	target string
	order []device.Address
	series map[device.Address][]trendSample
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
func(t *trendBuffer) appendResults(results []device.ReadResult){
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
func(d *Desktop) captureTrend(s service.Snapshot){
	if s.Generation==0||s.State!="connected"{
		if d.trendRefresh!=nil{d.trendRefresh()}
		return
	}
	if d.trends==nil||d.trends.generation!=s.Generation{
		d.trends=&trendBuffer{generation:s.Generation,target:s.Target,series:make(map[device.Address][]trendSample)}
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
// Values are normalized before scaling, avoiding overflow at large magnitudes.
func trendImage(samples []trendSample) fyne.CanvasObject{
	const w,h float32=640,220
	bg:=canvas.NewRectangle(color.NRGBA{R:0xE4,G:0xEB,B:0xE9,A:0xff})
	bg.Resize(fyne.NewSize(w,h))
	items:=[]fyne.CanvasObject{bg}
	lo,hi,_,n:=trendStats(samples)
	if n>0&&len(samples)>1{
		scale:=max(1,math.Abs(lo),math.Abs(hi))
		a,b:=lo/scale,hi/scale
		if a==b{a-=0.05;b+=0.05}
		start,end:=samples[0].At,samples[len(samples)-1].At
		duration:=end.Sub(start).Seconds()
		if duration>0{
			var prev fyne.Position
			hasPrev:=false
			for _,s:=range samples{
				if !s.Valid{hasPrev=false;continue}
				x:=float32(s.At.Sub(start).Seconds()/duration)*(w-24)+12
				y:=h-12-float32((s.Value/scale-a)/(b-a))*(h-24)
				pos:=fyne.NewPos(x,y)
				if hasPrev{
					line:=canvas.NewLine(color.NRGBA{R:0x52,G:0x6F,B:0x82,A:0xff})
					line.Position1=prev;line.Position2=pos;line.StrokeWidth=2
					items=append(items,line)
				}
				dot:=canvas.NewCircle(color.NRGBA{R:0x35,G:0x68,B:0x4F,A:0xff})
				dot.Move(fyne.NewPos(x-2,y-2));dot.Resize(fyne.NewSize(4,4))
				items=append(items,dot)
				prev,hasPrev=pos,true
			}
		}
	}
	return container.NewWithoutLayout(items...)
}
func trendCSV(t *trendBuffer,a device.Address) string{
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w:=csv.NewWriter(&b)
	w.UseCRLF=true
	_ = w.Write([]string{"target","generation","address","type","timestamp","quality","value"})
	for _,s:=range t.series[a]{
		_ = w.Write([]string{t.target,strconv.FormatUint(t.generation,10),a.String(),string(a.Type),s.At.Format(time.RFC3339Nano),s.Quality,s.Raw})
	}
	w.Flush()
	return b.String()
}
func(d *Desktop) showTrend(){
	if d.trendRefresh!=nil{return}
	if d.trends==nil||len(d.trends.order)==0{dialog.ShowInformation("实时趋势","请先读取数值或 BOOL 点位，建议启动轮询。",d.win);return}
	t:=d.trends
	choices:=make([]string,len(t.order))
	for i,a:=range t.order{choices[i]=fmt.Sprintf("%d · %s · %s",i+1,a.String(),a.Type)}
	selectPoint:=widget.NewSelect(choices,nil)
	selectPoint.SetSelectedIndex(0)
	if r,ok:=d.selectedResult();ok{for i,a:=range t.order{if a==r.Address{selectPoint.SetSelectedIndex(i);break}}}
	stats:=widget.NewLabel("")
	stats.Wrapping=fyne.TextWrapWord
	plot:=container.NewStack()
	plotScroll:=container.NewScroll(plot)
	plotScroll.SetMinSize(fyne.NewSize(640,220))
	pause:=widget.NewCheck("暂停刷新",nil)
	refresh:=func(){
		i:=selectPoint.SelectedIndex()
		if i<0||i>=len(t.order){return}
		if d.trends!=t{stats.SetText("原连接已变化；以下为旧会话缓存，不再更新。")}
		if pause.Checked{return}
		samples:=t.series[t.order[i]]
		lo,hi,avg,n:=trendStats(samples)
		status:=fmt.Sprintf("有效 %d / %d · 最小 %.6g · 最大 %.6g · 平均 %.6g",n,len(samples),lo,hi,avg)
		if n==0{status="暂无有效数值"}
		if d.trends!=t{status="旧会话缓存（连接已变化） · "+status}
		if len(samples)>0{status+="\n"+samples[0].At.Local().Format("15:04:05.000")+" — "+samples[len(samples)-1].At.Local().Format("15:04:05.000")}
		stats.SetText(status)
		plot.Objects=[]fyne.CanvasObject{trendImage(samples)}
		plot.Refresh()
	}
	selectPoint.OnChanged=func(string){refresh()}
	pause.OnChanged=func(bool){refresh()}
	export:=widget.NewButton("导出 CSV…",func(){
		i:=selectPoint.SelectedIndex();if i<0||i>=len(t.order){return}
		content:=trendCSV(t,t.order[i])
		save:=dialog.NewFileSave(func(w fyne.URIWriteCloser,err error){
			if err!=nil{dialog.ShowError(err,d.win);return}
			if w==nil{return}
			_,err=w.Write([]byte(content))
			closeErr:=w.Close()
			if err==nil{err=closeErr}
			if err!=nil{dialog.ShowError(err,d.win)}
		},d.win)
		save.SetFileName("点位趋势.csv")
		save.SetFilter(storage.NewExtensionFileFilter([]string{".csv"}))
		save.Show()
	})
	d.trendRefresh=refresh
	refresh()
	content:=container.NewVBox(selectPoint,container.NewHBox(pause,export),stats,plotScroll,widget.NewLabel("最近最多 600 个界面实际收到的样本；非完整历史归档。"))
	popup:=dialog.NewCustom("实时趋势","关闭",content,d.win)
	popup.SetOnClosed(func(){d.trendRefresh=nil})
	popup.Resize(settingsDialogSize(d.win.Canvas().Size(),760,440))
	popup.Show()
}
