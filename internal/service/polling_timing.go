package service

import (
	"s7-ai-studio/internal/device"
	"sort"
	"time"
)

// PollingTiming summarizes the last 100 response or timeout events of this polling session.
// RTT samples are complete responses; timeouts are counted separately.
type PollingTiming struct {
	Samples, Responses, Timeouts  int
	Latest, Average, P95, Maximum time.Duration
}
type pollTimingSample struct {
	response, timeout bool
	rtt               time.Duration
}

const pollTimingWindow = 100

func (c *Controller) addPollTimingLocked(e device.Event) {
	sample := pollTimingSample{}
	switch {
	case e.Status == device.StatusTimeout:
		sample.timeout = true
	case (e.Status == device.StatusSuccess || e.Status == device.StatusException) && len(e.Raw) > 0:
		sample.response = true
		sample.rtt = e.RTT
	default:
		return
	}
	if len(c.pollSamples) == pollTimingWindow {
		copy(c.pollSamples, c.pollSamples[1:])
		c.pollSamples = c.pollSamples[:pollTimingWindow-1]
	}
	c.pollSamples = append(c.pollSamples, sample)
	stats := PollingTiming{Samples: len(c.pollSamples)}
	durations := make([]time.Duration, 0, len(c.pollSamples))
	var total time.Duration
	for _, sample := range c.pollSamples {
		if sample.timeout {
			stats.Timeouts++
		}
		if sample.response {
			stats.Responses++
			stats.Latest = sample.rtt
			total += sample.rtt
			durations = append(durations, sample.rtt)
		}
	}
	if len(durations) > 0 {
		sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
		stats.Average = total / time.Duration(len(durations))
		stats.Maximum = durations[len(durations)-1]
		stats.P95 = durations[(95*len(durations)+99)/100-1]
	}
	c.snap.PollingTiming = stats
}
