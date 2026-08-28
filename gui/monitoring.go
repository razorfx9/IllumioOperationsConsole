package gui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/razorfx9/IllumioOperationsConsole/monitoring"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) GetMonitoringState() monitoring.State {
	return a.monitor.State()
}

func (a *App) SetMonitoringProfile(name string) error {
	return a.monitor.SetProfile(name)
}

func (a *App) SaveMonitoringSettings(update monitoring.SettingsUpdate) error {
	return a.monitor.SaveSettings(update)
}

func (a *App) RefreshMonitoring() {
	a.monitor.Refresh()
}

func (a *App) GetMonitoringInventory() monitoring.InventoryState {
	return a.monitor.Inventory()
}

func (a *App) RefreshMonitoringInventory(policyVersion string) (monitoring.InventoryState, error) {
	return a.monitor.RefreshInventory(policyVersion)
}

func (a *App) GetMonitoringDrilldown(request monitoring.DrilldownRequest) (monitoring.DrilldownResponse, error) {
	return a.monitor.Drilldown(request)
}

func (a *App) GetMonitoringAnomalies(days, limit int) []monitoring.AnomalyEvent {
	return a.monitor.Anomalies(days, limit)
}

func (a *App) RefreshMonitoringPolicy() error {
	return a.monitor.RefreshPolicyMetrics()
}

func (a *App) StartMonitoringBlockedReconcile() bool {
	return a.monitor.StartBlockedReconcile()
}

func (a *App) StartMonitoringTamperingReconcile() bool {
	return a.monitor.StartTamperingReconcile()
}

func (a *App) TestMonitoringWebhooks() error {
	return a.monitor.TestWebhooks()
}

func (a *App) ExportMonitoringReportCSV() (string, error) {
	content, err := a.monitor.ReportCSV()
	if err != nil {
		return "", err
	}
	return a.saveMonitoringFile("Export monitoring report", "monitoring-report.csv", "CSV files", "*.csv", content)
}

func (a *App) ExportMonitoringDrilldownCSV(request monitoring.DrilldownRequest) (string, error) {
	content, err := a.monitor.DrilldownCSV(request)
	if err != nil {
		return "", err
	}
	name := "monitoring-" + sanitizeFilename(request.Metric)
	if strings.TrimSpace(request.Target) != "" {
		name += "-" + sanitizeFilename(request.Target)
	}
	return a.saveMonitoringFile("Export monitoring drilldown", name+".csv", "CSV files", "*.csv", content)
}

func (a *App) SaveMonitoringNarrative(content string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", errors.New("narrative is empty")
	}
	return a.saveMonitoringFile("Save executive summary", "illumio-executive-summary.txt", "Text files", "*.txt", []byte(content))
}

func (a *App) saveMonitoringFile(title, defaultName, displayName, pattern string, content []byte) (string, error) {
	path, err := wailsruntime.SaveFileDialog(a.context(), wailsruntime.SaveDialogOptions{
		Title: title, DefaultFilename: defaultName,
		Filters: []wailsruntime.FileFilter{{DisplayName: displayName, Pattern: pattern}},
	})
	if err != nil || strings.TrimSpace(path) == "" {
		return path, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, content, 0o600); err != nil {
		return "", err
	}
	return abs, nil
}
