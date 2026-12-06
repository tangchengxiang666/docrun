//go:build !unix

package docrun

import (
	"os"
	"os/exec"
)

func setProcGroup(cmd *exec.Cmd) {}

func killGroup(pid int) {
	if pid <= 0 {
		return
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = p.Kill()
}
