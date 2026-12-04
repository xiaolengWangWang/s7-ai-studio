package ui

import (
	"encoding/hex"
	"fmt"
	"strings"

	"s7-ai-studio/internal/device"
)

// Interpret only bytes belonging to this response item; a RAW item may be one
// segment of a larger value, so it must never be combined with other packets.
func writeReadInterpretations(out *strings.Builder, address device.Address, raw []byte) {
	if len(raw) == 0 {
		out.WriteString("  原始点位字节：不可用\n")
		return
	}
	fmt.Fprintf(out, "  原始点位字节：%s\n", strings.ToUpper(hex.EncodeToString(raw)))
	if address.Type == "BOOL" {
		out.WriteString("  BOOL 为位读取，不按整字节数值对照。\n")
		return
	}
	size := device.TypeSize(address.Type)
	if address.Type == "RAW" {
		size = len(raw)
	}
	if size != 1 && size != 2 && size != 4 && size != 8 {
		out.WriteString("  此数据长度或类型不提供数值对照。\n")
		return
	}
	if len(raw)%size != 0 {
		out.WriteString("  点位字节长度不完整，无法对照。\n")
		return
	}
	kinds := map[int][]device.DataType{1: {"SINT", "USINT"}, 2: {"INT", "UINT"}, 4: {"DINT", "UDINT", "REAL"}, 8: {"LINT", "ULINT", "LREAL"}}
	for i := 0; i < len(raw)/size; i++ {
		if len(raw) > size {
			fmt.Fprintf(out, "  元素 %d（%s）：", i+1, strings.ToUpper(hex.EncodeToString(raw[i*size:(i+1)*size])))
		} else {
			out.WriteString("  同字节对照（大端）：")
		}
		for j, kind := range kinds[size] {
			if j > 0 {
				out.WriteString("  ")
			}
			a := device.Address{Area: device.AreaM, Type: kind, Count: 1}
			value, err := device.DecodeValue(a, raw[i*size:(i+1)*size])
			if err != nil {
				fmt.Fprintf(out, "%s=不可用（%s）", kind, err)
				continue
			}
			fmt.Fprintf(out, "%s=%s", kind, device.FormatValue(value))
		}
		out.WriteByte('\n')
	}
}
