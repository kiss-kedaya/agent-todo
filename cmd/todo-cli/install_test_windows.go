//go:build windows

package main

import (
	"bytes"
	"os/exec"
	"syscall"
)

func runShellCommand(cmdStr, dir string, env []string, stdin []byte) (string, string, error) {
	c := exec.Command("cmd.exe")
	c.Dir = dir
	c.Env = env
	c.Stdin = bytes.NewReader(stdin)
	c.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd.exe /d /s /c "` + cmdStr + `"`,
	}
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	err := c.Run()
	return stdout.String(), stderr.String(), err
}
