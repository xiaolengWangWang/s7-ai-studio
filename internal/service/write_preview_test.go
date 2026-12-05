package service

import (
	"bytes"
	"context"
	"testing"
)

func TestPreviewWriteUsesActiveSessionWithoutWriting(t *testing.T) {
	c := New(Options{RecordDir:t.TempDir()})
	defer c.Close()
	if err := c.StartDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := c.Snapshot()
	req := WriteRequest{Point:Point{Address:"DB1.DBD0",Type:"DINT",Count:1},Value:"123",Generation:s.Generation}
	preview, err := c.PreviewWrite(req)
	if err != nil || !bytes.Equal(preview.Bytes, []byte{0,0,0,123}) {
		t.Fatalf("preview %+v: %v",preview,err)
	}
	if c.Snapshot().WriteResult != nil {
		t.Fatal("preview sent a write")
	}
	req.Value = "not a number"
	if _, err := c.PreviewWrite(req); err == nil {
		t.Fatal("invalid value passed")
	}
	req.Value = "123"
	req.Generation++
	if _, err := c.PreviewWrite(req); err == nil {
		t.Fatal("stale session passed")
	}
}
