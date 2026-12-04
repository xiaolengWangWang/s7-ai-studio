package ui

import (
	"s7-ai-studio/internal/device"
	"strings"
	"testing"
)

func TestReadPacketInterpretations(t *testing.T) {
	targets := []device.Address{{Area: device.AreaM, Type: "DINT", Count: 1}, {Area: device.AreaM, Type: "INT", Count: 2}, {Area: device.AreaM, Type: "BOOL", Count: 1}, {Area: device.AreaM, Type: "RAW", Count: 3}, {Area: device.AreaM, Type: "INT", Count: 1}}
	results := []device.EventResult{
		{Read: &device.ReadResult{Quality: "GOOD", Value: device.Value{Raw: []byte{0x3f, 0x80, 0, 0}}}},
		{Read: &device.ReadResult{Quality: "GOOD", Value: device.Value{Raw: []byte{0xff, 0xff, 0, 2}}}},
		{Read: &device.ReadResult{Quality: "GOOD", Value: device.Value{Raw: []byte{1}}}},
		{Read: &device.ReadResult{Quality: "GOOD", Value: device.Value{Raw: []byte{1, 2, 3}}}},
		{Read: &device.ReadResult{Quality: "BAD", Error: "rejected"}},
	}
	text := packetText(device.Event{Operation: "READ", Dir: device.DirRX, Targets: targets, Results: results})
	for _, want := range []string{"原始点位字节：3F800000", "DINT=1065353216", "REAL=1", "元素 1（FFFF）：INT=-1  UINT=65535", "BOOL 为位读取", "原始点位字节：010203", "此数据长度或类型不提供数值对照", "错误：rejected"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	if strings.Count(text, "原始点位字节：") != 4 {
		t.Fatalf("failed item got interpreted: %s", text)
	}
}
func TestReadInterpretationMissingAndNonFinite(t *testing.T) {
	var b strings.Builder
	writeReadInterpretations(&b, device.Address{Type: "REAL"}, nil)
	writeReadInterpretations(&b, device.Address{Type: "REAL"}, []byte{0x7f, 0x80, 0, 0})
	if !strings.Contains(b.String(), "不可用") || !strings.Contains(b.String(), "REAL=不可用") {
		t.Fatal(b.String())
	}
}
