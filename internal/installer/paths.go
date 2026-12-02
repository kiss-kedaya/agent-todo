package installer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type resolvedPaths struct {
	userHome     string
	claudeHome   string
	claudeJSON   string
	codexHome    string
	geminiHome   string
	agyConfigDir string
	agySkillsDir string
	cursorHome   string
	agentsHome   string
	projectDir   string
	cliBin       string
	mcpBin       string
}

func resolvePaths(opts Options) (resolvedPaths, error) {
	var p resolvedPaths

	if strings.TrimSpace(opts.HomeDir) != "" {
		abs, err := filepath.Abs(opts.HomeDir)
		if err != nil {
			return p, fmt.Errorf("resolve home dir: %w", err)
		}
		p.userHome = abs
	} else {
		uh, err := os.UserHomeDir()
		if err != nil {
			return p, fmt.Errorf("resolve user home dir: %w", err)
		}
		p.userHome = filepath.Clean(uh)
	}

	var err error
	if p.claudeHome, err = resolveDirOverride(opts.ClaudeHome, func() string {
		if opts.HomeDir == "" {
			if env := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); env != "" {
				return env
			}
		}
		return filepath.Join(p.userHome, ".claude")
	}); err != nil {
		return p, fmt.Errorf("resolve claude home: %w", err)
	}

	if p.claudeJSON, err = resolveDirOverride(opts.ClaudeJSON, func() string {
		return filepath.Join(p.userHome, ".claude.json")
	}); err != nil {
		return p, fmt.Errorf("resolve claude json: %w", err)
	}

	if p.codexHome, err = resolveDirOverride(opts.CodexHome, func() string {
		if opts.HomeDir == "" {
			if env := strings.TrimSpace(os.Getenv("CODEX_HOME")); env != "" {
				return env
			}
		}
		return filepath.Join(p.userHome, ".codex")
	}); err != nil {
		return p, fmt.Errorf("resolve codex home: %w", err)
	}

	if p.geminiHome, err = resolveDirOverride(opts.GeminiHome, func() string {
		return filepath.Join(p.userHome, ".gemini")
	}); err != nil {
		return p, fmt.Errorf("resolve gemini home: %w", err)
	}

	if p.agyConfigDir, err = resolveDirOverride(opts.AgyConfigDir, func() string {
		return filepath.Join(p.geminiHome, "config")
	}); err != nil {
		return p, fmt.Errorf("resolve antigravity config dir: %w", err)
	}

	switch {
	case strings.TrimSpace(opts.GeminiHome) != "":
		p.agySkillsDir = filepath.Join(p.geminiHome, "antigravity", "skills")
	case strings.TrimSpace(opts.AgyConfigDir) != "":
		if filepath.Base(p.agyConfigDir) == "config" {
			p.agySkillsDir = filepath.Join(filepath.Dir(p.agyConfigDir), "antigravity", "skills")
		} else {
			p.agySkillsDir = filepath.Join(p.agyConfigDir, "antigravity", "skills")
		}
	default:
		p.agySkillsDir = filepath.Join(p.geminiHome, "antigravity", "skills")
	}

	if p.cursorHome, err = resolveDirOverride(opts.CursorHome, func() string {
		return filepath.Join(p.userHome, ".cursor")
	}); err != nil {
		return p, fmt.Errorf("resolve cursor home: %w", err)
	}

	if p.agentsHome, err = resolveDirOverride(opts.AgentsHome, func() string {
		return filepath.Join(p.userHome, ".agents")
	}); err != nil {
		return p, fmt.Errorf("resolve agents home: %w", err)
	}

	if opts.Scope.includesProject() {
		rawProj := strings.TrimSpace(opts.ProjectDir)
		if rawProj == "" {
			rawProj, err = os.Getwd()
			if err != nil {
				return p, fmt.Errorf("resolve working directory: %w", err)
			}
		}
		p.projectDir, err = filepath.Abs(rawProj)
		if err != nil {
			return p, fmt.Errorf("resolve project dir: %w", err)
		}
		if !opts.Uninstall {
			info, statErr := os.Stat(p.projectDir)
			if statErr != nil {
				return p, fmt.Errorf("project directory %q: %w", p.projectDir, statErr)
			}
			if !info.IsDir() {
				return p, fmt.Errorf("project path %q is not a directory", p.projectDir)
			}
		}
	}

	p.cliBin, p.mcpBin, err = resolveBinaries(opts)
	if err != nil {
		return p, err
	}

	return p, nil
}

func resolveDirOverride(explicit string, fallback func() string) (string, error) {
	v := strings.TrimSpace(explicit)
	if v == "" {
		v = fallback()
	}
	return filepath.Abs(v)
}

func resolveBinaries(opts Options) (cliBin, mcpBin string, err error) {
	exeSuffix := ""
	if runtime.GOOS == "windows" {
		exeSuffix = ".exe"
	}

	var baseBinDir string
	if strings.TrimSpace(opts.BinDir) != "" {
		baseBinDir, err = filepath.Abs(opts.BinDir)
		if err != nil {
			return "", "", fmt.Errorf("resolve bin-dir: %w", err)
		}
	}

	var selfExe string
	if exe, exeErr := os.Executable(); exeErr == nil {
		selfExe = filepath.Clean(exe)
	}

	if strings.TrimSpace(opts.CLIBin) != "" {
		cliBin, err = filepath.Abs(opts.CLIBin)
		if err != nil {
			return "", "", fmt.Errorf("resolve cli-bin: %w", err)
		}
	} else if baseBinDir != "" {
		cliBin = filepath.Join(baseBinDir, "todo-cli"+exeSuffix)
	} else if selfExe != "" && isNamedBinary(selfExe, "todo-cli") {
		cliBin = selfExe
	} else if selfExe != "" {
		sib := filepath.Join(filepath.Dir(selfExe), "todo-cli"+exeSuffix)
		if fileExists(sib) {
			cliBin = sib
		} else if lp, lpErr := exec.LookPath("todo-cli"); lpErr == nil {
			cliBin, _ = filepath.Abs(lp)
		} else {
			cliBin = sib
		}
	} else if lp, lpErr := exec.LookPath("todo-cli"); lpErr == nil {
		cliBin, _ = filepath.Abs(lp)
	} else {
		return "", "", fmt.Errorf("unable to locate todo-cli binary; specify --cli-bin")
	}

	if strings.TrimSpace(opts.MCPBin) != "" {
		mcpBin, err = filepath.Abs(opts.MCPBin)
		if err != nil {
			return "", "", fmt.Errorf("resolve mcp-bin: %w", err)
		}
	} else if baseBinDir != "" {
		mcpBin = filepath.Join(baseBinDir, "todo-mcp"+exeSuffix)
	} else {
		sib := filepath.Join(filepath.Dir(cliBin), "todo-mcp"+exeSuffix)
		if fileExists(sib) {
			mcpBin = sib
		} else if lp, lpErr := exec.LookPath("todo-mcp"); lpErr == nil {
			mcpBin, _ = filepath.Abs(lp)
		} else {
			mcpBin = sib
		}
	}

	return cliBin, mcpBin, nil
}

func isNamedBinary(path, target string) bool {
	base := strings.ToLower(filepath.Base(path))
	base = strings.TrimSuffix(base, ".exe")
	return base == strings.ToLower(target)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
