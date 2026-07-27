package main

import (
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/razorfx9/IllumioOperationsConsole/cmd"
	"github.com/razorfx9/IllumioOperationsConsole/cmd/pcemgmt"
	"github.com/razorfx9/IllumioOperationsConsole/gui"
	"github.com/razorfx9/IllumioOperationsConsole/utils"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var frontendAssets embed.FS

const workerSwitch = "--amber-worker"

func main() {
	if len(os.Args) > 1 && os.Args[1] == workerSwitch {
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
		gui.ApplyWorkerSecrets(cmd.RootCmd)
		runCLI()
		return
	}

	// Preserve the original CLI for source builds and advanced users. The
	// production executable uses the Windows GUI subsystem, so the GUI itself
	// invokes this path only through redirected worker pipes.
	if len(os.Args) > 1 {
		runCLI()
		return
	}

	app, err := gui.NewApp()
	if err != nil {
		gui.ShowFatalError("Illumio Operations Console", err.Error())
		return
	}

	browserPath := ""
	if app.Paths.RuntimeReady() {
		browserPath = app.Paths.RuntimeDir
	} else if app.Paths.PortableRelease {
		gui.ShowFatalError("Illumio Operations Console", "The bundled WebView2 runtime is missing or incomplete. Extract the complete portable ZIP to a writable local folder and try again.")
		return
	}

	err = wails.Run(&options.App{
		Title:                    "Illumio Operations Console",
		Width:                    1280,
		Height:                   820,
		MinWidth:                 1024,
		MinHeight:                700,
		BackgroundColour:         options.NewRGB(8, 6, 3),
		EnableDefaultContextMenu: false,
		AssetServer:              &assetserver.Options{Assets: frontendAssets},
		OnStartup:                app.Startup,
		OnShutdown:               app.Shutdown,
		Bind:                     []interface{}{app},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewBrowserPath:   browserPath,
			WebviewUserDataPath:  app.Paths.WebViewDataDir,
			IsZoomControlEnabled: false,
			DisablePinchZoom:     true,
			EnableSwipeGestures:  false,
			ResizeDebounceMS:     16,
			WindowClassName:      "IllumioOperationsConsole",
		},
	})
	if err != nil {
		gui.ShowFatalError("Illumio Operations Console", err.Error())
	}
}

// runCLI retains Workloader's original aliases and multi-PCE dispatch while
// making its argument indexing safe for GUI worker invocations.
func runCLI() {
	utils.SetUpLogging()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "target-pces":
			if len(os.Args) >= 3 && os.Args[2] != "-h" && os.Args[2] != "--help" {
				csvData, err := utils.ParseCSV(os.Args[2])
				if err != nil {
					utils.LogError(err.Error())
					return
				}
				pceMap := make(map[string]bool)
				for _, row := range csvData {
					if len(row) > 0 {
						pceMap[row[0]] = true
					}
				}
				for _, pce := range pcemgmt.GetAllPCENames() {
					if pceMap[pce] {
						runChild(append(os.Args[3:], "--pce", pce)...)
					}
				}
				return
			}
		case "all-pces":
			if len(os.Args) >= 2 && (len(os.Args) == 2 || (os.Args[2] != "-h" && os.Args[2] != "--help")) {
				for _, pce := range pcemgmt.GetAllPCENames() {
					runChild(append(os.Args[2:], "--pce", pce)...)
				}
				return
			}
		case "explorer":
			runChild(append([]string{"legacy-explorer"}, os.Args[2:]...)...)
			return
		case "flowsummary":
			utils.LogWarning("this command has been renamed to appgroup-flow-summary. please use workloader appgroup-flow-summary in the future", true)
			if len(os.Args) > 2 && os.Args[2] == "appgroup" {
				runChild(append([]string{"appgroup-flow-summary"}, os.Args[3:]...)...)
			}
			return
		case "eb-import":
			utils.LogWarning("this command has been renamed to deny-rule-import. please use deny-rule-import in the future", true)
			runChild(append([]string{"deny-rule-import"}, os.Args[2:]...)...)
			return
		case "eb-export":
			utils.LogWarning("this command has been renamed to deny-rule-export. please use deny-rule-export in the future", true)
			runChild(append([]string{"deny-rule-export"}, os.Args[2:]...)...)
			return
		case "deny-rule-import", "deny-rule-export":
			utils.LogWarning("deny rules as a separate object are deprecated in PCE version 24+. use rule-import and rule-export instead.", true)
		case "mode":
			utils.LogWarning("this command has been removed. use wkld-import with --allow-enforcement-changes", true)
			return
		}
	}

	cmd.Execute()
}

func runChild(args ...string) {
	utils.LogInfof(false, "executing child command: %s", strings.Join(gui.RedactArguments(args), " "))
	command := exec.Command(os.Args[0], append([]string{workerSwitch}, args...)...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Dir = filepath.Dir(os.Args[0])
	if err := command.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
