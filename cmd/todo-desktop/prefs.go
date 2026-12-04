package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	windowTitle             = "Agent Todo"
	defaultExpandedWidth    = 420
	defaultExpandedHeight   = 660
	normalWindowMinWidth    = 360
	normalWindowMinHeight   = 460
	miniWindowMinWidth      = 300
	miniWindowMinHeight     = 110
	miniWindowDefaultWidth  = 360
	miniWindowDefaultHeight = 180
	minOpacity              = 0.65
	maxOpacity              = 1.0
)

// DesktopPrefs stores persisted desktop sticky-note window and UX preferences.
type DesktopPrefs struct {
	Theme          string   `json:"theme"`
	Pinned         bool     `json:"pinned"`
	MiniMode       bool     `json:"miniMode"`
	Opacity        float64  `json:"opacity"`
	WindowX        int      `json:"windowX"`
	WindowY        int      `json:"windowY"`
	WindowWidth    int      `json:"windowWidth"`
	WindowHeight   int      `json:"windowHeight"`
	ExpandedWidth  int      `json:"expandedWidth"`
	ExpandedHeight int      `json:"expandedHeight"`
	AgentID        string   `json:"agentId"`
	LastProjectKey string   `json:"lastProjectKey"`
	SavedProjects  []string `json:"savedProjects,omitempty"`
	HasBounds      bool     `json:"hasBounds"`
}

// DefaultDesktopPrefs returns the baseline sticky-note preferences.
func DefaultDesktopPrefs() DesktopPrefs {
	return DesktopPrefs{
		Theme:          "paper",
		Pinned:         true,
		MiniMode:       false,
		Opacity:        1.0,
		WindowWidth:    defaultExpandedWidth,
		WindowHeight:   defaultExpandedHeight,
		ExpandedWidth:  defaultExpandedWidth,
		ExpandedHeight: defaultExpandedHeight,
	}
}

// ClampOpacity clamps window opacity to the supported [0.65, 1.0] range.
func ClampOpacity(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return maxOpacity
	}
	if v < minOpacity {
		return minOpacity
	}
	if v > maxOpacity {
		return maxOpacity
	}
	return v
}

// NormalizeTheme coerces unknown theme identifiers to "paper".
func NormalizeTheme(theme string) string {
	if strings.EqualFold(strings.TrimSpace(theme), "obsidian") {
		return "obsidian"
	}
	return "paper"
}

// NormalizeDesktopPrefs clamps and sanitizes DesktopPrefs values.
func NormalizeDesktopPrefs(p DesktopPrefs) DesktopPrefs {
	p.Theme = NormalizeTheme(p.Theme)
	p.Opacity = ClampOpacity(p.Opacity)
	p.AgentID = strings.TrimSpace(p.AgentID)
	p.LastProjectKey = strings.TrimSpace(p.LastProjectKey)
	if len(p.SavedProjects) > 0 {
		seen := make(map[string]bool, len(p.SavedProjects))
		clean := make([]string, 0, len(p.SavedProjects))
		for _, raw := range p.SavedProjects {
			s := strings.TrimSpace(raw)
			if s == "" || seen[s] {
				continue
			}
			seen[s] = true
			clean = append(clean, s)
		}
		p.SavedProjects = clean
	}

	if p.ExpandedWidth <= 0 {
		p.ExpandedWidth = defaultExpandedWidth
	} else if p.ExpandedWidth < normalWindowMinWidth {
		p.ExpandedWidth = normalWindowMinWidth
	}
	if p.ExpandedHeight <= 0 {
		p.ExpandedHeight = defaultExpandedHeight
	} else if p.ExpandedHeight < normalWindowMinHeight {
		p.ExpandedHeight = normalWindowMinHeight
	}

	if p.MiniMode {
		if p.WindowWidth <= 0 {
			p.WindowWidth = miniWindowDefaultWidth
		} else if p.WindowWidth < miniWindowMinWidth {
			p.WindowWidth = miniWindowMinWidth
		}
		if p.WindowHeight <= 0 {
			p.WindowHeight = miniWindowDefaultHeight
		} else if p.WindowHeight < miniWindowMinHeight {
			p.WindowHeight = miniWindowMinHeight
		}
	} else {
		if p.WindowWidth <= 0 {
			p.WindowWidth = p.ExpandedWidth
		} else if p.WindowWidth < normalWindowMinWidth {
			p.WindowWidth = normalWindowMinWidth
		}
		if p.WindowHeight <= 0 {
			p.WindowHeight = p.ExpandedHeight
		} else if p.WindowHeight < normalWindowMinHeight {
			p.WindowHeight = normalWindowMinHeight
		}
	}

	return p
}

// PrefsPath returns the path to desktop-prefs.json alongside the SQLite store.
func PrefsPath(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "desktop-prefs.json")
}

// LoadDesktopPrefs reads desktop-prefs.json from the store directory, falling
// back to DefaultDesktopPrefs if missing or corrupt.
func LoadDesktopPrefs(dbPath string) DesktopPrefs {
	prefs := DefaultDesktopPrefs()
	if strings.TrimSpace(dbPath) == "" {
		return prefs
	}
	raw, err := os.ReadFile(PrefsPath(dbPath))
	if err != nil {
		return prefs
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return DefaultDesktopPrefs()
	}
	return NormalizeDesktopPrefs(prefs)
}

// SaveDesktopPrefs atomically persists normalized DesktopPrefs alongside dbPath.
func SaveDesktopPrefs(dbPath string, prefs DesktopPrefs) (DesktopPrefs, error) {
	normalized := NormalizeDesktopPrefs(prefs)
	if strings.TrimSpace(dbPath) == "" {
		return normalized, fmt.Errorf("dbPath is required")
	}

	target := PrefsPath(dbPath)
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return normalized, fmt.Errorf("mkdir prefs dir: %w", err)
	}

	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return normalized, fmt.Errorf("marshal prefs: %w", err)
	}
	data = append(data, '\n')

	tmpFile, err := os.CreateTemp(dir, "desktop-prefs-*.tmp")
	if err != nil {
		return normalized, fmt.Errorf("create temp prefs: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return normalized, fmt.Errorf("write temp prefs: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return normalized, fmt.Errorf("close temp prefs: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return normalized, fmt.Errorf("rename prefs: %w", err)
	}
	cleanupTmp = false
	return normalized, nil
}

type screenRect struct {
	X         int
	Y         int
	Width     int
	Height    int
	WorkX     int
	WorkY     int
	IsPrimary bool
}

func getEffectiveScreens(ctx context.Context) []runtime.Screen {
	if hasWailsFrontend(ctx) {
		if screens, err := runtime.ScreenGetAll(ctx); err == nil && len(screens) > 0 {
			return screens
		}
	}
	rects := listMonitorRects()
	if len(rects) == 0 {
		return nil
	}
	screens := make([]runtime.Screen, 0, len(rects))
	for _, r := range rects {
		if r.Width <= 0 || r.Height <= 0 {
			continue
		}
		var s runtime.Screen
		s.IsPrimary = r.IsPrimary
		s.IsCurrent = r.IsPrimary
		s.Width = r.Width
		s.Height = r.Height
		s.Size.Width = r.Width
		s.Size.Height = r.Height
		s.PhysicalSize.Width = r.Width
		s.PhysicalSize.Height = r.Height
		screens = append(screens, s)
	}
	return screens
}

func screenDims(s runtime.Screen) (int, int) {
	if goruntime.GOOS == "windows" && s.PhysicalSize.Width > 0 && s.PhysicalSize.Height > 0 {
		return s.PhysicalSize.Width, s.PhysicalSize.Height
	}
	w, h := s.Size.Width, s.Size.Height
	if w <= 0 || h <= 0 {
		w, h = s.Width, s.Height
	}
	if w <= 0 || h <= 0 {
		w, h = s.PhysicalSize.Width, s.PhysicalSize.Height
	}
	return w, h
}

func isWindowPositionValid(x, y, width, height int, screens []runtime.Screen) bool {
	if len(screens) == 0 || x <= -10000 || y <= -10000 {
		return false
	}
	if width <= 0 {
		width = normalWindowMinWidth
	}
	if height <= 0 {
		height = miniWindowMinHeight
	}

	minVisibleW := 80
	if width < minVisibleW {
		minVisibleW = width
	}
	minVisibleH := 60
	if height < minVisibleH {
		minVisibleH = height
	}

	if len(screens) == 1 {
		sw, sh := screenDims(screens[0])
		if sw <= 0 || sh <= 0 {
			return false
		}
		return x+width >= minVisibleW && x <= sw-minVisibleW && y >= -16 && y <= sh-minVisibleH
	}

	totalW := 0
	totalH := 0
	for _, s := range screens {
		sw, sh := screenDims(s)
		if sw > 0 {
			totalW += sw
		}
		if sh > 0 {
			totalH += sh
		}
	}
	if totalW <= 0 || totalH <= 0 {
		return false
	}
	return x+width >= -totalW+minVisibleW && x <= totalW-minVisibleW && y >= -totalH+minVisibleH && y <= totalH-minVisibleH
}
