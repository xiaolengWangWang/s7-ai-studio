package service

import (
	"fmt"

	"s7-ai-studio/internal/device"
)

// WritePreview contains only the local value encoding, not a live PLC request.
type WritePreview struct {
	Address device.Address
	Bytes []byte
}

// PreviewWrite resolves against the active session profile, never the editable
// connection form. It performs no network operations and grants no permission.
func (c *Controller) PreviewWrite(req WriteRequest) (WritePreview, error) {
	c.mu.Lock()
	if c.closed || c.s == nil || c.snap.State != "connected" || req.Generation == 0 || req.Generation != c.snap.Generation {
		c.mu.Unlock()
		return WritePreview{}, fmt.Errorf("连接已变化，请重新选择控制点")
	}
	p := c.s.p
	c.mu.Unlock()
	addresses, err := resolve(p, []Point{req.Point})
	if err != nil {
		return WritePreview{}, err
	}
	a := addresses[0]
	if a.Area == device.AreaI {
		return WritePreview{}, fmt.Errorf("输入区 I/PE 不支持控制写入")
	}
	v, err := device.ParseValue(a, req.Value)
	if err != nil {
		return WritePreview{}, err
	}
	bytes, err := device.EncodeValue(a, v)
	if err != nil {
		return WritePreview{}, err
	}
	return WritePreview{Address:a, Bytes:bytes}, nil
}
