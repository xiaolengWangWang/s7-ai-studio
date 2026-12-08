package s7

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

// FrameField reports actual byte offsets in a captured TPKT. Inspection is
// passive: it never makes an invalid packet acceptable to the live codec.
type FrameField struct {
	Offset,Length int
	Name,Value string
}

func InspectFrame(raw []byte) []FrameField {
	var out []FrameField
	add:=func(off,n int,name,value string){out=append(out,FrameField{off,n,name,value})}
	fail:=func(off int,msg string)[]FrameField{add(off,0,"解析停止",msg);return out}
	u16:=func(off int)int{return int(binary.BigEndian.Uint16(raw[off:off+2]))}
	hx:=func(b []byte)string{if len(b)>32{return strings.ToUpper(hex.EncodeToString(b[:32]))+"…"};return strings.ToUpper(hex.EncodeToString(b))}
	if len(raw)<4{return fail(len(raw),"TPKT 头不完整")}
	add(0,1,"TPKT 版本",fmt.Sprint(raw[0]))
	add(1,1,"TPKT 保留字节",fmt.Sprintf("0x%02X",raw[1]))
	add(2,2,"TPKT 长度",fmt.Sprint(u16(2)))
	if raw[0]!=3||raw[1]!=0||u16(2)!=len(raw){return fail(2,"TPKT 版本、保留字节或长度异常")}
	if len(raw)<6{return fail(len(raw),"COTP 头不完整")}
	li:=int(raw[4])
	add(4,1,"COTP LI",fmt.Sprint(li))
	add(5,1,"COTP 类型",fmt.Sprintf("0x%02X",raw[5]))
	end:=5+li
	if li<1||end>len(raw){return fail(4,"COTP 长度越界")}
	switch raw[5]{
	case 0xe0,0xd0:
		if li<6{return fail(4,"CR/CC 头不完整")}
		add(6,2,"目标引用",fmt.Sprint(u16(6)))
		add(8,2,"源引用",fmt.Sprint(u16(8)))
		add(10,1,"协议类别",fmt.Sprintf("0x%02X",raw[10]))
		for i:=11;i<end;{
			if end-i<2{return fail(i,"COTP 参数头不完整")}
			code,n:=raw[i],int(raw[i+1])
			if n>end-i-2{return fail(i,"COTP 参数长度越界")}
			name:=fmt.Sprintf("COTP 参数 0x%02X",code)
			if code==0xc1{name="源 TSAP"}else if code==0xc2{name="目标 TSAP"}else if code==0xc0{name="TPDU 大小代码"}
			add(i,2+n,name,hx(raw[i+2:i+2+n]))
			i+=2+n
		}
		if end!=len(raw){return fail(end,"CR/CC 存在额外字节")}
		return out
	case 0xf0:
		if li!=2||len(raw)<7{return fail(4,"不支持的 COTP DT 头")}
		add(6,1,"EOT / TPDU 编号",fmt.Sprintf("0x%02X",raw[6]))
		if raw[6]!=0x80{return fail(6,"分段或非标准 COTP DT，不继续解释")}
	default:return fail(5,"不支持的 COTP 类型")
	}
	if len(raw)<17||raw[7]!=0x32{return fail(7,"S7 头不完整或协议标识不匹配")}
	add(7,1,"S7 协议标识","0x32")
	kind:=raw[8]
	kindName:=map[byte]string{1:"JOB",3:"ACK_DATA",7:"USERDATA"}[kind]
	if kindName==""{return fail(8,"不支持的 S7 消息类型")}
	add(8,1,"ROSCTR",kindName)
	add(9,2,"冗余标识",fmt.Sprintf("0x%04X",u16(9)))
	add(11,2,"PDU 引用",fmt.Sprint(u16(11)))
	pl,dl:=u16(13),u16(15)
	add(13,2,"参数长度",fmt.Sprint(pl))
	add(15,2,"数据长度",fmt.Sprint(dl))
	start:=17
	if kind==3{
		if len(raw)<19{return fail(17,"ACK_DATA 错误字段不完整")}
		add(17,1,"全局错误类",fmt.Sprintf("0x%02X",raw[17]))
		add(18,1,"全局错误码",fmt.Sprintf("0x%02X",raw[18]))
		start=19
	}
	if pl+dl!=len(raw)-start{return fail(start,"参数和数据长度与实际帧不符")}
	if pl==0{return out}
	data:=start+pl
	fn:=raw[start]
	add(start,1,"功能码",fmt.Sprintf("0x%02X",fn))
	if fn==0xf0&&pl==8{
		add(start+2,2,"MaxAmQ 调用方",fmt.Sprint(u16(start+2)))
		add(start+4,2,"MaxAmQ 被调用方",fmt.Sprint(u16(start+4)))
		add(start+6,2,"PDU 长度",fmt.Sprint(u16(start+6)))
		return out
	}
	if (fn!=4&&fn!=5)||pl<2||(kind!=1&&kind!=3){
		if dl>0{add(data,dl,"原始数据区",hx(raw[data:]))}
		return out
	}
	count:=int(raw[start+1])
	add(start+1,1,"项数量",fmt.Sprint(count))
	if count==0{return fail(start+1,"项数量为零")}
	if kind==1 {
		if pl!=2+12*count{return fail(start,"请求项参数长度不符")}
		for i:=0;i<count;i++{
			off:=start+2+12*i
			if raw[off]!=0x12||raw[off+1]!=10||raw[off+2]!=0x10{return fail(off,"非 S7ANY 地址项")}
			add(off,3,fmt.Sprintf("请求项 %d · S7ANY",i+1),hx(raw[off:off+3]))
			wlName:=map[byte]string{0x01:"BIT",0x02:"BYTE",0x03:"CHAR",0x04:"WORD",0x05:"INT",0x06:"DWORD",0x07:"DINT",0x08:"REAL",0x0f:"DT"}[raw[off+3]]
			wlVal:=fmt.Sprintf("0x%02X",raw[off+3])
			if wlName!=""{wlVal+=" "+wlName}
			add(off+3,1,"请求传输类型",wlVal)
			add(off+4,2,"元素数",fmt.Sprint(u16(off+4)))
			add(off+6,2,"DB 编号",fmt.Sprint(u16(off+6)))
			area:=map[byte]string{0x81:"I",0x82:"Q",0x83:"M",0x84:"DB"}[raw[off+8]]
			add(off+8,1,"区域",fmt.Sprintf("0x%02X %s",raw[off+8],area))
			bit:=int(raw[off+9])<<16|int(raw[off+10])<<8|int(raw[off+11])
			add(off+9,3,"24 位地址",fmt.Sprintf("%d bit · 字节 %d · 位 %d",bit,bit/8,bit%8))
		}
		if fn==4 {
			if dl!=0{return fail(data,"Read Var 请求存在额外数据")}
			return out
		}
	} else {
		if pl!=2{return fail(start,"响应参数长度不符")}
		if fn==5{
			if dl!=count{return fail(data,"Write Var 返回码数量不符")}
			for i:=0;i<count;i++{add(data+i,1,fmt.Sprintf("写入项 %d 返回码",i+1),itemCode(raw[data+i]))}
			return out
		}
	}
	// Read response or write request: a 4-byte item header and its payload.
	off:=data
	for i:=0;i<count;i++{
		if len(raw)-off<4{return fail(off,"数据项头不完整")}
		ret,transport,n:=raw[off],raw[off+1],u16(off+2)
		label:=itemCode(ret)
		if kind==1{label=fmt.Sprintf("0x%02X（请求保留字段）",ret)}
		add(off,1,fmt.Sprintf("数据项 %d 返回码/保留",i+1),label)
		add(off+1,1,"数据传输类型",fmt.Sprintf("0x%02X",transport))
		add(off+2,2,"数据声明长度",fmt.Sprint(n))
		off+=4
		size:=0
		switch {
		case kind==3&&ret!=0xff:
			if transport!=0||n!=0{return fail(off-4,"拒绝项包含异常长度")}
		case transport==3:
			size=(n+7)/8
		case transport==4||transport==5:
			if n%8!=0{return fail(off-2,"数据长度未按字节对齐")}
			size=n/8
		case transport==6||transport==7||transport==9:
			size=n
		default:return fail(off-3,"不支持的数据传输类型")
		}
		if size>len(raw)-off{return fail(off,"数据项超出实际帧")}
		if size>0{add(off,size,"数据字节",hx(raw[off:off+size]))}
		off+=size
		if i<count-1&&size%2!=0{
			if off>=len(raw)||raw[off]!=0{return fail(off,"缺失项间填充")}
			add(off,1,"填充","00");off++
		}
	}
	if off+1==len(raw)&&raw[off]==0{add(off,1,"末尾填充","00");off++}
	if off!=len(raw){return fail(off,"存在未解析的额外数据")}
	return out
}

func itemCode(code byte)string{
	label:=map[byte]string{0xff:"成功",0x05:"地址范围错误",0x06:"数据类型不支持",0x07:"数据类型或长度不一致",0x0a:"对象不存在"}[code]
	if label==""{label="其他返回码"}
	return fmt.Sprintf("0x%02X %s",code,label)
}
