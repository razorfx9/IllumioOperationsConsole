package monitoring

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const collectionInterval = 5 * time.Minute
const monitoringSettingsSchemaVersion = 2

// Credentials are resolved inside Go from Workloader's encrypted profile
// vault. They are deliberately absent from all Wails-facing state types.
type Credentials struct {
	ProfileName string
	FQDN        string
	Port        int
	Org         int
	APIUser     string
	APISecret   string
	Proxy       string
	DisableTLS  bool
}

type SecretSettings struct {
	WebhookURL             string
	DailySummaryWebhookURL string
}

type CredentialResolver interface {
	DefaultPCEProfile() (string, error)
	ResolvePCECredentials(name string) (Credentials, error)
	LoadMonitoringSecrets(name string) (SecretSettings, error)
	SaveMonitoringSecrets(name string, secrets SecretSettings) error
}

type Settings struct {
	SchemaVersion                int             `json:"schemaVersion"`
	TrafficTargets               []TrafficTarget `json:"trafficTargets"`
	SourceExclusions             []TrafficTarget `json:"sourceExclusions"`
	HistoryDays                  int             `json:"historyDays"`
	APIMaxRPM                    int             `json:"apiMaxRPM"`
	BlockedPortDailyEnabled      bool            `json:"blockedPortDailyEnabled"`
	BlockedRollingDedupeBackend  string          `json:"blockedRollingDedupeBackend"`
	BlockedHostMetricsEnabled    bool            `json:"blockedHostMetricsEnabled"`
	BlockedHostRetentionMode     string          `json:"blockedHostRetentionMode"`
	RulesMetricsEnabled          bool            `json:"rulesMetricsEnabled"`
	DiagnosticsEnabled           bool            `json:"diagnosticsEnabled"`
	BlockedMAWindow              int             `json:"blockedMAWindow"`
	DailyMAWindow                int             `json:"dailyMAWindow"`
	BlockedAnomalyPct            float64         `json:"blockedAnomalyPct"`
	BlockedAlertMinLatest        int             `json:"blockedAlertMinLatest"`
	BlockedAnomalyBaseline       string          `json:"blockedAnomalyBaseline"`
	BlockedAnomalyDays           int             `json:"blockedAnomalyDays"`
	BlockedAnomalyMinCoveragePct float64         `json:"blockedAnomalyMinCoveragePct"`
	VENMAWindow                  int             `json:"venMAWindow"`
	VENAnomalyPct                float64         `json:"venAnomalyPct"`
	VENAnomalyBaseline           string          `json:"venAnomalyBaseline"`
	VENAnomalyDays               int             `json:"venAnomalyDays"`
	VENAnomalyMinCoveragePct     float64         `json:"venAnomalyMinCoveragePct"`
	TamperingMAWindow            int             `json:"tamperingMAWindow"`
	TamperingAnomalyPct          float64         `json:"tamperingAnomalyPct"`
	TamperingAnomalyBaseline     string          `json:"tamperingAnomalyBaseline"`
	TamperingAnomalyDays         int             `json:"tamperingAnomalyDays"`
	TamperingAnomalyMinPct       float64         `json:"tamperingAnomalyMinCoveragePct"`
	TamperingDailyAnomalyPct     float64         `json:"tamperingDailyAnomalyPct"`
	Timezone                     string          `json:"timezone"`
	WebhookEnabled               bool            `json:"webhookEnabled"`
	WebhookProvider              string          `json:"webhookProvider"`
	WebhookURLSet                bool            `json:"webhookUrlSet"`
	WebhookSlackChannel          string          `json:"webhookSlackChannel"`
	WebhookSlackUsername         string          `json:"webhookSlackUsername"`
	WebhookSlackIconEmoji        string          `json:"webhookSlackIconEmoji"`
	WebhookTeamsTitlePrefix      string          `json:"webhookTeamsTitlePrefix"`
	DailySummaryWebhookEnabled   bool            `json:"dailySummaryWebhookEnabled"`
	DailySummaryWebhookProvider  string          `json:"dailySummaryWebhookProvider"`
	DailySummaryWebhookURLSet    bool            `json:"dailySummaryWebhookUrlSet"`
	DailySummarySlackChannel     string          `json:"dailySummarySlackChannel"`
	DailySummarySlackUsername    string          `json:"dailySummarySlackUsername"`
	DailySummarySlackIconEmoji   string          `json:"dailySummarySlackIconEmoji"`
	DailySummaryTeamsTitlePrefix string          `json:"dailySummaryTeamsTitlePrefix"`
}

type SettingsUpdate struct {
	Settings                    Settings `json:"settings"`
	WebhookURL                  string   `json:"webhookUrl,omitempty"`
	ClearWebhookURL             bool     `json:"clearWebhookUrl,omitempty"`
	DailySummaryWebhookURL      string   `json:"dailySummaryWebhookUrl,omitempty"`
	ClearDailySummaryWebhookURL bool     `json:"clearDailySummaryWebhookUrl,omitempty"`
}

type State struct {
	ActiveProfile string          `json:"activeProfile"`
	Status        string          `json:"status"`
	Message       string          `json:"message,omitempty"`
	PausedReason  string          `json:"pausedReason,omitempty"`
	LastRun       *time.Time      `json:"lastRun,omitempty"`
	NextRun       *time.Time      `json:"nextRun,omitempty"`
	Refreshing    bool            `json:"refreshing"`
	Settings      Settings        `json:"settings"`
	Stats         DashboardStats  `json:"stats"`
	Blocked       ReconcileStatus `json:"blockedReconcile"`
	Tampering     ReconcileStatus `json:"tamperingReconcile"`
}

type ReconcileStatus struct {
	Running           bool       `json:"running"`
	TriggerReason     string     `json:"triggerReason,omitempty"`
	StartedAt         *time.Time `json:"startedAt,omitempty"`
	FinishedAt        *time.Time `json:"finishedAt,omitempty"`
	Days              int        `json:"days,omitempty"`
	Updated           int        `json:"updated,omitempty"`
	Failed            int        `json:"failed,omitempty"`
	Message           string     `json:"message,omitempty"`
	StartupSkipped    bool       `json:"startupSkipped,omitempty"`
	StartupSkipReason string     `json:"startupSkipReason,omitempty"`
}

type DrilldownRequest struct {
	Metric string `json:"metric"`
	Target string `json:"target,omitempty"`
}

type AnomalyEvent struct {
	Timestamp          time.Time `json:"timestamp"`
	Event              string    `json:"event"`
	State              string    `json:"state"`
	Metric             string    `json:"metric"`
	TargetName         string    `json:"targetName,omitempty"`
	TargetKind         string    `json:"targetKind,omitempty"`
	Latest5m           int       `json:"latest5m,omitempty"`
	MovingAvg5m        float64   `json:"movingAvg5m,omitempty"`
	ThresholdPct       float64   `json:"thresholdPct,omitempty"`
	MAWindowPoints     int       `json:"maWindowPoints,omitempty"`
	AnomalySource      string    `json:"anomalySource,omitempty"`
	AnomalyCoveragePct float64   `json:"anomalyCoveragePct,omitempty"`
	Reason             string    `json:"reason,omitempty"`
}

type selectionFile struct {
	ActiveProfile string `json:"activeProfile"`
}

type Service struct {
	rootDir  string
	resolver CredentialResolver
	emit     func(string, any)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu            sync.RWMutex
	state         State
	engineProfile string
	engineDirty   bool
	paused        bool
	trigger       chan struct{}
	cycleCancel   context.CancelFunc
	collectMu     sync.Mutex
	inventoryMu   sync.RWMutex
	inventory     InventoryState
	logFile       *os.File
}

func NewService(dataRoot string, resolver CredentialResolver, emit func(string, any)) (*Service, error) {
	if resolver == nil {
		return nil, errors.New("monitoring credential resolver is required")
	}
	root := filepath.Join(dataRoot, "monitoring")
	if err := os.MkdirAll(filepath.Join(root, "profiles"), 0o700); err != nil {
		return nil, fmt.Errorf("create monitoring data directory: %w", err)
	}
	logsDir := filepath.Join(dataRoot, "logs")
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create monitoring log directory: %w", err)
	}
	logFile, err := os.OpenFile(filepath.Join(logsDir, "monitoring.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open monitoring log: %w", err)
	}
	log.SetOutput(io.MultiWriter(os.Stderr, logFile))
	s := &Service{
		rootDir: root, resolver: resolver, emit: emit, trigger: make(chan struct{}, 1),
		state: State{Status: "initializing", Settings: defaultSettings()}, engineDirty: true,
		inventory: InventoryState{Status: "idle", Message: "Open Inventory to retrieve PCE objects"}, logFile: logFile,
	}
	selected, _ := s.loadSelection()
	if strings.TrimSpace(selected) == "" {
		selected, _ = resolver.DefaultPCEProfile()
	}
	s.state.ActiveProfile = strings.TrimSpace(selected)
	return s, nil
}

func (s *Service) Start(parent context.Context) {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return
	}
	s.ctx, s.cancel = context.WithCancel(parent)
	s.mu.Unlock()
	s.wg.Add(1)
	go s.loop()
}

func (s *Service) Shutdown() {
	s.mu.Lock()
	if s.cycleCancel != nil {
		s.cycleCancel()
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.wg.Wait()
	s.collectMu.Lock()
	closeEngine()
	s.collectMu.Unlock()
	if s.logFile != nil {
		log.SetOutput(os.Stderr)
		_ = s.logFile.Close()
		s.logFile = nil
	}
}

func (s *Service) State() State {
	s.mu.RLock()
	state := s.state
	s.mu.RUnlock()
	statsMutex.RLock()
	state.Stats = currentStats
	statsMutex.RUnlock()
	reconcileStatusMu.Lock()
	state.Blocked = reconcileStatusFromBlocked(reconcileStatus)
	state.Tampering = reconcileStatusFromTampering(tamperingReconcileState)
	reconcileStatusMu.Unlock()
	return state
}

func (s *Service) SetProfile(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("select a PCE profile")
	}
	if _, err := s.resolver.ResolvePCECredentials(name); err != nil {
		return err
	}
	if err := s.saveSelection(name); err != nil {
		return err
	}
	s.mu.Lock()
	if s.cycleCancel != nil {
		s.cycleCancel()
	}
	s.state.ActiveProfile = name
	s.state.Status = "switching"
	s.state.Message = "Loading isolated monitoring history"
	s.state.LastRun = nil
	s.state.NextRun = nil
	s.state.Refreshing = false
	s.engineDirty = true
	s.mu.Unlock()
	s.clearInventory(name)
	s.emitState("monitoring:status")
	s.signal()
	return nil
}

func (s *Service) Refresh() {
	s.signal()
}

func (s *Service) InvalidateProfile(name string) {
	s.mu.Lock()
	if !strings.EqualFold(strings.TrimSpace(name), s.state.ActiveProfile) {
		s.mu.Unlock()
		return
	}
	if s.cycleCancel != nil {
		s.cycleCancel()
	}
	s.engineDirty = true
	s.state.Status = "switching"
	s.state.Message = "Reloading updated profile credentials"
	s.state.Refreshing = false
	s.mu.Unlock()
	s.clearInventory(name)
	s.signal()
}

func (s *Service) SaveSettings(update SettingsUpdate) error {
	s.mu.RLock()
	profile := s.state.ActiveProfile
	s.mu.RUnlock()
	if profile == "" {
		return errors.New("select a monitoring PCE profile first")
	}
	settings, err := normalizeSettings(update.Settings)
	if err != nil {
		return err
	}
	secrets, err := s.resolver.LoadMonitoringSecrets(profile)
	if err != nil {
		return err
	}
	if update.ClearWebhookURL {
		secrets.WebhookURL = ""
	} else if strings.TrimSpace(update.WebhookURL) != "" {
		secrets.WebhookURL = strings.TrimSpace(update.WebhookURL)
	}
	if update.ClearDailySummaryWebhookURL {
		secrets.DailySummaryWebhookURL = ""
	} else if strings.TrimSpace(update.DailySummaryWebhookURL) != "" {
		secrets.DailySummaryWebhookURL = strings.TrimSpace(update.DailySummaryWebhookURL)
	}
	if err := validateWebhookURL(secrets.WebhookURL); err != nil {
		return fmt.Errorf("anomaly webhook: %w", err)
	}
	if err := validateWebhookURL(secrets.DailySummaryWebhookURL); err != nil {
		return fmt.Errorf("daily summary webhook: %w", err)
	}
	if err := s.resolver.SaveMonitoringSecrets(profile, secrets); err != nil {
		return err
	}
	settings.WebhookURLSet = secrets.WebhookURL != ""
	settings.DailySummaryWebhookURLSet = secrets.DailySummaryWebhookURL != ""
	if err := s.saveProfileSettings(profile, settings); err != nil {
		return err
	}
	s.mu.Lock()
	s.state.Settings = settings
	s.engineDirty = true
	s.mu.Unlock()
	s.signal()
	s.emitState("monitoring:status")
	return nil
}

func (s *Service) PauseForWorkloader(targets []string, paused bool) {
	s.mu.Lock()
	active := s.state.ActiveProfile
	if !matchesProfile(targets, active, s.resolver) {
		s.mu.Unlock()
		return
	}
	s.paused = paused
	if paused {
		if s.cycleCancel != nil {
			s.cycleCancel()
		}
		s.state.Status = "paused"
		s.state.PausedReason = "Workloader job has API priority"
		s.state.Refreshing = false
	} else {
		s.state.Status = "idle"
		s.state.PausedReason = ""
	}
	s.mu.Unlock()
	s.emitState("monitoring:status")
	if !paused {
		s.signal()
	}
}

func (s *Service) Drilldown(request DrilldownRequest) (DrilldownResponse, error) {
	metric := strings.TrimSpace(request.Metric)
	if metric == "" {
		return DrilldownResponse{}, errors.New("metric is required")
	}
	statsMutex.RLock()
	stats := currentStats
	statsMutex.RUnlock()
	title, items, trend := drilldownData(metric, strings.TrimSpace(request.Target), stats)
	response := DrilldownResponse{Metric: metric, Target: request.Target, Title: title, Count: len(items), Items: items, Trend: trend, Trend24h: trend}
	switch metric {
	case "ven_warning", "ven_error", "ven_suspended":
		kind := strings.TrimPrefix(metric, "ven_")
		response.TrendDaily = venDailyTrendSeries(kind, configuredHistoryDays())
	case "tampering":
		response.TrendDaily = tamperingDailyTrendSeries(configuredHistoryDays())
	case "blocked_target":
		response.Trend24h = blockedTrendSeries(request.Target)
		response.TrendDaily = blockedDailyTrendSeries(request.Target, configuredHistoryDays())
		response.TrendDaily5mCaptured = blockedDaily5mCapturedTrendSeries(request.Target, configuredHistoryDays())
		response.BlockedPorts24h = blockedPort24hAggregate(request.Target)
		response.BlockedPortsDaily = blockedPortDailySeries(request.Target, configuredHistoryDays())
		response.BlockedHosts24h = blockedHost24hAggregate(request.Target)
		response.BlockedHostsDaily = blockedHostDailySeries(request.Target, configuredHistoryDays())
		response.BlockedPortDailyEnabled = configuredBlockedPortDailyEnabled()
		response.BlockedHostMetrics = configuredBlockedHostMetricsEnabled()
		response.BlockedHostRetention = configuredBlockedHostRetentionMode()
	default:
		if isEnforcementMetric(metric) {
			response.TrendDaily = modeDailyTrendSeries(enforcementModeFromMetric(metric), configuredHistoryDays())
		}
	}
	return response, nil
}

func (s *Service) Anomalies(days, limit int) []AnomalyEvent {
	if days <= 0 {
		days = 7
	}
	if limit <= 0 || limit > 2000 {
		limit = 200
	}
	cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	anomalyHistoryMu.Lock()
	defer anomalyHistoryMu.Unlock()
	result := make([]AnomalyEvent, 0, limit)
	for i := len(anomalyHistory) - 1; i >= 0 && len(result) < limit; i-- {
		event := anomalyHistory[i]
		if event.Timestamp.Before(cutoff) {
			continue
		}
		result = append(result, AnomalyEvent{
			Timestamp: event.Timestamp, Event: event.Event, State: event.State, Metric: event.Metric,
			TargetName: event.TargetName, TargetKind: event.TargetKind, Latest5m: event.Latest5m,
			MovingAvg5m: event.MovingAvg5m, ThresholdPct: event.AnomalyThresholdPct,
			MAWindowPoints: event.MAWindowPoints, AnomalySource: event.AnomalySource,
			AnomalyCoveragePct: event.AnomalyCoveragePct, Reason: event.Reason,
		})
	}
	return result
}

func (s *Service) RefreshPolicyMetrics() error {
	_, _, err := refreshPolicyMetricsNow()
	if err == nil {
		s.emitState("monitoring:stats")
	}
	return err
}

func (s *Service) StartBlockedReconcile() bool {
	started := startFullBlockedHistoryReconcileAsync("desktop_manual", nil)
	s.emitState("monitoring:reconcile")
	return started
}

func (s *Service) StartTamperingReconcile() bool {
	started := startTamperingHistoryReconcileAsync("desktop_manual", nil)
	s.emitState("monitoring:reconcile")
	return started
}

func (s *Service) TestWebhooks() error {
	payload := map[string]interface{}{
		"product": "Illumio Operations Console", "event": "test", "state": "test",
		"metric": "desktop_test", "target": "desktop", "pce_profile": s.State().ActiveProfile,
		"values": map[string]interface{}{"test": true}, "timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	if configuredWebhookEnabled() {
		if err := sendWebhookEvent(payload); err != nil {
			return err
		}
	}
	if configuredDailySummaryWebhookEnabled() {
		if err := sendDailySummaryWebhookEvent(payload); err != nil {
			return err
		}
	}
	if !configuredWebhookEnabled() && !configuredDailySummaryWebhookEnabled() {
		return errors.New("no enabled webhook with an encrypted URL")
	}
	return nil
}

func (s *Service) ReportCSV() ([]byte, error) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/export/report.csv", nil)
	handleExportReportCSV(recorder, request)
	if recorder.Code >= http.StatusBadRequest {
		return nil, fmt.Errorf("report export failed: %s", strings.TrimSpace(recorder.Body.String()))
	}
	return recorder.Body.Bytes(), nil
}

func (s *Service) DrilldownCSV(request DrilldownRequest) ([]byte, error) {
	query := url.Values{"metric": []string{request.Metric}}
	if request.Target != "" {
		query.Set("target", request.Target)
	}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/export/drilldown.csv?"+query.Encode(), nil)
	handleExportDrilldownCSV(recorder, req)
	if recorder.Code >= http.StatusBadRequest {
		return nil, fmt.Errorf("drilldown export failed: %s", strings.TrimSpace(recorder.Body.String()))
	}
	return recorder.Body.Bytes(), nil
}

func (s *Service) loop() {
	defer s.wg.Done()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-timer.C:
			s.collect()
			timer.Reset(collectionInterval)
		case <-s.trigger:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			s.collect()
			timer.Reset(collectionInterval)
		}
	}
}

func (s *Service) collect() {
	s.collectMu.Lock()
	defer s.collectMu.Unlock()
	s.mu.RLock()
	if s.paused {
		s.mu.RUnlock()
		return
	}
	profile := s.state.ActiveProfile
	dirty := s.engineDirty || s.engineProfile != profile
	s.mu.RUnlock()
	if profile == "" {
		s.setStatus("config_required", "Add or select a vaulted PCE profile", false)
		return
	}
	credentials, err := s.resolver.ResolvePCECredentials(profile)
	if err != nil {
		s.setStatus("config_required", err.Error(), false)
		return
	}
	if dirty {
		if err := s.ensureEngine(profile, credentials); err != nil {
			s.setStatus("error", err.Error(), false)
			return
		}
	}
	cycleCtx, cancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.cycleCancel = cancel
	s.state.Status = "collecting"
	s.state.Message = "Collecting PCE telemetry"
	s.state.Refreshing = true
	s.mu.Unlock()
	setAPIRequestContext(cycleCtx)
	s.emitState("monitoring:status")
	runCollectionCycle()
	wasCancelled := finishCollectionContext(cycleCtx, cancel)
	setAPIRequestContext(s.ctx)
	if wasCancelled && s.ctx.Err() == nil {
		return
	}
	now := time.Now().UTC()
	next := now.Add(collectionInterval)
	statsMutex.RLock()
	stats := currentStats
	statsMutex.RUnlock()
	status, message := collectionHealth(stats)
	s.mu.Lock()
	s.state.Status = status
	s.state.Message = message
	s.state.Refreshing = false
	s.state.LastRun = &now
	s.state.NextRun = &next
	s.cycleCancel = nil
	s.mu.Unlock()
	s.emitState("monitoring:stats")
}

func finishCollectionContext(cycleCtx context.Context, cancel context.CancelFunc) bool {
	wasCancelled := cycleCtx.Err() != nil
	cancel()
	return wasCancelled
}

// ensureEngine loads the selected profile's isolated settings, encrypted
// monitoring secrets, API client, and history. Callers serialize this with
// collectMu because the imported dashboard engine owns package-level state.
func (s *Service) ensureEngine(profile string, credentials Credentials) error {
	settings, err := s.loadProfileSettings(profile)
	if err != nil {
		return err
	}
	secrets, err := s.resolver.LoadMonitoringSecrets(profile)
	if err != nil {
		return fmt.Errorf("load encrypted monitoring settings: %w", err)
	}
	settings.WebhookURLSet = strings.TrimSpace(secrets.WebhookURL) != ""
	settings.DailySummaryWebhookURLSet = strings.TrimSpace(secrets.DailySummaryWebhookURL) != ""
	if err := initializeEngine(credentials, settings, secrets, s.profileDir(profile)); err != nil {
		return err
	}
	s.mu.Lock()
	s.state.Settings = settings
	s.engineProfile = profile
	s.engineDirty = false
	s.mu.Unlock()
	return nil
}

func (s *Service) setStatus(status, message string, refreshing bool) {
	s.mu.Lock()
	s.state.Status = status
	s.state.Message = message
	s.state.Refreshing = refreshing
	s.mu.Unlock()
	s.emitState("monitoring:status")
	if status == "error" && s.emit != nil {
		s.emit("monitoring:error", map[string]string{"profile": s.State().ActiveProfile, "message": message})
	}
}

func (s *Service) emitState(event string) {
	if s.emit != nil {
		s.emit(event, s.State())
	}
}

func (s *Service) signal() {
	select {
	case s.trigger <- struct{}{}:
	default:
	}
}

func (s *Service) profileDir(profile string) string {
	hash := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(profile))))
	return filepath.Join(s.rootDir, "profiles", hex.EncodeToString(hash[:12]))
}

func (s *Service) loadSelection() (string, error) {
	var selection selectionFile
	err := readJSONFile(filepath.Join(s.rootDir, "selection.json"), &selection)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(selection.ActiveProfile), err
}

func (s *Service) saveSelection(profile string) error {
	return writeSettingsJSON(filepath.Join(s.rootDir, "selection.json"), selectionFile{ActiveProfile: profile})
}

func (s *Service) loadProfileSettings(profile string) (Settings, error) {
	settings := defaultSettings()
	path := filepath.Join(s.profileDir(profile), "settings.json")
	content, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Settings{}, fmt.Errorf("load monitoring settings: %w", err)
	}
	migrated := false
	if err == nil {
		if unmarshalErr := json.Unmarshal(content, &settings); unmarshalErr != nil {
			return Settings{}, fmt.Errorf("decode settings.json: %w", unmarshalErr)
		}
		var metadata struct {
			SchemaVersion int `json:"schemaVersion"`
		}
		if unmarshalErr := json.Unmarshal(content, &metadata); unmarshalErr != nil {
			return Settings{}, fmt.Errorf("decode settings schema: %w", unmarshalErr)
		}
		if metadata.SchemaVersion < monitoringSettingsSchemaVersion {
			// v1 stored the upstream opt-in default (false), which made the
			// dashboard report zero policy objects on otherwise healthy PCEs.
			settings.RulesMetricsEnabled = true
			settings.SchemaVersion = monitoringSettingsSchemaVersion
			migrated = true
		}
	}
	settings, err = normalizeSettings(settings)
	if err != nil {
		return Settings{}, err
	}
	if migrated {
		if err := s.saveProfileSettings(profile, settings); err != nil {
			return Settings{}, fmt.Errorf("persist monitoring settings migration: %w", err)
		}
	}
	return settings, nil
}

func (s *Service) saveProfileSettings(profile string, settings Settings) error {
	return writeSettingsJSON(filepath.Join(s.profileDir(profile), "settings.json"), settings)
}

func defaultSettings() Settings {
	return Settings{
		SchemaVersion:  monitoringSettingsSchemaVersion,
		TrafficTargets: []TrafficTarget{{Name: "LG-E-PROD-ENVS", Kind: "auto"}, {Name: "LG-E-NONPROD-ENVS", Kind: "auto"}},
		HistoryDays:    365, APIMaxRPM: 450, BlockedPortDailyEnabled: true,
		BlockedRollingDedupeBackend: "sqlite", BlockedHostRetentionMode: "rolling_24h_plus_daily",
		BlockedMAWindow: 12, DailyMAWindow: 7, BlockedAnomalyPct: 50,
		BlockedAnomalyBaseline: "daily", BlockedAnomalyDays: 7, BlockedAnomalyMinCoveragePct: 70,
		VENMAWindow: 12, VENAnomalyPct: 50, VENAnomalyBaseline: "5m", VENAnomalyDays: 7, VENAnomalyMinCoveragePct: 70,
		TamperingMAWindow: 12, TamperingAnomalyPct: 50, TamperingAnomalyBaseline: "daily", TamperingAnomalyDays: 7,
		TamperingAnomalyMinPct: 70, TamperingDailyAnomalyPct: 50,
		RulesMetricsEnabled: true, WebhookProvider: "generic", DailySummaryWebhookProvider: "generic",
	}
}

func normalizeSettings(settings Settings) (Settings, error) {
	settings.SchemaVersion = monitoringSettingsSchemaVersion
	settings.TrafficTargets = sanitizeTargets(settings.TrafficTargets)
	if len(settings.TrafficTargets) == 0 {
		return Settings{}, errors.New("at least one monitoring traffic target is required")
	}
	settings.SourceExclusions = sanitizeTargets(settings.SourceExclusions)
	settings.HistoryDays = normalizeHistoryDays(settings.HistoryDays)
	settings.APIMaxRPM = normalizeAPIMaxRPM(settings.APIMaxRPM)
	settings.BlockedRollingDedupeBackend = normalizeBlockedRollingDedupeBackend(settings.BlockedRollingDedupeBackend)
	settings.BlockedHostRetentionMode = normalizeBlockedHostRetentionMode(settings.BlockedHostRetentionMode)
	settings.BlockedMAWindow = normalizeMAWindow(settings.BlockedMAWindow, 12)
	settings.DailyMAWindow = normalizeAnomalyBaselineDays(settings.DailyMAWindow, 7)
	settings.BlockedAnomalyPct = normalizeAnomalyPct(settings.BlockedAnomalyPct, 50)
	settings.BlockedAlertMinLatest = normalizeBlockedAlertMinLatest(settings.BlockedAlertMinLatest, 0)
	settings.BlockedAnomalyBaseline = normalizeAnomalyBaselineSource(settings.BlockedAnomalyBaseline)
	settings.BlockedAnomalyDays = normalizeAnomalyBaselineDays(settings.BlockedAnomalyDays, 7)
	settings.BlockedAnomalyMinCoveragePct = normalizeCoveragePct(settings.BlockedAnomalyMinCoveragePct, 70)
	settings.VENMAWindow = normalizeMAWindow(settings.VENMAWindow, settings.BlockedMAWindow)
	settings.VENAnomalyPct = normalizeAnomalyPct(settings.VENAnomalyPct, settings.BlockedAnomalyPct)
	settings.VENAnomalyBaseline = normalizeAnomalyBaselineSource(settings.VENAnomalyBaseline)
	settings.VENAnomalyDays = normalizeAnomalyBaselineDays(settings.VENAnomalyDays, settings.BlockedAnomalyDays)
	settings.VENAnomalyMinCoveragePct = normalizeCoveragePct(settings.VENAnomalyMinCoveragePct, settings.BlockedAnomalyMinCoveragePct)
	settings.TamperingMAWindow = normalizeMAWindow(settings.TamperingMAWindow, settings.BlockedMAWindow)
	settings.TamperingAnomalyPct = normalizeAnomalyPct(settings.TamperingAnomalyPct, settings.BlockedAnomalyPct)
	if strings.TrimSpace(settings.TamperingAnomalyBaseline) == "" {
		settings.TamperingAnomalyBaseline = "daily"
	} else {
		settings.TamperingAnomalyBaseline = normalizeAnomalyBaselineSource(settings.TamperingAnomalyBaseline)
	}
	settings.TamperingAnomalyDays = normalizeAnomalyBaselineDays(settings.TamperingAnomalyDays, settings.BlockedAnomalyDays)
	settings.TamperingAnomalyMinPct = normalizeCoveragePct(settings.TamperingAnomalyMinPct, settings.BlockedAnomalyMinCoveragePct)
	settings.TamperingDailyAnomalyPct = normalizeAnomalyPct(settings.TamperingDailyAnomalyPct, settings.TamperingAnomalyPct)
	settings.Timezone = normalizeTimezone(settings.Timezone)
	settings.WebhookProvider = normalizeWebhookProvider(settings.WebhookProvider)
	settings.DailySummaryWebhookProvider = normalizeWebhookProvider(settings.DailySummaryWebhookProvider)
	return settings, nil
}

func validateWebhookURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return errors.New("URL must be an absolute HTTP or HTTPS URL")
	}
	return nil
}

func buildPCEURL(credentials Credentials) (string, error) {
	raw := strings.TrimSpace(credentials.FQDN)
	if raw == "" {
		return "", errors.New("PCE FQDN is empty")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return "", errors.New("PCE FQDN is invalid")
	}
	if parsed.Port() == "" && credentials.Port > 0 {
		parsed.Host = net.JoinHostPort(parsed.Hostname(), strconv.Itoa(credentials.Port))
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, "/")
	return strings.TrimSuffix(parsed.String(), "/"), nil
}

func newHTTPClients(credentials Credentials) (*http.Client, *http.Client, *http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: credentials.DisableTLS} //nolint:gosec -- explicit profile option
	if strings.TrimSpace(credentials.Proxy) != "" {
		proxyURL, err := url.Parse(credentials.Proxy)
		if err != nil || proxyURL.Host == "" {
			return nil, nil, nil, errors.New("profile proxy URL is invalid")
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{Timeout: 60 * time.Second, Transport: transport},
		&http.Client{Timeout: 60 * time.Second, Transport: transport.Clone()},
		&http.Client{Timeout: tamperingBaselineHTTPTimeout, Transport: transport.Clone()}, nil
}

func matchesProfile(targets []string, active string, resolver CredentialResolver) bool {
	if active == "" {
		return false
	}
	if len(targets) == 0 {
		defaultProfile, _ := resolver.DefaultPCEProfile()
		return strings.EqualFold(defaultProfile, active)
	}
	for _, target := range targets {
		if strings.EqualFold(strings.TrimSpace(target), active) {
			return true
		}
	}
	return false
}

func collectionHealth(stats DashboardStats) (string, string) {
	successes := 0
	for _, status := range []FetchStatus{stats.VENStatus.Status, stats.Workloads.Status, stats.Tampering.Status, stats.Blocked.Status} {
		if status.Success {
			successes++
		}
	}
	switch {
	case successes == 4 && !stats.Blocked.Partial:
		return "ready", "All monitoring pipelines online"
	case successes > 0:
		return "partial", "Collection completed with degraded pipelines"
	default:
		return "error", "Collection failed; review pipeline details"
	}
}

func readJSONFile(path string, target any) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(content, target); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func writeSettingsJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	content = append(content, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func reconcileStatusFromBlocked(status blockedHistoryReconcileStatus) ReconcileStatus {
	return ReconcileStatus{
		Running: status.Running, TriggerReason: status.LastTriggerReason,
		StartedAt: timePointer(status.LastStartedAt), FinishedAt: timePointer(status.LastFinishedAt),
		Days: status.LastDays, Updated: status.LastUpdated, Failed: status.LastFailed,
		Message: status.LastMessage, StartupSkipped: status.StartupSkipped, StartupSkipReason: status.StartupSkipReason,
	}
}

func reconcileStatusFromTampering(status tamperingHistoryReconcileStatus) ReconcileStatus {
	return ReconcileStatus{
		Running: status.Running, TriggerReason: status.LastTriggerReason,
		StartedAt: timePointer(status.LastStartedAt), FinishedAt: timePointer(status.LastFinishedAt),
		Days: status.LastDays, Updated: status.LastUpdated, Failed: status.LastFailed,
		Message: status.LastMessage, StartupSkipped: status.StartupSkipped, StartupSkipReason: status.StartupSkipReason,
	}
}

func timePointer(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	copy := value
	return &copy
}
