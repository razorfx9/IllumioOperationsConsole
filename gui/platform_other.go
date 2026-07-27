//go:build !windows

package gui

import (
	"fmt"
	"os/exec"
)

func ShowFatalError(title, message string) { fmt.Printf("%s: %s\n", title, message) }
func ensureRuntimeAccess(string) error     { return nil }
func openFolder(path string) error         { return exec.Command("xdg-open", path).Start() }
