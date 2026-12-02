//go:build !windows

package main

func listMonitorRects() []screenRect {
	return nil
}

func adjustWindowPositionForSet(x, y int) (int, int) {
	return x, y
}
