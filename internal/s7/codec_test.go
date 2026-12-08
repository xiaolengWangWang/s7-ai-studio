package s7

import (
	"bytes"
	"encoding/hex"
	"s7-ai-studio/internal/device"
	"strings"
	"testing"
)

func fromHex(s string) []byte {
	b, e := hex.DecodeString(s)
	if e != nil {
		panic(e)
	}
	return b
}
func TestSetupAndReadGoldenPDU(t *testing.T) {
	b, e := encodeSetup(1, 480)
	if e != nil || !bytes.Equal(b, fromHex("32010000000100080000f0000001000101e0")) {
		t.Fatalf("%x %v", b, e)
	}
	a, _ := device.ParseAddress("DB1.DBD4", "REAL", 1)
	b, e = encodeRead(1, []device.Address{a})
	if e != nil || !bytes.Equal(b, fromHex("320100000001000e00000401120a10020004000184000020")) {
		t.Fatalf("%x %v", b, e)
	}
}
func TestWriteBitGoldenPDU(t *testing.T) {
	a, _ := device.ParseAddress("M0.7", "BOOL", 1)
	b, e := encodeWrite(1, a, []byte{1})
	if e != nil || !bytes.Equal(b, fromHex("320100000001000e00050501120a100100010000830000070003000101")) {
		t.Fatalf("%x %v", b, e)
	}
}
func TestReadPDUItemErrors(t *testing.T) {
	a, _ := device.ParseAddress("DB1.DBD0", "DINT", 1)
	other := a
	other.DBNumber = 9
	r, e := decodeRead(fromHex("3203000000010002000c00000402ff0400200000002a05000000"), []device.Address{a, other})
	if e != nil || len(r) != 2 || r[0].Quality != "GOOD" || r[0].Value.Integer != "42" || r[1].Quality != "BAD" || r[1].Error == "" {
		t.Fatalf("%+v %v", r, e)
	}
}

func TestReadTypeRejectionsIdentifyTypeWithoutLosingOtherPoints(t *testing.T) {
	a, err := device.ParseAddress("DB1.R508", "REAL", 1)
	if err != nil {
		t.Fatal(err)
	}
	for code, want := range map[byte]string{0x06: "设备拒绝请求类型", 0x07: "类型或长度不匹配", 0x05: "字节偏移"} {
		pdu := fromHex("3203000000010002000c0000040206000000ff04002042aa8000")
		pdu[14] = code
		points, err := decodeRead(pdu, []device.Address{a, a})
		if err != nil || len(points) != 2 || !strings.Contains(points[0].Error, want) ||
			points[1].Quality != "GOOD" || points[1].Value.Real != 85.25 {
			t.Fatalf("code %02x: %+v, %v", code, points, err)
		}
	}
}

func TestReadPointSizeMismatchPreservesOtherPoints(t *testing.T) {
	a, err := device.ParseAddress("DB1.R508", "REAL", 1)
	if err != nil {
		t.Fatal(err)
	}
	// Both responses are complete. The first uses a byte length that differs
	// from the configured REAL; its odd payload still has normal item padding.
	pdu := fromHex("3203000000010002000e00000402ff0400080000ff04002042aa8000")
	points, err := decodeRead(pdu, []device.Address{a, a})
	if err != nil || len(points) != 2 {
		t.Fatalf("decodeRead returned %+v, %v", points, err)
	}
	if points[0].Quality != "BAD" ||
		!strings.Contains(points[0].Error, "DB1.R508（当前类型 REAL）：预期 4 字节，收到 1 字节") ||
		points[1].Quality != "GOOD" || points[1].Value.Real != 85.25 {
		t.Fatalf("decodeRead returned %+v", points)
	}
}

func TestPDUReferenceAndLengthValidation(t *testing.T) {
	good := fromHex("320300000001000800000000f0000001000101e0")
	if _, e := parsePDU(good, 1); e != nil {
		t.Fatal(e)
	}
	if _, e := parsePDU(good, 2); e == nil {
		t.Fatal("wrong reference accepted")
	}
	if _, e := parsePDU(good[:len(good)-1], 1); e == nil {
		t.Fatal("truncated PDU accepted")
	}
	a, _ := device.ParseAddress("MB0", "BYTE", 1)
	for _, s := range []string{"3203000000010002000500000401ff04001000", "3203000000010002000500000401ff99000800"} {
		if _, e := decodeRead(fromHex(s), []device.Address{a}); e == nil {
			t.Fatal("bad item length/transport accepted")
		}
	}
}

func TestTelegrafReadModeWordLenAndDecode(t *testing.T) {
	cases := []struct {
		addr, kind string
		wantWL     byte
		wantCount  uint16
	}{
		{"DB1.R524", "REAL", 0x08, 1},
		{"DB1.DI524", "DINT", 0x07, 1},
		{"DB1.DW524", "DWORD", 0x06, 1},
		{"DB1.I10", "INT", 0x05, 1},
		{"DB1.W10", "WORD", 0x04, 1},
		{"DB1.B10", "BYTE", 0x02, 1},
		{"MK0.X0.0", "BOOL", 0x01, 1},
	}
	for _, tc := range cases {
		a, err := device.ParseAddress(tc.addr, device.DataType(tc.kind), 1)
		if err != nil {
			t.Fatalf("%s: %v", tc.addr, err)
		}
		item, err := encodeItemWithMode(a, ReadModeTelegraf)
		if err != nil {
			t.Fatalf("%s: %v", tc.addr, err)
		}
		gotCount := uint16(item[4])<<8 | uint16(item[5])
		if item[3] != tc.wantWL || gotCount != tc.wantCount {
			t.Fatalf("%s: got wordLen=0x%02x count=%d, want 0x%02x/%d", tc.addr, item[3], gotCount, tc.wantWL, tc.wantCount)
		}
	}
	// REAL transport (0x07) carries byte length (4) in S7comm responses.
	realAddr, _ := device.ParseAddress("DB1.R524", "REAL", 1)
	res, err := decodeRead(fromHex("3203000000020002000800000401ff0700043fbbe7ae"), []device.Address{realAddr})
	if err != nil || len(res) != 1 || res[0].Quality != "GOOD" || res[0].Value.Real < 1.46 || res[0].Value.Real > 1.47 {
		t.Fatalf("REAL transport decode failed: %+v, %v", res, err)
	}
}
func FuzzDecodePDU(f *testing.F) {
	f.Add(fromHex("320300000001000800000000f0000001000101e0"))
	f.Fuzz(func(t *testing.T, b []byte) {
		parsePDU(b, 1)
		a := device.Address{Area: "M", Type: "BYTE", Count: 1}
		decodeRead(b, []device.Address{a})
	})
}
