// Package diagnosis turns captured S7 session evidence into explainable findings.
// It is deliberately offline and read-only: it never probes or writes to a PLC.
package diagnosis

import (
	"fmt"
	"strconv"
	"strings"

	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/s7"
	"s7-ai-studio/internal/service"
)

type Finding struct {
	Code string
	Severity string
	Confidence string
	Title string
	Evidence []string
	Advice []string
}
func add(out *[]Finding,seen map[string]bool,f Finding){
	if seen[f.Code]{return}
	seen[f.Code]=true
	*out=append(*out,f)
}
func containsAny(s string,words ...string)bool{
	s=strings.ToLower(s)
	for _,w:=range words{if strings.Contains(s,strings.ToLower(w)){return true}}
	return false
}
func Analyze(s service.Snapshot)[]Finding{
	var out []Finding
	seen:=make(map[string]bool)
	d:=s.ConnectionDiagnosis
	if d.Generation>0{
		switch{
		case d.TCP.State==service.StageFail:
			add(&out,seen,Finding{Code:"tcp-connect",Severity:"HIGH",Confidence:"HIGH",Title:"TCP 连接未建立",Evidence:[]string{d.TCP.Evidence},Advice:[]string{"确认 PLC / 网关 IP 与端口，经典 S7 TCP 常用 102。","检查路由、防火墙、NAT 和端口监听状态。","确认 PLC 通信服务已启用，且网络路径可达。"}})
		case d.TCP.State==service.StageUnknown:
			add(&out,seen,Finding{Code:"tcp-evidence",Severity:"INFO",Confidence:"LOW",Title:"缺少 TCP 阶段证据",Evidence:[]string{d.TCP.Evidence},Advice:[]string{"当前驱动未提供足够握手证据；不要仅凭此报告判定网络故障。","结合目标主机日志或现场抓包进一步确认。"}})
		}
		switch{
		case d.COTP.State==service.StageFail:
			add(&out,seen,Finding{Code:"cotp-tsap",Severity:"HIGH",Confidence:"HIGH",Title:"COTP / TSAP 握手失败",Evidence:[]string{d.COTP.Evidence,fmt.Sprintf("请求 ID：%d",d.COTP.RequestID)},Advice:[]string{"核对 PLC 系列、Rack / Slot 与 Local / Remote TSAP。","若经过通信模块或网关，以设备端实际配置的 TSAP 为准。","S7-200 / SMART / 部分网关需特别核对连接资源与 TSAP 视角。"}})
		case d.COTP.State==service.StageUnknown&&d.TCP.State==service.StagePass:
			add(&out,seen,Finding{Code:"cotp-evidence",Severity:"INFO",Confidence:"LOW",Title:"COTP 握手证据不完整",Evidence:[]string{d.COTP.Evidence},Advice:[]string{"连接成功不等于已验证所有 TSAP 参数；请以实际握手响应为准。"}})
		}
		switch{
		case d.PDU.State==service.StageFail:
			add(&out,seen,Finding{Code:"s7-pdu",Severity:"HIGH",Confidence:"HIGH",Title:"S7 PDU 协商失败",Evidence:[]string{d.PDU.Evidence},Advice:[]string{"确认对端提供经典 S7 通信服务。","检查 CPU / 通信模块连接资源是否耗尽。","检查中间网关是否正确转发 S7 PDU 协商报文。"}})
		case d.PDU.State==service.StageUnknown&&d.COTP.State==service.StagePass:
			add(&out,seen,Finding{Code:"pdu-evidence",Severity:"INFO",Confidence:"LOW",Title:"S7 PDU 协商证据不完整",Evidence:[]string{d.PDU.Evidence},Advice:[]string{"当前驱动未提供完整 PDU 响应字段；不能推断协商失败。"}})
		}
	}
	timeouts,connectionErrors,parseErrors:=0,0,0
	for _,p:=range s.Packets{
		if p.Dir!=device.DirRX{continue}
		if p.Operation=="READ"||p.Operation=="WRITE"{
			switch p.Status{case device.StatusTimeout:timeouts++;case device.StatusConnectionError:connectionErrors++;case device.StatusParseError:parseErrors++}
		}
	}
	if connectionErrors>0{add(&out,seen,Finding{Code:"connection-loss",Severity:"HIGH",Confidence:"HIGH",Title:"S7 会话在请求期间中断",Evidence:[]string{fmt.Sprintf("当前报文缓存中有 %d 条连接异常响应。",connectionErrors),s.LastError},Advice:[]string{"检查 PLC 与客户端之间的链路是否重置或中断。","核对交换机端口、网关会话超时及 PLC 通信连接资源。","自动重连只恢复只读轮询；控制指令必须由操作人员重新确认。"}})}
	if parseErrors>0{add(&out,seen,Finding{Code:"response-parse",Severity:"MEDIUM",Confidence:"HIGH",Title:"S7 响应报文解析失败",Evidence:[]string{fmt.Sprintf("当前报文缓存中有 %d 条解析异常响应。",parseErrors)},Advice:[]string{"在报文页核对 TPKT / COTP / S7 声明长度与实际接收字节。","检查中间网关是否修改、截断或拼接报文。"}})}
	if timeouts>0{
		add(&out,seen,Finding{Code:"request-timeout",Severity:"HIGH",Confidence:"HIGH",Title:"S7 请求存在响应超时",Evidence:[]string{fmt.Sprintf("当前实时报文缓存中有 %d 条读写响应超时。",timeouts),s.LastError},Advice:[]string{"检查 PLC CPU 负载、通信连接资源及网络丢包。","降低单批读取点数或适当延长超时，再进行单点对照。","区分 PLC 未响应、网络丢包与驱动等待超时；不要自动重发写入。"}})
	}
	codes:=make(map[byte]int)
	for _,p:=range s.Packets{
		if p.Dir!=device.DirRX||p.Status!=device.StatusSuccess||(p.Operation!="READ"&&p.Operation!="WRITE"){continue}
		for _,field:=range s7.InspectFrame(p.Raw){
			if !strings.Contains(field.Name,"返回码"){continue}
			v:=strings.TrimPrefix(field.Value,"0x")
			if len(v)<2{continue}
			n,err:=strconv.ParseUint(v[:2],16,8);if err==nil&&byte(n)!=0xff{codes[byte(n)]++}
		}
	}
	for code,count:=range codes{
		title,advice:="S7 数据项返回非成功码",[]string{"核对报文中对应点位的地址、类型、长度和 PLC 数据块配置。"}
		switch code{
		case 0x05:title="S7 点位地址超出范围";advice=[]string{"检查 DB 编号、字节偏移、位号及 DB 实际长度。","确认地址没有超出 PLC 工程中该数据块的边界。"}
		case 0x06:title="S7 数据类型不支持";advice=[]string{"核对请求传输类型与 PLC 变量实际类型。","确认该区域是否支持当前访问方式。"}
		case 0x07:title="S7 数据类型或长度不一致";advice=[]string{"核对 BOOL / BYTE / WORD / DWORD / REAL 等类型及元素数量。","检查 STRING 头部长度和请求字节数。"}
		case 0x0a:title="S7 对象不存在";advice=[]string{"检查 DB 编号、对象地址及 PLC 程序中数据块是否存在。"}
		}
		add(&out,seen,Finding{Code:fmt.Sprintf("s7-item-%02x",code),Severity:"MEDIUM",Confidence:"HIGH",Title:title,Evidence:[]string{fmt.Sprintf("当前实时报文缓存检测到返回码 0x%02X，共 %d 次。",code,count)},Advice:advice})
	}
	bad,good:=0,0
	var badEvidence []string
	for _,r:=range s.Results{
		if r.Quality=="GOOD"{good++;continue}
		bad++
		if r.Error!=""&&len(badEvidence)<4{badEvidence=append(badEvidence,r.Address.String()+"："+r.Error)}
	}
	if bad>0{
		title,advice:="部分点位读取质量异常",[]string{"按点位逐个读取，先选取一个 PLC 工程中已确认的地址作为对照。","核对地址、数据类型、DB 长度和 CPU 访问保护设置。"}
		if good==0{title="当前结果未取得 GOOD 点位"}
		if len(badEvidence)>0&&containsAny(strings.Join(badEvidence," "),"address","range","out of bounds","长度","地址"){
			title="点位地址或长度可能不匹配"
			advice=[]string{"检查 DB 编号、偏移、数据类型、数量及实际 DB 长度。","使用 PLC 工程中确认存在的单点地址进行对照。"}
		}
		add(&out,seen,Finding{Code:"point-quality",Severity:"MEDIUM",Confidence:"MEDIUM",Title:title,Evidence:append([]string{fmt.Sprintf("最近结果：正常 %d · 非正常 %d。",good,bad)},badEvidence...),Advice:advice})
	}
	if v:=s.ControlVerification;v!=nil{
		switch v.State{
		case service.VerificationChanged:
			add(&out,seen,Finding{Code:"write-changed",Severity:"HIGH",Confidence:"HIGH",Title:"写入后读回值发生变化",Evidence:[]string{v.Address+" · 目标值："+v.Target,v.Detail},Advice:[]string{"检查 PLC 程序、PID、联锁或其他上位机是否同时修改该变量。","核对三次读回的时间和值；不要通过自动重写压制其他控制逻辑。"}})
		case service.VerificationMismatch:
			add(&out,seen,Finding{Code:"write-mismatch",Severity:"HIGH",Confidence:"HIGH",Title:"写入后读回与目标值不一致",Evidence:[]string{v.Address+" · 原值："+v.Original+" · 目标值："+v.Target,v.Detail},Advice:[]string{"检查 PLC 写保护、变量映射、数据类型和地址。","对照写入请求与后续读取响应报文，确认设备实际执行语义。"}})
		case service.VerificationUnknown,service.VerificationPending:
			add(&out,seen,Finding{Code:"write-unknown",Severity:"MEDIUM",Confidence:"HIGH",Title:"控制结果尚不能确认",Evidence:[]string{v.Address+" · "+v.State,v.Detail},Advice:[]string{"查看控制前原值、写入响应及各次读回记录。","不要因 TCP 或协议接收成功就认定 PLC 变量已执行。"}})
		case service.VerificationRejected,service.VerificationNotSent:
			add(&out,seen,Finding{Code:"write-not-confirmed",Severity:"MEDIUM",Confidence:"HIGH",Title:"控制未完成或未发送",Evidence:[]string{v.Address+" · "+v.State,v.Detail},Advice:[]string{"根据失败阶段检查原值读取、PLC 写入响应及授权状态。","先排除原因，再由操作人员重新确认是否执行。"}})
		}
	}
	if s.RecordError!=""||s.Dropped>0{
		add(&out,seen,Finding{Code:"record-incomplete",Severity:"MEDIUM",Confidence:"HIGH",Title:"本机会话记录可能不完整",Evidence:[]string{s.RecordError,fmt.Sprintf("丢弃报文计数：%d",s.Dropped)},Advice:[]string{"检查磁盘空间、记录目录权限及 SQLite 文件状态。","处理记录异常前，避免将本地归档视为完整抓包证据。"}})
	}
	if s.LastError!=""&&!seen["tcp-connect"]&&!seen["cotp-tsap"]&&!seen["s7-pdu"]&&!seen["request-timeout"]&&!seen["connection-loss"]&&!seen["point-quality"]{
		add(&out,seen,Finding{Code:"unclassified-error",Severity:"MEDIUM",Confidence:"LOW",Title:"检测到尚未分类的通讯错误",Evidence:[]string{s.LastError},Advice:[]string{"查看对应请求 ID 的 TX / RX 报文与时间线。","结合 PLC 诊断缓冲区和现场网络抓包进一步确认；不要仅凭单条错误文本推断根因。"}})
	}
	if len(out)==0{
		title:="当前证据未发现明确异常"
		evidence:="本地规则未匹配到明确故障；这不代表 PLC 工程、现场网络或所有点位均已通过验收。"
		if s.State!="connected"{title="当前没有有效连接会话";evidence="尚无足够的实时连接与读取证据。"}
		out=append(out,Finding{Code:"no-match",Severity:"INFO",Confidence:"LOW",Title:title,Evidence:[]string{evidence},Advice:[]string{"连接设备并读取已知正常点位后，再生成诊断报告。","必要时结合 PLC 工程、设备日志及现场网络抓包人工确认。"}})
	}
	if len(out)>12{out=out[:12]}
	return out
}
func Format(findings []Finding)string{
	var b strings.Builder
	b.WriteString("S7 AI Studio · 本地规则诊断报告\n")
	for i,f:=range findings{
		fmt.Fprintf(&b,"\n%d. [%s] %s（置信度：%s）\n",i+1,f.Severity,f.Title,f.Confidence)
		for _,e:=range f.Evidence{if strings.TrimSpace(e)!=""{fmt.Fprintf(&b,"证据：%s\n",e)}}
		for _,a:=range f.Advice{fmt.Fprintf(&b,"建议：%s\n",a)}
	}
	b.WriteString("\n说明：基于当前会话已有日志、报文、点位读数及控制验证结果进行本地规则匹配；不联网、不发起探测、不执行写入。规则结论仅供排障参考。")
	return b.String()
}
