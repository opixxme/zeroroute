//go:build windows

// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package opencodedaemon

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// defaultStarter spawns the daemon. Windows has no process groups in the
// Unix sense (no Setpgid, no negative-PID kill), so the process is spawned
// plain and Terminate kills it directly.
func defaultStarter(_ context.Context, binary string, args []string, dir string, env []string) (Process, error) {
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// One Wait ever: the goroutine below owns it, and Wait()/Terminate()
	// only observe its result. Calling cmd.Wait() twice is an error in
	// os/exec, so neither the manager's exit watcher nor Terminate may
	// call it themselves.
	p := &cmdProcess{cmd: cmd, done: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

type cmdProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

func (p *cmdProcess) Pid() int { return p.cmd.Process.Pid }

// Wait blocks until the process exits and reports its exit error.
func (p *cmdProcess) Wait() error {
	<-p.done
	return p.err
}

// Terminate gives the server a grace period to exit on its own, then kills
// it. There is no SIGTERM on Windows, so this is Kill after the grace.
func (p *cmdProcess) Terminate() error {
	pid := p.cmd.Process.Pid
	select {
	case <-p.done:
		return nil
	case <-time.After(stopGrace):
	}
	_ = p.cmd.Process.Kill()
	select {
	case <-p.done:
		return nil
	case <-time.After(2 * time.Second):
	}
	return fmt.Errorf("opencode daemon: process %d did not exit after Kill", pid)
}
