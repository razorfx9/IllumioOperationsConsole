import type { AppSettings, AppState, CommandDescriptor, JobStatus, MonitoringDrilldownRequest, MonitoringInventory, MonitoringSettings, MonitoringState, RunRequest } from './types'

const commands: CommandDescriptor[] = [
  {
    name: 'wkld-import', use: 'wkld-import [csv-file]', title: 'Workload Import', category: 'Workload Management', mutating: true,
    short: 'Create or update workloads from a CSV definition.',
    long: 'Validates a workload CSV, shows the planned changes, and optionally applies them after confirmation.',
    fields: [
      { name: 'arg-0', label: 'Workload CSV', description: 'CSV file containing workload records.', type: 'file', required: true, position: 0 },
      { name: 'match-column', label: 'Match Column', description: 'Column used to match existing workloads.', type: 'string', default: 'hostname' },
      { name: 'allow-enforcement-changes', label: 'Allow Enforcement Changes', description: 'Permit enforcement mode changes from the import.', type: 'boolean', default: false },
      { name: 'batch-size', label: 'Batch Size', description: 'Maximum items processed per API batch.', type: 'number', default: 500, advanced: true },
    ],
  },
  {
    name: 'label-export', use: 'label-export', title: 'Label Export', category: 'Labels', mutating: false,
    short: 'Export labels and label groups to CSV.',
    fields: [
      { name: 'out', label: 'Output Format', description: 'Select the generated output format.', type: 'string', default: 'csv', choices: ['csv', 'json', 'both'] },
      { name: 'label-types', label: 'Label Types', description: 'Comma-separated label types to include.', type: 'string-list', default: [] },
    ],
  },
  {
    name: 'aws-ven-export', use: 'aws-ven-export', title: 'AWS VEN Export', category: 'Cloud', mutating: false, prerequisite: 'aws',
    short: 'Compare AWS compute inventory with managed VENs.',
    fields: [{ name: 'region', label: 'AWS Regions', description: 'Regions to scan.', type: 'string-list', default: [] }],
  },
  {
    name: 'pce-add', use: 'pce-add', title: 'Add PCE', category: 'PCE Management', mutating: true,
    short: 'Add and validate a PCE connection profile.',
    fields: [
      { name: 'name', label: 'Profile Name', description: 'Portable profile identifier.', type: 'string', required: true },
      { name: 'fqdn', label: 'PCE FQDN', description: 'DNS name of the Policy Compute Engine.', type: 'string', required: true },
      { name: 'api-user', label: 'API User', description: 'API authentication username.', type: 'string' },
      { name: 'api-secret', label: 'API Secret', description: 'Stored in the encrypted vault.', type: 'secret', sensitive: true },
    ],
  },
]

let settings: AppSettings = { reducedEffects: false, favorites: ['label-export'], recentCommands: ['wkld-import'], activeModule: 'workloader' }
let jobs: JobStatus[] = []

const monitoringSettings: MonitoringSettings = {
  trafficTargets: [{ name: 'LG-E-PROD-ENVS', kind: 'auto' }, { name: 'LG-E-NONPROD-ENVS', kind: 'auto' }], sourceExclusions: [],
  historyDays: 365, apiMaxRPM: 450, blockedPortDailyEnabled: true, blockedRollingDedupeBackend: 'sqlite',
  blockedHostMetricsEnabled: true, blockedHostRetentionMode: 'rolling_24h_plus_daily', rulesMetricsEnabled: true, diagnosticsEnabled: false,
  blockedMAWindow: 12, dailyMAWindow: 7, blockedAnomalyPct: 50, blockedAlertMinLatest: 0, blockedAnomalyBaseline: 'daily', blockedAnomalyDays: 7,
  blockedAnomalyMinCoveragePct: 70, venMAWindow: 12, venAnomalyPct: 50, venAnomalyBaseline: '5m', venAnomalyDays: 7,
  venAnomalyMinCoveragePct: 70, tamperingMAWindow: 12, tamperingAnomalyPct: 50, tamperingAnomalyBaseline: 'daily', tamperingAnomalyDays: 7,
  tamperingAnomalyMinCoveragePct: 70, tamperingDailyAnomalyPct: 50, timezone: '', webhookEnabled: false, webhookProvider: 'generic', webhookUrlSet: false,
  webhookSlackChannel: '', webhookSlackUsername: '', webhookSlackIconEmoji: '', webhookTeamsTitlePrefix: '', dailySummaryWebhookEnabled: false,
  dailySummaryWebhookProvider: 'generic', dailySummaryWebhookUrlSet: false, dailySummarySlackChannel: '', dailySummarySlackUsername: '',
  dailySummarySlackIconEmoji: '', dailySummaryTeamsTitlePrefix: '',
}

let monitoringState: MonitoringState = {
  activeProfile: 'production', status: 'ready', message: 'All monitoring pipelines online', refreshing: false,
  lastRun: new Date().toISOString(), nextRun: new Date(Date.now() + 300000).toISOString(), settings: monitoringSettings,
  blockedReconcile: { running: false }, tamperingReconcile: { running: false },
  stats: {
    ven_status: { warning: ['web-02'], error: [], suspended: [], status: { success: true } },
    workloads: { total: 428, unmanaged: 17, enforcement_modes: { full: 301, selective: 72, visibility_only: 38, idle: 17 }, status: { success: true } },
    tampering: { count: 2, workloads: ['db-07', 'api-03'], status: { success: true } },
    rules: { enabled: true, rulesets: 84, rules: 1386, status: { success: true } },
    blocked: { prod: 1264, nonprod: 349, partial: false, status: { success: true }, targets: [
      { name: 'LG-E-PROD-ENVS', kind: 'auto', count: 1264, latest_5m: 43, moving_avg_5m: 31, warmup: false, anomalous: true, status: { success: true } },
      { name: 'LG-E-NONPROD-ENVS', kind: 'auto', count: 349, latest_5m: 8, moving_avg_5m: 11, warmup: false, anomalous: false, status: { success: true } },
    ] },
    collection: { mode: 'incremental_5m', window_start: new Date(Date.now() - 300000).toISOString(), window_end: new Date().toISOString(), warmup: false },
    timestamp: new Date().toISOString(),
  },
}

const monitoringInventory: MonitoringInventory = {
  profile: 'production', policyVersion: 'active', status: 'ready', message: 'Inventory loaded', lastUpdated: new Date().toISOString(),
  workloads: [
    { href: '/orgs/1/workloads/1', name: 'payments-api-01', hostname: 'payments-api-01.example.net', labels: [{ href: '/orgs/1/labels/1', key: 'app', value: 'Payments' }, { href: '/orgs/1/labels/2', key: 'env', value: 'Production' }], ipAddresses: ['10.24.8.16'], os: 'Microsoft Windows Server 2022', managed: true, lifecycleAt: '2025-11-18T14:06:00Z', lifecycleKind: 'paired', rulesetCount: 7, rulesetNames: ['Payments Core', 'Production Baseline'] },
    { href: '/orgs/1/workloads/2', name: 'legacy-db-record', hostname: 'legacy-db-01', labels: [{ href: '/orgs/1/labels/3', key: 'app', value: 'Legacy DB' }], ipAddresses: ['10.24.9.21', '10.24.9.22'], os: 'Linux', managed: false, lifecycleAt: '2026-01-04T09:32:00Z', lifecycleKind: 'created', rulesetCount: 2, rulesetNames: ['Database Access'] },
  ],
  categories: [
    { key: 'labels', name: 'Labels', count: 36, status: { success: true }, items: [{ href: '/orgs/1/labels/1', name: 'Payments', type: 'Labels', details: { key: 'app', value: 'Payments' } }] },
    { key: 'label_groups', name: 'Label Groups', count: 8, status: { success: true }, items: [{ href: '/orgs/1/sec_policy/active/label_groups/1', name: 'Production Apps', type: 'Label Groups' }] },
    { key: 'services', name: 'Services', count: 42, status: { success: true }, items: [{ href: '/orgs/1/sec_policy/active/services/1', name: 'HTTPS', type: 'Services' }] },
    { key: 'ip_lists', name: 'IP Lists', count: 11, status: { success: true }, items: [] },
    { key: 'rule_sets', name: 'Rule Sets', count: 84, status: { success: true }, items: [{ href: '/orgs/1/sec_policy/active/rule_sets/1', name: 'Payments Core', type: 'Rule Sets' }] },
  ],
}

const state = (): AppState => ({
  version: '1.0.0',
	paths: { rootDir: 'D:\\Portable\\Illumio Operations Console', dataDir: 'D:\\Portable\\Illumio Operations Console\\data', configFile: 'data\\config\\pce.yaml', runsDir: 'data\\runs' },
  pces: [
    { name: 'production', fqdn: 'pce.example.net', port: 8443, org: 1, user: 'api_amber', disableTLS: false, isDefault: true, hasSecret: true },
    { name: 'development', fqdn: 'pce-dev.example.net', port: 8443, org: 1, user: 'api_amber_dev', disableTLS: false, isDefault: false, hasSecret: true },
  ],
  tenants: [], settings, prerequisites: {
    aws: { name: 'aws', available: false, message: 'AWS CLI was not found. Install and authenticate aws.exe to enable this command.' },
  },
})

export const mockBackend = {
  GetCatalog: async () => commands,
  GetState: async () => state(),
  GetJobs: async () => jobs,
  SaveSettings: async (next: AppSettings) => { settings = next },
  RunCommand: async (request: RunRequest) => {
    const status: JobStatus = { id: crypto.randomUUID(), command: request.command, state: 'completed', runDir: `data\\runs\\preview-${request.command}`, targets: request.pces, exitCode: 0, artifacts: [] }
    jobs = [status, ...jobs]
    return status
  },
  CancelJob: async () => undefined,
  ChooseFile: async () => 'D:\\Imports\\workloads.csv',
  ChooseConfigFile: async () => '',
  ImportConfig: async () => undefined,
  SavePCEProfile: async () => undefined,
  SaveTenantProfile: async () => undefined,
  RemoveProfile: async () => undefined,
  OpenFolder: async () => undefined,
  GetMonitoringState: async () => monitoringState,
  SetMonitoringProfile: async (name: string) => { monitoringState = { ...monitoringState, activeProfile: name, status: 'switching' } },
  SaveMonitoringSettings: async (update: { settings: MonitoringSettings }) => { monitoringState = { ...monitoringState, settings: update.settings } },
  RefreshMonitoring: async () => undefined,
  GetMonitoringInventory: async () => monitoringInventory,
  RefreshMonitoringInventory: async () => monitoringInventory,
  GetMonitoringDrilldown: async (request: MonitoringDrilldownRequest) => ({
    metric: request.metric, target: request.target, title: request.target || request.metric.replaceAll('_', ' '), count: 3,
    items: ['workload-01', 'workload-02', 'workload-03'],
    trend_24h: Array.from({ length: 24 }, (_, index) => ({ timestamp: new Date(Date.now() - (23 - index) * 3600000).toISOString(), value: 12 + index * 2 })),
    trend_daily: Array.from({ length: 14 }, (_, index) => ({ timestamp: new Date(Date.now() - (13 - index) * 86400000).toISOString(), value: 110 + index * 9 })),
    blocked_ports_24h: [{ key: 'tcp/443', count: 189 }, { key: 'tcp/22', count: 81 }],
    blocked_hosts_24h: [{ hostname: 'api-03', inbound: 22, outbound: 41 }],
  }),
  GetMonitoringAnomalies: async () => [{ timestamp: new Date().toISOString(), event: 'opened', state: 'active', metric: 'blocked_target', targetName: 'LG-E-PROD-ENVS', latest5m: 43, movingAvg5m: 31, thresholdPct: 50 }],
  RefreshMonitoringPolicy: async () => undefined,
  StartMonitoringBlockedReconcile: async () => true,
  StartMonitoringTamperingReconcile: async () => true,
  TestMonitoringWebhooks: async () => undefined,
  ExportMonitoringReportCSV: async () => 'D:\\Exports\\monitoring-report.csv',
  ExportMonitoringDrilldownCSV: async () => 'D:\\Exports\\monitoring-detail.csv',
  SaveMonitoringNarrative: async () => 'D:\\Exports\\illumio-executive-summary.txt',
}
