export interface FieldDescriptor {
  name: string
  shorthand?: string
  label: string
  description?: string
  type: 'string' | 'boolean' | 'number' | 'string-list' | 'secret' | 'file'
  default?: unknown
  required?: boolean
  advanced?: boolean
  sensitive?: boolean
  hidden?: boolean
  choices?: string[]
  placeholder?: string
  position?: number
}

export interface CommandDescriptor {
  name: string
  use: string
  title: string
  short: string
  long?: string
  category: string
  fields: FieldDescriptor[]
  mutating: boolean
  deprecated?: boolean
  hidden?: boolean
  prerequisite?: string
  targetMode?: string
}

export interface PCEProfile {
  name: string
  fqdn: string
  port: number
  org: number
  user?: string
  proxy?: string
  disableTLS: boolean
  isDefault: boolean
  hasSecret: boolean
}

export interface TenantProfile {
  name: string
  tenantId: string
  clientId?: string
  hasSecret: boolean
}

export interface Prerequisite {
  name: string
  available: boolean
  path?: string
  message: string
}

export interface AppSettings {
  reducedEffects: boolean
  favorites: string[]
  recentCommands: string[]
  activeModule?: 'workloader' | 'monitoring'
}

export interface PortablePaths {
  rootDir: string
  dataDir: string
  configFile: string
  runsDir: string
}

export interface AppState {
  version: string
  paths: PortablePaths
  pces: PCEProfile[]
  tenants: TenantProfile[]
  settings: AppSettings
  prerequisites: Record<string, Prerequisite>
  activeJob?: JobStatus
}

export interface Artifact {
  name: string
  path: string
  size: number
}

export interface JobStatus {
  id: string
  command: string
  state: 'queued' | 'running' | 'completed' | 'failed' | 'cancelled'
  runDir: string
  targets?: string[]
  startedAt?: string
  completedAt?: string
  exitCode: number
  error?: string
  artifacts?: Artifact[]
}

export interface JobEvent {
  jobId: string
  stream: 'stdout' | 'stderr' | 'system'
  message: string
}

export interface RunRequest {
  command: string
  arguments: string[]
  flags: Record<string, unknown>
  secretFlags: Record<string, string>
  pces: string[]
  apply: boolean
  confirmed: boolean
}

export interface MonitoringFetchStatus { success: boolean; error?: string }
export interface MonitoringTrafficTarget {
  name: string
  kind: string
  blocked_ma_window?: number
  blocked_anomaly_pct?: number
  blocked_alert_enabled?: boolean
  blocked_alert_min_latest?: number
}
export interface MonitoringBlockedTarget extends MonitoringTrafficTarget {
  count: number
  baseline_24h?: number
  incremental_count?: number
  incremental_minutes?: number
  warmup: boolean
  warning?: string
  latest_5m?: number
  moving_avg_5m?: number
  anomalous: boolean
  anomaly_reason?: string
  anomaly_source?: string
  anomaly_coverage_pct?: number
  status: MonitoringFetchStatus
}
export interface MonitoringStats {
  ven_status: { warning: string[]; error: string[]; suspended: string[]; status: MonitoringFetchStatus }
  workloads: { total: number; unmanaged: number; enforcement_modes: Record<string, number>; mode_members?: Record<string, string[]>; status: MonitoringFetchStatus }
  tampering: { count: number; workloads?: string[]; status: MonitoringFetchStatus }
  rules: { enabled: boolean; rulesets: number; rules: number; status: MonitoringFetchStatus }
  blocked: { prod: number; nonprod: number; targets: MonitoringBlockedTarget[]; partial: boolean; warning?: string; status: MonitoringFetchStatus }
  collection: { mode: string; window_start: string; window_end: string; warmup: boolean }
  timestamp: string
}
export interface MonitoringSettings {
	schemaVersion?: number
  trafficTargets: MonitoringTrafficTarget[]
  sourceExclusions: MonitoringTrafficTarget[]
  historyDays: number
  apiMaxRPM: number
  blockedPortDailyEnabled: boolean
  blockedRollingDedupeBackend: string
  blockedHostMetricsEnabled: boolean
  blockedHostRetentionMode: string
  rulesMetricsEnabled: boolean
  diagnosticsEnabled: boolean
  blockedMAWindow: number
  dailyMAWindow: number
  blockedAnomalyPct: number
  blockedAlertMinLatest: number
  blockedAnomalyBaseline: string
  blockedAnomalyDays: number
  blockedAnomalyMinCoveragePct: number
  venMAWindow: number
  venAnomalyPct: number
  venAnomalyBaseline: string
  venAnomalyDays: number
  venAnomalyMinCoveragePct: number
  tamperingMAWindow: number
  tamperingAnomalyPct: number
  tamperingAnomalyBaseline: string
  tamperingAnomalyDays: number
  tamperingAnomalyMinCoveragePct: number
  tamperingDailyAnomalyPct: number
  timezone: string
  webhookEnabled: boolean
  webhookProvider: string
  webhookUrlSet: boolean
  webhookSlackChannel: string
  webhookSlackUsername: string
  webhookSlackIconEmoji: string
  webhookTeamsTitlePrefix: string
  dailySummaryWebhookEnabled: boolean
  dailySummaryWebhookProvider: string
  dailySummaryWebhookUrlSet: boolean
  dailySummarySlackChannel: string
  dailySummarySlackUsername: string
  dailySummarySlackIconEmoji: string
  dailySummaryTeamsTitlePrefix: string
}
export interface MonitoringReconcileStatus {
  running: boolean; triggerReason?: string; startedAt?: string; finishedAt?: string
  days?: number; updated?: number; failed?: number; message?: string
}
export interface MonitoringState {
  activeProfile: string
  status: string
  message?: string
  pausedReason?: string
  lastRun?: string
  nextRun?: string
  refreshing: boolean
  settings: MonitoringSettings
  stats: MonitoringStats
  blockedReconcile: MonitoringReconcileStatus
  tamperingReconcile: MonitoringReconcileStatus
}
export interface MonitoringDrilldownRequest { metric: string; target?: string }
export interface TrendPoint { timestamp: string; value: number }
export interface MonitoringDrilldown {
  metric: string; target?: string; title: string; count: number; items: string[]
  trend?: TrendPoint[]; trend_24h?: TrendPoint[]; trend_daily?: TrendPoint[]; trend_daily_5m_captured?: TrendPoint[]
  anomalous?: boolean; anomaly_reason?: string; latest_value?: number; moving_avg_value?: number
  blocked_ports_24h?: Array<{ key: string; count: number }>
  blocked_hosts_24h?: Array<{ hostname: string; inbound: number; outbound: number }>
}
export interface MonitoringAnomaly {
  timestamp: string; event: string; state: string; metric: string; targetName?: string
  latest5m?: number; movingAvg5m?: number; thresholdPct?: number; anomalySource?: string; reason?: string
}
export interface MonitoringSettingsUpdate {
  settings: MonitoringSettings
  webhookUrl?: string
  clearWebhookUrl?: boolean
  dailySummaryWebhookUrl?: string
  clearDailySummaryWebhookUrl?: boolean
}

export interface MonitoringInventoryLabel {
  href: string
  key: string
  value: string
}
export interface MonitoringInventoryWorkload {
  href: string
  name: string
  hostname: string
  labels: MonitoringInventoryLabel[]
  ipAddresses: string[]
  os: string
  managed: boolean
  lifecycleAt?: string
  lifecycleKind: 'paired' | 'created'
  rulesetCount: number
  rulesetNames?: string[]
  enforcementMode?: string
}
export interface MonitoringInventoryObject {
  href: string
  name: string
  description?: string
  type: string
  createdAt?: string
  updatedAt?: string
  details?: Record<string, string>
}
export interface MonitoringInventoryCategory {
  key: string
  name: string
  count: number
  status: MonitoringFetchStatus
  items: MonitoringInventoryObject[]
}
export interface MonitoringInventory {
  profile: string
  policyVersion: 'active' | 'draft' | string
  status: string
  message?: string
  lastUpdated?: string
  workloads: MonitoringInventoryWorkload[]
  categories: MonitoringInventoryCategory[]
}
