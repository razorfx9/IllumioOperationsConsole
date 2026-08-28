import type {
  AppSettings, AppState, CommandDescriptor, JobStatus, MonitoringAnomaly, MonitoringDrilldown,
  MonitoringDrilldownRequest, MonitoringInventory, MonitoringSettingsUpdate, MonitoringState, RunRequest,
} from './types'
import { mockBackend } from './mock'

const app = () => window.go?.gui?.App ?? mockBackend

export const api = {
  getCatalog: (): Promise<CommandDescriptor[]> => app().GetCatalog(),
  getState: (): Promise<AppState> => app().GetState(),
  getJobs: (): Promise<JobStatus[]> => app().GetJobs(),
  saveSettings: (settings: AppSettings): Promise<void> => app().SaveSettings(settings),
  runCommand: (request: RunRequest): Promise<JobStatus> => app().RunCommand(request),
  cancelJob: (id: string): Promise<void> => app().CancelJob(id),
  chooseFile: (title: string, pattern: string): Promise<string> => app().ChooseFile(title, pattern),
  chooseConfigFile: (): Promise<string> => app().ChooseConfigFile(),
  importConfig: (path: string): Promise<void> => app().ImportConfig(path),
  savePCE: (request: unknown): Promise<void> => app().SavePCEProfile(request),
  saveTenant: (request: unknown): Promise<void> => app().SaveTenantProfile(request),
  removeProfile: (name: string): Promise<void> => app().RemoveProfile(name),
  openFolder: (path: string): Promise<void> => app().OpenFolder(path),
  getMonitoringState: (): Promise<MonitoringState> => app().GetMonitoringState(),
  setMonitoringProfile: (name: string): Promise<void> => app().SetMonitoringProfile(name),
  saveMonitoringSettings: (update: MonitoringSettingsUpdate): Promise<void> => app().SaveMonitoringSettings(update),
  refreshMonitoring: (): Promise<void> => app().RefreshMonitoring(),
  getMonitoringInventory: (): Promise<MonitoringInventory> => app().GetMonitoringInventory(),
  refreshMonitoringInventory: (policyVersion: string): Promise<MonitoringInventory> => app().RefreshMonitoringInventory(policyVersion),
  getMonitoringDrilldown: (request: MonitoringDrilldownRequest): Promise<MonitoringDrilldown> => app().GetMonitoringDrilldown(request),
  getMonitoringAnomalies: (days: number, limit: number): Promise<MonitoringAnomaly[]> => app().GetMonitoringAnomalies(days, limit),
  refreshMonitoringPolicy: (): Promise<void> => app().RefreshMonitoringPolicy(),
  startMonitoringBlockedReconcile: (): Promise<boolean> => app().StartMonitoringBlockedReconcile(),
  startMonitoringTamperingReconcile: (): Promise<boolean> => app().StartMonitoringTamperingReconcile(),
  testMonitoringWebhooks: (): Promise<void> => app().TestMonitoringWebhooks(),
  exportMonitoringReportCSV: (): Promise<string> => app().ExportMonitoringReportCSV(),
  exportMonitoringDrilldownCSV: (request: MonitoringDrilldownRequest): Promise<string> => app().ExportMonitoringDrilldownCSV(request),
  saveMonitoringNarrative: (content: string): Promise<string> => app().SaveMonitoringNarrative(content),
}
