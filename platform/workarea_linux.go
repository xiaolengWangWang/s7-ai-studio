package platform

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// xrandr reports monitor pixels, not the combined virtual desktop. FitSize
// leaves room for window decorations and applies the Fyne scale exactly once.
func WorkArea() (int, int) {
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "xrandr", "--listactivemonitors").Output(); err == nil {
		if w, h := monitorPixels(string(out)); w > 0 && h > 0 {
			return w, h
		}
	}
	// No XRandR (e.g. Wayland without XWayland). Allow the user to enlarge it.
	return 800, 600
}

var monitorGeometry = regexp.MustCompile(`^([0-9]+)(/[0-9]+)?x([0-9]+)(/[0-9]+)?[+-][0-9]+[+-][0-9]+$`)

func monitorPixels(output string) (int, int) {
	var width, height int
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		m := monitorGeometry.FindStringSubmatch(fields[2])
		if m == nil {
			continue
		}
		w, ew := strconv.Atoi(m[1])
		h, eh := strconv.Atoi(m[3])
		if ew != nil || eh != nil || w <= 0 || h <= 0 {
			continue
		}
		if strings.Contains(fields[1], "*") {
			return w, h
		}
		if width == 0 {
			width, height = w, h
		}
	}
	return width, height
}
