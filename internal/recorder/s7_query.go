package recorder

import (
	"context"
	"database/sql"
	"errors"
)

// S7PacketFilter supports exact protocol-address and PDU reference searches.
// All fields are bound as SQL parameters, never interpolated.
type S7PacketFilter struct {
	SessionID int64
	Area string
	DBNumber *uint16
	ByteOffset *uint32
	BitOffset *uint8
	PDUReference *uint16
	BeforeID int64
	Limit int
}

type S7PacketMatch struct {
	PacketID, SessionID, TimeUS int64
	RequestID uint64
	Direction, Status, Family, Operation string
	PDUReference, ROSCTR, ErrorClass, ErrorCode sql.NullInt64
}

// QueryS7PacketsFile reads one live or archived v1.6 volume without changing
// it. Address conditions must match the same target row.
func QueryS7PacketsFile(ctx context.Context,path string,f S7PacketFilter)([]S7PacketMatch,error){
	if f.Limit<=0 {f.Limit=100}
	if f.Limit>1000 {return nil,errors.New("S7 query limit exceeds 1000")}
	db,err:=readDatabase(path);if err!=nil{return nil,err};defer db.Close()
	query:=`SELECT p.id,p.session_id,p.time,p.request_id,p.direction,p.status,d.family,d.operation,d.pdu_reference,d.rosctr,d.error_class,d.error_code
FROM packets p JOIN s7_packet_details d ON d.packet_id=p.id WHERE 1=1`
	var args []any
	if f.SessionID!=0 {query+=" AND p.session_id=?";args=append(args,f.SessionID)}
	if f.PDUReference!=nil {query+=" AND d.pdu_reference=?";args=append(args,*f.PDUReference)}
	if f.BeforeID>0 {query+=" AND p.id<?";args=append(args,f.BeforeID)}
	if f.Area!=""||f.DBNumber!=nil||f.ByteOffset!=nil||f.BitOffset!=nil {
		query+=" AND EXISTS (SELECT 1 FROM s7_packet_targets t WHERE t.packet_id=p.id"
		if f.Area!="" {query+=" AND t.area=?";args=append(args,f.Area)}
		if f.DBNumber!=nil {query+=" AND t.db_number=?";args=append(args,*f.DBNumber)}
		if f.ByteOffset!=nil {query+=" AND t.byte_offset=?";args=append(args,*f.ByteOffset)}
		if f.BitOffset!=nil {query+=" AND t.bit_offset=?";args=append(args,*f.BitOffset)}
		query+=")"
	}
	query+=" ORDER BY p.id DESC LIMIT ?";args=append(args,f.Limit)
	rows,err:=db.QueryContext(ctx,query,args...);if err!=nil{return nil,err};defer rows.Close()
	out:=make([]S7PacketMatch,0)
	for rows.Next(){
		var m S7PacketMatch
		if err:=rows.Scan(&m.PacketID,&m.SessionID,&m.TimeUS,&m.RequestID,&m.Direction,&m.Status,&m.Family,&m.Operation,&m.PDUReference,&m.ROSCTR,&m.ErrorClass,&m.ErrorCode);err!=nil{return nil,err}
		out=append(out,m)
	}
	return out,rows.Err()
}
