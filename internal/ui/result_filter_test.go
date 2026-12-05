package ui

import (
	"context"
	"testing"

	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/service"
)

func TestFilteredResultSelectionUsesOriginalIndex(t *testing.T){
	d,c:=desktop(t,"")
	if err:=c.StartDemo(context.Background());err!=nil{t.Fatal(err)}
	if err:=c.Read(context.Background(),[]service.Point{{Address:"DB1.DBD0",Type:"DINT",Count:1},{Address:"DB1.DBD4",Type:"DINT",Count:1}});err!=nil{t.Fatal(err)}
	d.refresh(c.Snapshot())
	d.resultSearch.SetText("DB1.DBD4")
	if len(d.visibleResultRows)!=1||d.visibleResultRows[0]!=1{t.Fatal(d.visibleResultRows)}
	d.table.OnSelected(widget.TableCellID{Row:0,Col:0})
	r,ok:=d.selectedResult()
	if !ok||r.Address.ByteOffset!=4{t.Fatal("wrong filtered selection")}
	d.stageSelectedControl()
	if d.controlPoint==nil||d.controlPoint.Address!="DB1.DBD4"{t.Fatal("wrong staged target")}
	d.toggleFavoritePoint()
	d.resultSearch.SetText("")
	d.resultQuality.SetSelected("收藏")
	if len(d.visibleResultRows)!=1||d.visibleResultRows[0]!=1{t.Fatal("favorite filter")}
}
