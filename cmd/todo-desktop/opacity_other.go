//go:build !windows

package main

func setWindowOpacity(_ string, _ float64) error {
	return nil
}

func bringWindowToFront(_ string) {}

func isWindowVisibleAndForeground(_ string) bool {
	return false
}
