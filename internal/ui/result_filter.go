package ui

import (
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2/dialog"
	"s7-ai-studio/internal/device"
)

// The table index is only a view index. Never pass it to a control operation.
func filterResultRows(rows [][]string, results []device.ReadResult, query,quality string, favorites map[string]bool) []int {
	query=strings.ToLower(strings.TrimSpace(query))
	var indices []int
	for i,row:=range rows {
		if len(row)<len(resultHeads)||i>=len(results){continue}
		switch quality {
		case "收藏":if !favorites[favoriteAddressKey(results[i].Address)]{continue}
		case "GOOD","BAD","UNKNOWN":if row[5]!=quality{continue}
		}
		if query!=""&&!strings.Contains(strings.ToLower(strings.Join(row," ")),query){continue}
		indices=append(indices,i)
	}
	return indices
}

func (d *Desktop) refreshResultFilter(){
	if d.table==nil||d.resultSearch==nil||d.resultQuality==nil{return}
	next:=filterResultRows(d.rows,d.snapshot.Results,d.resultSearch.Text,d.resultQuality.Selected,d.favoritePoints)
	if !slices.Equal(next,d.visibleResultRows){
		// A changed mapping invalidates selection. A staged control address
		// is independent, and still requires explicit confirmation.
		d.selectedResultRow=-1
		d.selectedResultAddress=device.Address{}
		d.table.UnselectAll()
		d.visibleResultRows=next
	}
	d.resultFilterInfo.SetText(fmt.Sprintf("%d/%d",len(next),len(d.rows)))
	d.table.Refresh()
	d.updateControls()
}
func(d *Desktop) toggleFavoritePoint(){
	r,ok:=d.selectedResult()
	if !ok{dialog.ShowInformation("点位收藏","请先选中一个结果点位。",d.win);return}
	if d.favoritePoints==nil{d.favoritePoints=make(map[string]bool)}
	key:=favoriteAddressKey(r.Address)
	if d.favoritePoints[key]{delete(d.favoritePoints,key)}else{d.favoritePoints[key]=true}
	if d.favoriteKey!=""{if err:=storeFavoritePoints(d.app.Preferences(),d.favoriteKey,d.favoritePoints);err!=nil{dialog.ShowError(err,d.win)}}
	d.refreshResultFilter()
}
