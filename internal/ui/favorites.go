package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"s7-ai-studio/internal/device"
)

func favoriteAddressKey(a device.Address)string{
	return fmt.Sprintf("%s|%s|%d",a.String(),a.Type,a.Count)
}
func favoriteStorageKey(target,family string)string{
	sum:=sha256.Sum256([]byte(strings.TrimSpace(target)+"\x00"+strings.TrimSpace(family)))
	return "favorites.v1."+hex.EncodeToString(sum[:])
}
func loadFavoritePoints(p fyne.Preferences,key string)map[string]bool{
	out:=make(map[string]bool)
	if p==nil||key==""{return out}
	var keys []string
	if err:=json.Unmarshal([]byte(p.String(key)),&keys);err!=nil||len(keys)>2048{return out}
	for _,k:=range keys{if k!=""&&len(k)<=512{out[k]=true}}
	return out
}
func storeFavoritePoints(p fyne.Preferences,key string,favorites map[string]bool)error{
	if p==nil||key==""{return fmt.Errorf("收藏存储不可用")}
	keys:=make([]string,0,len(favorites))
	for k,v:=range favorites{if v&&k!=""&&len(k)<=512{keys=append(keys,k)}}
	if len(keys)>2048{return fmt.Errorf("收藏点位超过 2048 个")}
	sort.Strings(keys)
	raw,err:=json.Marshal(keys);if err!=nil{return err}
	p.SetString(key,string(raw))
	return nil
}
