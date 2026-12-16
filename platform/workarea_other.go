//go:build !linux && !windows

package platform

func WorkArea() (int, int) { return 0, 0 }
