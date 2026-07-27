//go:build windows

package gui

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	jobObjectExtendedLimitInfoClass = 9
	jobObjectLimitKillOnJobClose    = 0x00002000
	createNoWindow                  = 0x08000000
	processTerminate                = 0x0001
	processSetQuota                 = 0x0100
)

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

var (
	kernel32ProcessDLL       = syscall.NewLazyDLL("kernel32.dll")
	createJobObject          = kernel32ProcessDLL.NewProc("CreateJobObjectW")
	setInformationJobObject  = kernel32ProcessDLL.NewProc("SetInformationJobObject")
	assignProcessToJobObject = kernel32ProcessDLL.NewProc("AssignProcessToJobObject")
	terminateJobObject       = kernel32ProcessDLL.NewProc("TerminateJobObject")
	closeHandle              = kernel32ProcessDLL.NewProc("CloseHandle")
)

type processContainer struct {
	command *exec.Cmd
	job     syscall.Handle
}

func prepareHiddenCommand(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func startContainedProcess(command *exec.Cmd) (*processContainer, error) {
	jobValue, _, createErr := createJobObject.Call(0, 0)
	if jobValue == 0 {
		return nil, fmt.Errorf("create Windows job object: %w", createErr)
	}
	job := syscall.Handle(jobValue)
	limits := jobObjectExtendedLimitInformation{}
	limits.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	result, _, setErr := setInformationJobObject.Call(
		uintptr(job), jobObjectExtendedLimitInfoClass, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits),
	)
	if result == 0 {
		closeHandle.Call(uintptr(job))
		return nil, fmt.Errorf("configure Windows job object: %w", setErr)
	}
	if err := command.Start(); err != nil {
		closeHandle.Call(uintptr(job))
		return nil, err
	}
	processHandle, openErr := syscall.OpenProcess(processTerminate|processSetQuota, false, uint32(command.Process.Pid))
	if openErr != nil {
		_ = command.Process.Kill()
		closeHandle.Call(uintptr(job))
		return nil, fmt.Errorf("open worker process: %w", openErr)
	}
	result, _, assignErr := assignProcessToJobObject.Call(uintptr(job), uintptr(processHandle))
	closeHandle.Call(uintptr(processHandle))
	if result == 0 {
		_ = command.Process.Kill()
		closeHandle.Call(uintptr(job))
		return nil, fmt.Errorf("assign worker to Windows job object: %w", assignErr)
	}
	return &processContainer{command: command, job: job}, nil
}

func (p *processContainer) Kill() error {
	if p.job == 0 {
		return nil
	}
	result, _, err := terminateJobObject.Call(uintptr(p.job), 1)
	if result == 0 {
		return fmt.Errorf("terminate Windows job object: %w", err)
	}
	return nil
}

func (p *processContainer) Close() {
	if p.job != 0 {
		closeHandle.Call(uintptr(p.job))
		p.job = 0
	}
}
