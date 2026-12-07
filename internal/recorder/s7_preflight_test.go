package recorder

import (
	"database/sql"
	"bytes"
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
	if err!=nil{t.Fatal(err)}
	if r.Path()==newPath{r.Close();t.Fatal("renamed legacy volume opened")}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	after,err:=os.ReadFile(newPath);if err!=nil||!bytes.Equal(data,after){t.Fatalf("legacy bytes changed: %v",err)}
}

func TestInterruptedInitializationReservesSuccessor(t *testing.T){
	dir:=t.TempDir()
	path:=filepath.Join(dir,"s7-v1600-"+today()+"-001.sqlite3")
	db,err:=sql.Open(driverName,writeDSN(path));if err!=nil{t.Fatal(err)}
	if _,err:=db.Exec(schema);err!=nil{db.Close();t.Fatal(err)}
	if err:=db.Close();err!=nil{t.Fatal(err)}
	before,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
	r,err:=OpenV16Daily(dir);if err!=nil{t.Fatal(err)}
	if r.Path()==path{r.Close();t.Fatal("incomplete volume reopened")}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	after,err:=os.ReadFile(path);if err!=nil||!bytes.Equal(before,after){t.Fatal("incomplete volume changed")}
}
