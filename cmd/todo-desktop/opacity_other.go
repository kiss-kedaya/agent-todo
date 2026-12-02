//go:build !windows

package main

func setWindowOpacity(_ string, _ float64) error {
	return nil
}
