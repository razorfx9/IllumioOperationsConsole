package monitoring

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func initializeEngine(credentials Credentials, settings Settings, secrets SecretSettings, profileDir string) error {
	baseURL, err := buildPCEURL(credentials)
	if err != nil {
		return err
	}
	if strings.TrimSpace(credentials.APIUser) == "" || strings.TrimSpace(credentials.APISecret) == "" {
		return errors.New("selected PCE profile does not have a vaulted API user and secret")
	}
	if credentials.Org <= 0 {
		return errors.New("selected PCE profile has an invalid organization")
	}
	clients, tamperClient, baselineClient, err := newHTTPClients(credentials)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return err
	}
	closeEngine()
	resetEngineState()
	portDaily := settings.BlockedPortDailyEnabled
	hostMetrics := settings.BlockedHostMetricsEnabled
	rulesMetrics := settings.RulesMetricsEnabled
	configMutex.Lock()
	config = Config{
		ProfileName: credentials.ProfileName, PCEURL: baseURL, APIKey: credentials.APIUser, APISecret: credentials.APISecret,
		OrgID: strconvItoa(credentials.Org), Timezone: settings.Timezone, DataDir: profileDir,
		TrafficTargets: settings.TrafficTargets, SourceExclusions: settings.SourceExclusions,
		HistoryDays: settings.HistoryDays, APIMaxRPM: settings.APIMaxRPM,
		BlockedPortDailyEnabled: &portDaily, BlockedPortStoreBackend: "sqlite",
		BlockedRollingDedupeBackend: settings.BlockedRollingDedupeBackend,
		BlockedHostMetricsEnabled:   &hostMetrics, BlockedHostRetentionMode: settings.BlockedHostRetentionMode,
		RulesMetricsEnabled: &rulesMetrics, DiagnosticsEnabled: settings.DiagnosticsEnabled,
		BlockedMAWindow: settings.BlockedMAWindow, DailyMAWindow: settings.DailyMAWindow,
		BlockedAnomalyPct: settings.BlockedAnomalyPct, BlockedAlertMinLatest: settings.BlockedAlertMinLatest,
		BlockedAnomalyBaseline: settings.BlockedAnomalyBaseline, BlockedAnomalyDays: settings.BlockedAnomalyDays,
		BlockedAnomalyMinPct: settings.BlockedAnomalyMinCoveragePct,
		VENMAWindow:          settings.VENMAWindow, VENAnomalyPct: settings.VENAnomalyPct,
		VENAnomalyBaseline: settings.VENAnomalyBaseline, VENAnomalyDays: settings.VENAnomalyDays,
		VENAnomalyMinPct:  settings.VENAnomalyMinCoveragePct,
		TamperingMAWindow: settings.TamperingMAWindow, TamperingAnomalyPct: settings.TamperingAnomalyPct,
		TamperingAnomalyBaseline: settings.TamperingAnomalyBaseline, TamperingAnomalyDays: settings.TamperingAnomalyDays,
		TamperingAnomalyMinPct:   settings.TamperingAnomalyMinPct,
		TamperingDailyAnomalyPct: settings.TamperingDailyAnomalyPct,
		WebhookEnabled:           settings.WebhookEnabled, WebhookProvider: settings.WebhookProvider,
		WebhookURL: secrets.WebhookURL, WebhookSlackChannel: settings.WebhookSlackChannel,
		WebhookSlackUsername: settings.WebhookSlackUsername, WebhookSlackIconEmoji: settings.WebhookSlackIconEmoji,
		WebhookTeamsTitlePrefix:      settings.WebhookTeamsTitlePrefix,
		DailySummaryWebhookEnabled:   settings.DailySummaryWebhookEnabled,
		DailySummaryWebhookProvider:  settings.DailySummaryWebhookProvider,
		DailySummaryWebhookURL:       secrets.DailySummaryWebhookURL,
		DailySummarySlackChannel:     settings.DailySummarySlackChannel,
		DailySummarySlackUsername:    settings.DailySummarySlackUsername,
		DailySummarySlackIconEmoji:   settings.DailySummarySlackIconEmoji,
		DailySummaryTeamsTitlePrefix: settings.DailySummaryTeamsTitlePrefix,
	}
	configModTime = timeZero
	configMutex.Unlock()
	dataDir = filepath.Clean(profileDir)
	httpClient = clients
	tamperingHTTPClient = tamperClient
	tamperingBaselineHTTPClient = baselineClient
	apiRateLimiter.applyConfig(settings.APIMaxRPM)
	initBlockedPortStore()
	loadBlockedHistory()
	loadBlockedHistory5mCaptured()
	loadBlockedPortHistory()
	loadBlockedHostHistory()
	loadVENHistory()
	loadPolicyRulesetHistory()
	loadRollingState()
	loadAlertState()
	loadAnomalyHistory()
	startupHostReseedPending.Store(configuredBlockedHostMetricsEnabled())
	initPendingStats()
	return nil
}

func closeEngine() {
	if metricsDB != nil {
		_ = metricsDB.Close()
		metricsDB = nil
	}
}

func resetEngineState() {
	rollingMu.Lock()
	rollingCache = rollingState{}
	rollingMu.Unlock()
	historyMu.Lock()
	blockedDaily = map[string]map[string]int{}
	blockedDaily5mCaptured = map[string]map[string]int{}
	blockedPortsDaily = map[string]map[string]map[string]int{}
	blockedHostsDaily = map[string]map[string]map[string]hostTrafficCount{}
	policyRulesetDaily = map[string]map[string]int{}
	historyMu.Unlock()
	venHistoryMu.Lock()
	venDaily = map[string]venDailySnapshot{}
	venHistoryMu.Unlock()
	alertMu.Lock()
	alertState = persistedAlertState{SchemaVersion: 1, Targets: map[string]alertTargetState{}, Metrics: map[string]alertTargetState{}}
	alertMu.Unlock()
	anomalyHistoryMu.Lock()
	anomalyHistory = nil
	anomalyHistoryMu.Unlock()
	reconcileMu.Lock()
	reconcileDayKey = ""
	reconcileDoneByT = map[string]bool{}
	reconcileSummarySentByD = map[string]bool{}
	reconcileMu.Unlock()
	fullReconcileInProgress.Store(false)
	tamperingReconcileBusy.Store(false)
	reconcileStatusMu.Lock()
	reconcileStatus = blockedHistoryReconcileStatus{}
	tamperingReconcileState = tamperingHistoryReconcileStatus{}
	reconcileStatusMu.Unlock()
	isRefreshing.Store(false)
}

func strconvItoa(value int) string {
	if value <= 0 {
		return "1"
	}
	return fmt.Sprintf("%d", value)
}

var timeZero = time.Time{}
