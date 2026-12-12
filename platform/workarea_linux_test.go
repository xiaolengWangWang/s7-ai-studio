package platform

import "testing"

func TestMonitorPixels(t *testing.T) {
	for _, tc := range []struct {
		output string
		w, h   int
	}{
		{"Monitors: 2\n 0: +HDMI 1920/500x1080/300-1920+0 HDMI\n 1: +*eDP 800/230x600/140+0+0 eDP", 800, 600},
		{" 0: +default 1024x768+0+0 default", 1024, 768},
		{"Monitors: 0\ninvalid display", 0, 0},
	} {
		if w, h := monitorPixels(tc.output); w != tc.w || h != tc.h {
			t.Fatalf("%q: got %dx%d, want %dx%d", tc.output, w, h, tc.w, tc.h)
		}
	}
}
