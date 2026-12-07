package recorder

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProductionRejectsRenamedLegacyDatabase(t *testing.T){
	dir:=t.TempDir()
	old:=filepath.Join(dir,"legacy.sqlite3")
	r,err:=Open(old);if err!=nil{t.Fatal(err)}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	data,err:=os.ReadFile(old);if err!=nil{t.Fatal(err)}
	newPath:=filepath.Join(dir,"s7-v1600-"+today()+"-001.sqlite3")
	if err:=os.WriteFile(newPath,data,0600);err!=nil{t.Fatal(err)}
	r,err=OpenV16Daily(dir)
	if r!=nil{r.Close();t.Fatal("renamed legacy volume opened")}
	if !errors.Is(err,ErrS7VolumeFormat){t.Fatalf("wrong error %v",err)}
	after,err:=os.ReadFile(newPath);if err!=nil||!bytes.Equal(data,after){t.Fatalf("legacy bytes changed: %v",err)}
}
