package recorder

import (
	"database/sql"
	"encoding/binary"
	"path/filepath"
	"strings"

	"s7-ai-studio/internal/device"
)

func isV16Volume(path string) bool {
	return strings.HasPrefix(filepath.Base(path),"s7-v1600-")
}

// Dedicated S7 fields are persisted in the same transaction as packet and
// payload records. Existing legacy databases never get this schema implicitly.
const s7DetailsSchema = `
CREATE TABLE IF NOT EXISTS s7_packet_details (
	packet_id INTEGER PRIMARY KEY REFERENCES packets(id) ON DELETE CASCADE,
	family TEXT NOT NULL,
	operation TEXT NOT NULL,
	pdu_reference INTEGER,
	rosctr INTEGER,
	error_class INTEGER,
	error_code INTEGER
) STRICT;
CREATE TABLE IF NOT EXISTS s7_packet_targets (
	packet_id INTEGER NOT NULL REFERENCES packets(id) ON DELETE CASCADE,
	item_index INTEGER NOT NULL,
	area TEXT NOT NULL,
	db_number INTEGER NOT NULL,
	byte_offset INTEGER NOT NULL,
	bit_offset INTEGER NOT NULL,
	data_type TEXT NOT NULL,
	element_count INTEGER NOT NULL,
	string_length INTEGER NOT NULL,
	symbol TEXT NOT NULL,
	PRIMARY KEY(packet_id,item_index)
) STRICT;
CREATE INDEX IF NOT EXISTS idx_s7_targets_address ON s7_packet_targets(area,db_number,byte_offset,bit_offset);
CREATE INDEX IF NOT EXISTS idx_s7_pdu_reference ON s7_packet_details(pdu_reference) WHERE pdu_reference IS NOT NULL;
`

// Parse only complete, unsegmented S7comm TPKT frames. Invalid or non-S7
// handshakes retain their original raw bytes but have NULL decoded fields.
func s7Header(raw []byte) (ref,rosctr,errorClass,errorCode any) {
	if len(raw)<17 || raw[0]!=3 || raw[1]!=0 || int(binary.BigEndian.Uint16(raw[2:4]))!=len(raw) || raw[4]!=2 || raw[5]!=0xf0 || raw[6]!=0x80 || raw[7]!=0x32 {return}
	kind:=raw[8]
	start:=17
	if kind==3 {start=19} else if kind!=1 && kind!=7 {return}
	if len(raw)<start || int(binary.BigEndian.Uint16(raw[13:15]))+int(binary.BigEndian.Uint16(raw[15:17]))!=len(raw)-start{return}
	ref,rosctr=int(binary.BigEndian.Uint16(raw[11:13])),int(kind)
	if kind==3 {errorClass,errorCode=int(raw[17]),int(raw[18])}
	return
}

func insertS7Details(tx *sql.Tx,id int64,p device.Event) error {
	ref,kind,ec,code:=s7Header(p.Raw)
	if _,err:=tx.Exec("INSERT INTO s7_packet_details(packet_id,family,operation,pdu_reference,rosctr,error_class,error_code) VALUES(?,?,?,?,?,?,?)",id,p.Family,p.Operation,ref,kind,ec,code);err!=nil{return err}
	for i,a:=range p.Targets {
		if _,err:=tx.Exec("INSERT INTO s7_packet_targets(packet_id,item_index,area,db_number,byte_offset,bit_offset,data_type,element_count,string_length,symbol) VALUES(?,?,?,?,?,?,?,?,?,?)",id,i,string(a.Area),a.DBNumber,a.ByteOffset,a.BitOffset,string(a.Type),a.Count,a.StringLength,a.Symbol);err!=nil{return err}
	}
	return nil
}
