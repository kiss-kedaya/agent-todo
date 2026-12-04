//go:build !windows && !(darwin && cgo)

package main

type trayController struct{}

func startPlatformTray(_ *App) *trayController {
	return nil
}

func (tc *trayController) SetTooltip(_ string) {}

func (tc *trayController) ShowBalloon(_, _ string) {}

func (tc *trayController) RefreshWindowIcon() {}

func (tc *trayController) Stop() {}
