package ui

import (
	"fmt"
	"s7-ai-studio/internal/service"
	"time"
)

func pollingTimingText(s service.Snapshot) string {
	t := s.PollingTiming
	if t.Samples == 0 {
		return "轮询报文统计（最近 100 次响应或超时）：暂无数据"
	}
	if t.Responses == 0 {
		return fmt.Sprintf("轮询报文统计（最近 100 次响应或超时）：响应 0 · 超时 %d", t.Timeouts)
	}
	return fmt.Sprintf("轮询报文 RTT（最近 100 次响应或超时，响应 %d · 超时 %d）：最近 %s · 平均 %s · P95 %s · 最大 %s", t.Responses, t.Timeouts, t.Latest.Round(time.Microsecond), t.Average.Round(time.Microsecond), t.P95.Round(time.Microsecond), t.Maximum.Round(time.Microsecond))
}
