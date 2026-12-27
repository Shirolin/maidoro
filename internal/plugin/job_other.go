//go:build !windows

package plugin

import (
	"os/exec"
	"syscall"
)

type jobObject struct{}

// prepareCommand places each plugin in its own process group so forced shutdown
// can clean up child processes spawned by the plugin. We intentionally do NOT set
// Linux Pdeathsig because Go may recycle OS threads (M) while the parent process
// is still alive, which would prematurely kill running plugins.
func prepareCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func terminateProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	_ = cmd.Process.Kill()
}

func newKillOnCloseJob() (*jobObject, error) { return &jobObject{}, nil }
func (j *jobObject) assign(pid int) error    { return nil }
func (j *jobObject) close()                  {}
