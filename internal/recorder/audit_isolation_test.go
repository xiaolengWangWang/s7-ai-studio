package recorder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditV16ProductionDoesNotOpenLegacyVolume(t *testing.T) {
	dir:=t.TempDir()
	legacy:=filepath.Join(dir,"packets-"+today()+"-001.sqlite3")
	data:=[]byte("legacy database must remain untouched")
	if err:=os.WriteFile(legacy,data,0600);err!=nil {t.Fatal(err)}
	r,err:=OpenV16Daily(dir)
	if err!=nil {t.Fatal(err)}
	if !strings.HasPrefix(filepath.Base(r.Path()),"s7-v1600-") {t.Errorf("unexpected active path: %s",r.Path())}
	files,err:=r.Files()
	if err!=nil || len(files)!=1 || files[0]==legacy {t.Errorf("unexpected volumes: %v %v",files,err)}
	if err:=r.Close();err!=nil {t.Fatal(err)}
	got,err:=os.ReadFile(legacy)
	if err!=nil || string(got)!=string(data) {t.Fatalf("legacy data changed: %v",err)}
}
