package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	workloadercmd "github.com/razorfx9/IllumioOperationsConsole/cmd"
	"github.com/razorfx9/IllumioOperationsConsole/monitoring"
	"github.com/razorfx9/IllumioOperationsConsole/utils"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	Paths   PortablePaths
	storage *Storage
	catalog []CommandDescriptor
	jobs    *JobManager
	monitor *monitoring.Service
	ctx     context.Context
	mu      sync.RWMutex
}

func NewApp() (*App, error) {
	paths, err := NewPortablePaths()
	if err != nil {
		return nil, err
	}
	return NewAppWithPaths(paths)
}

func NewAppWithPaths(paths PortablePaths) (*App, error) {
	if err := paths.ValidateRuntime(); err != nil {
		return nil, err
	}
	if paths.RuntimeReady() {
		if err := ensureRuntimeAccess(paths.RuntimeDir); err != nil && paths.PortableRelease {
			return nil, err
		}
	}
	storage := NewStorage(paths)
	app := &App{Paths: paths, storage: storage, catalog: BuildCatalog(workloadercmd.RootCmd)}
	app.jobs = NewJobManager(paths, storage, app.emit)
	monitor, err := monitoring.NewService(paths.DataDir, storage, app.emit)
	if err != nil {
		return nil, err
	}
	app.monitor = monitor
	app.jobs.SetLifecycleCallbacks(
		func(request RunRequest) { app.monitor.PauseForWorkloader(request.PCEs, true) },
		func(request RunRequest) { app.monitor.PauseForWorkloader(request.PCEs, false) },
	)
	return app, nil
}

func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
	a.monitor.Start(ctx)
}

func (a *App) Shutdown(context.Context) {
	a.jobs.Shutdown()
	a.monitor.Shutdown()
}

func (a *App) emit(name string, payload any) {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx != nil {
		wailsruntime.EventsEmit(ctx, name, payload)
	}
}

func (a *App) GetCatalog() []CommandDescriptor {
	return append([]CommandDescriptor(nil), a.catalog...)
}

func (a *App) GetState() (AppState, error) {
	pces, tenants, err := a.storage.Profiles()
	if err != nil {
		return AppState{}, err
	}
	settings, err := a.storage.LoadSettings()
	if err != nil {
		return AppState{}, err
	}
	return AppState{
		Version: utils.GetVersion(), Paths: a.Paths, PCEs: pces, Tenants: tenants, Settings: settings,
		Prerequisites: CheckPrerequisites(), ActiveJob: a.jobs.Active(),
	}, nil
}

func (a *App) SaveSettings(settings AppSettings) error {
	return a.storage.SaveSettings(settings)
}

func (a *App) SavePCEProfile(request ProfileRequest) error {
	if err := a.storage.SavePCE(request); err != nil {
		return err
	}
	a.monitor.InvalidateProfile(request.Profile.Name)
	return nil
}

func (a *App) SaveTenantProfile(request TenantRequest) error {
	return a.storage.SaveTenant(request)
}

func (a *App) RemoveProfile(name string) error {
	if err := a.storage.RemoveProfile(name); err != nil {
		return err
	}
	a.monitor.InvalidateProfile(name)
	return nil
}

func (a *App) ImportConfig(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("select a pce.yaml file to import")
	}
	return a.storage.ImportConfig(path)
}

func (a *App) ChooseConfigFile() (string, error) {
	ctx := a.context()
	return wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{
		Title:   "Import Workloader pce.yaml",
		Filters: []wailsruntime.FileFilter{{DisplayName: "YAML configuration", Pattern: "*.yaml;*.yml"}},
	})
}

func (a *App) ChooseFile(title, pattern string) (string, error) {
	if pattern == "" {
		pattern = "*.*"
	}
	return wailsruntime.OpenFileDialog(a.context(), wailsruntime.OpenDialogOptions{
		Title:   title,
		Filters: []wailsruntime.FileFilter{{DisplayName: "Supported files", Pattern: pattern}, {DisplayName: "All files", Pattern: "*.*"}},
	})
}

func (a *App) RunCommand(request RunRequest) (JobStatus, error) {
	if !a.commandExists(request.Command) {
		return JobStatus{}, fmt.Errorf("unknown Workloader command %q", request.Command)
	}
	status, err := a.jobs.Enqueue(request)
	if err != nil {
		return JobStatus{}, err
	}
	a.rememberCommand(request.Command)
	return status, nil
}

func (a *App) CancelJob(id string) error {
	return a.jobs.Cancel(id)
}

func (a *App) GetJobs() []JobStatus {
	return a.jobs.List()
}

func (a *App) OpenFolder(path string) error {
	folder, err := portableFolderForPath(path, a.Paths.DataDir)
	if err != nil {
		return err
	}
	return openFolder(folder)
}

func portableFolderForPath(path, dataDir string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("locate run artifact: %w", err)
	}
	folder := abs
	if !info.IsDir() {
		folder = filepath.Dir(abs)
	}
	root, err := filepath.Abs(dataDir)
	if err != nil {
		return "", err
	}
	folder = filepath.Clean(folder)
	root = filepath.Clean(root)
	relative, err := filepath.Rel(root, folder)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", errors.New("only portable application data folders can be opened")
	}
	return folder, nil
}

func (a *App) context() context.Context {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.ctx == nil {
		return context.Background()
	}
	return a.ctx
}

func (a *App) commandExists(name string) bool {
	for _, command := range a.catalog {
		if command.Name == name {
			return true
		}
	}
	return false
}

func (a *App) rememberCommand(command string) {
	settings, err := a.storage.LoadSettings()
	if err != nil {
		return
	}
	recent := []string{command}
	for _, existing := range settings.RecentCommands {
		if existing != command {
			recent = append(recent, existing)
		}
	}
	settings.RecentCommands = recent
	_ = a.storage.SaveSettings(settings)
}

func CheckPrerequisites() map[string]Prerequisite {
	tools := map[string][]string{
		"aws":    {"sts", "get-caller-identity", "--output", "json"},
		"az":     {"account", "show", "--output", "json"},
		"gcloud": {"auth", "list", "--filter=status:ACTIVE", "--format=value(account)"},
	}
	result := make(map[string]Prerequisite, len(tools))
	var mu sync.Mutex
	var wait sync.WaitGroup
	for name, arguments := range tools {
		name, arguments := name, arguments
		wait.Add(1)
		go func() {
			defer wait.Done()
			status := checkTool(name, arguments)
			mu.Lock()
			result[name] = status
			mu.Unlock()
		}()
	}
	wait.Wait()
	return result
}

func checkTool(name string, arguments []string) Prerequisite {
	path, err := exec.LookPath(name)
	if err != nil {
		return Prerequisite{Name: name, Message: fmt.Sprintf("%s CLI is not installed or is not on PATH", name)}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path, arguments...)
	prepareHiddenCommand(command)
	output, err := command.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return Prerequisite{Name: name, Path: path, Message: fmt.Sprintf("%s CLI was found but its authentication check timed out", name)}
	}
	if err != nil || len(strings.TrimSpace(string(output))) == 0 {
		return Prerequisite{Name: name, Path: path, Message: fmt.Sprintf("%s CLI is installed but no active authenticated session was detected", name)}
	}
	return Prerequisite{Name: name, Path: path, Available: true, Message: fmt.Sprintf("%s CLI is installed and authenticated", name)}
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
