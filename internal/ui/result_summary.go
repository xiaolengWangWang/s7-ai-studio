package ui

import (
	"fmt"

	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/device"
)

func resultQualitySummary(results []device.ReadResult) string {
	good, bad, unknown := 0, 0, 0
	for _, r := range results {
		switch r.Quality {
		case "GOOD":
			good++
		case "BAD":
			bad++
		default:
			unknown++
		}
	}
	return fmt.Sprintf("点位 %d · 正常 %d · 异常 %d · 未知 %d", len(results), good, bad, unknown)
}

func resultQualityImportance(results []device.ReadResult) widget.Importance {
	unknown := false
	for _, r := range results {
		if r.Quality == "BAD" {
			return widget.DangerImportance
		}
		unknown = unknown || r.Quality != "GOOD"
	}
	if unknown {
		return widget.WarningImportance
	}
	if len(results) > 0 {
		return widget.SuccessImportance
	}
	return widget.MediumImportance
}
