package ui

import (
	"testing"
	"fyne.io/fyne/v2/test"
	"s7-ai-studio/internal/device"
)
func TestFavoritesPersistByTargetAndFamily(t *testing.T){
	app:=test.NewApp()
	a,_:=device.ParseAddress("DB1.DBD0","DINT",1)
	key:=favoriteStorageKey("192.168.1.10:102","s7-1200")
	if err:=storeFavoritePoints(app.Preferences(),key,map[string]bool{favoriteAddressKey(a):true});err!=nil{t.Fatal(err)}
	got:=loadFavoritePoints(app.Preferences(),key)
	if !got[favoriteAddressKey(a)]{t.Fatal(got)}
	if len(loadFavoritePoints(app.Preferences(),favoriteStorageKey("192.168.1.11:102","s7-1200")))!=0{t.Fatal("favorites leaked to another PLC")}
	if len(loadFavoritePoints(app.Preferences(),favoriteStorageKey("192.168.1.10:102","s7-1500")))!=0{t.Fatal("favorites leaked to another family")}
}
