//go:build windows

package gui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	user32DLL    = syscall.NewLazyDLL("user32.dll")
	shell32DLL   = syscall.NewLazyDLL("shell32.dll")
	messageBoxW  = user32DLL.NewProc("MessageBoxW")
	shellExecute = shell32DLL.NewProc("ShellExecuteW")
)

func ShowFatalError(title, message string) {
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	messagePtr, _ := syscall.UTF16PtrFromString(message)
	messageBoxW.Call(0, uintptr(unsafe.Pointer(messagePtr)), uintptr(unsafe.Pointer(titlePtr)), 0x10)
}

func ensureRuntimeAccess(runtimeDir string) error {
	marker := filepath.Join(runtimeDir, ".amber-acl-ok")
	if fileExists(marker) {
		return nil
	}
	for _, sid := range []string{"*S-1-15-2-2:(OI)(CI)(RX)", "*S-1-15-2-1:(OI)(CI)(RX)"} {
		command := exec.Command("icacls.exe", runtimeDir, "/grant", sid, "/T", "/C", "/Q")
		prepareHiddenCommand(command)
		if output, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("grant WebView2 AppContainer access: %w (%s)", err, string(output))
		}
	}
	return os.WriteFile(marker, []byte("ACLs applied by Illumio Operations Console\r\n"), 0600)
}

func openFolder(path string) error {
	operation, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(path)
	result, _, callErr := shellExecute.Call(
		0,
		uintptr(unsafe.Pointer(operation)),
		uintptr(unsafe.Pointer(target)),
		0,
		0,
		1, // SW_SHOWNORMAL
	)
	if result <= 32 {
		return fmt.Errorf("open folder in Windows Explorer (ShellExecute code %d): %w", result, callErr)
	}
	return nil
}
