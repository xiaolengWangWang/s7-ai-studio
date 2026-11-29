package simulator

import (
	"context"
	"encoding/hex"
	"net"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/s7"
	"testing"
	"time"
)

func TestSimulatorShutdown(t *testing.T) {
	srv, e := New(Options{})
	if e != nil {
		t.Fatal(e)
	}
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	c, e := net.Dial("tcp", ln.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	cancel()
	srv.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Serve blocked after cancellation")
	}
	c.SetReadDeadline(time.Now().Add(time.Second))
	if _, e = c.Read(make([]byte, 1)); e == nil {
		t.Fatal("connection not closed")
	}
}
func TestSimulatorRejectsInvalidOptions(t *testing.T) {
	for _, o := range []Options{{PDULimit: 1}, {PDULimit: 9999}, {Fault: Fault{Delay: -time.Second}}, {Fault: Fault{RejectArea: "INVALID"}}} {
		if _, e := New(o); e == nil {
			t.Fatalf("accepted %+v", o)
		}
	}
}

func TestSimulatorCOTPParameterOrders(t *testing.T) {
	for _, tc := range []struct{ name, request, want string }{
		{"native", "11e00000000100c1020100c2020201c0010a", "11d00001000100c1020201c2020100c0010a"},
		{"telegraf", "11e00000000100c0010ac1020100c2020201", "11d00001000100c1020201c2020100c0010a"},
		{"invalid_tpdu", "11e00000000100c00109c1020100c2020201", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, err := New(Options{})
			if err != nil {
				t.Fatal(err)
			}
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(func() { cancel(); srv.Close() })
			go srv.Serve(ctx, ln)
			conn, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			request, err := hex.DecodeString(tc.request)
			if err != nil {
				t.Fatal(err)
			}
			if err = s7.WriteTPKT(conn, request); err != nil {
				t.Fatal(err)
			}
			reply, err := s7.ReadTPKT(conn, 1028)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("accepted invalid COTP request: %x", reply)
				}
				return
			}
			if err != nil {
				t.Fatalf("COTP handshake failed: %v", err)
			}
			if got := hex.EncodeToString(reply); got != tc.want {
				t.Fatalf("COTP confirmation = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSimulatorTelegrafTypedRealRead(t *testing.T) {
	memory := NewMemory()
	address := device.Address{Area: "DB", DBNumber: 1, Type: "REAL", Count: 1}
	if err := memory.Set(address, []byte{0x42, 0xaa, 0, 0}); err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{Memory: memory})
	if err != nil {
		t.Fatal(err)
	}
	client, peer := net.Pipe()
	defer client.Close()
	go func() { defer peer.Close(); srv.handle(peer) }()
	client.SetDeadline(time.Now().Add(3 * time.Second))
	exchanges := []struct{ request, want string }{
		{"11e00000000100c0010ac1020100c2020201", "11d00001000100c1020201c2020100c0010a"},
		{"02f08032010000000100080000f0000001000101e0", "02f080320300000001000800000000f0000001000101e0"},
		{"02f080320100000002000e00000401120a10080001000184000000", "02f0803203000000020002000800000401ff04002042aa0000"},
	}
	for _, ex := range exchanges {
		request, err := hex.DecodeString(ex.request)
		if err != nil {
			t.Fatal(err)
		}
		if err = s7.WriteTPKT(client, request); err != nil {
			t.Fatal(err)
		}
		reply, err := s7.ReadTPKT(client, 1028)
		if err != nil {
			t.Fatalf("exchange %s failed: %v", ex.request, err)
		}
		if got := hex.EncodeToString(reply); got != ex.want {
			t.Fatalf("reply = %s, want %s", got, ex.want)
		}
	}
}

func TestServerItemsTransportWidths(t *testing.T) {
	for _, tc := range []struct {
		transport        byte
		count, wantBytes int
		wantType         string
	}{
		{1, 1, 1, "BOOL"}, {2, 2, 2, "RAW"}, {3, 2, 2, "RAW"}, {4, 2, 4, "RAW"},
		{5, 2, 4, "RAW"}, {6, 2, 8, "RAW"}, {7, 2, 8, "RAW"}, {8, 2, 8, "RAW"},
		{0, 1, 0, ""}, {9, 1, 0, ""}, {255, 1, 0, ""},
	} {
		request := []byte{4, 1, 0x12, 10, 0x10, tc.transport, 0, byte(tc.count), 0, 1, 0x84, 0, 0, 0}
		items, err := serverItems(request)
		if tc.wantBytes == 0 {
			if err == nil {
				t.Errorf("accepted unsupported transport %d", tc.transport)
			}
			continue
		}
		if err != nil {
			t.Errorf("transport %d: %v", tc.transport, err)
			continue
		}
		if items[0].Count != tc.wantBytes || items[0].Type != device.DataType(tc.wantType) {
			t.Errorf("transport %d: got %s/%d, want %s/%d", tc.transport, items[0].Type, items[0].Count, tc.wantType, tc.wantBytes)
		}
	}
}
