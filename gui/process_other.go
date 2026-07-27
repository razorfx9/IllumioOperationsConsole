//go:build !windows

package gui

import "os/exec"

type processContainer struct {
	command *exec.Cmd
}

func prepareHiddenCommand(*exec.Cmd) {}

func startContainedProcess(command *exec.Cmd) (*processContainer, error) {
	if err := command.Start(); err != nil {
		return nil, err
	}
	return &processContainer{command: command}, nil
}

func (p *processContainer) Kill() error { return p.command.Process.Kill() }
func (p *processContainer) Close()      {}
