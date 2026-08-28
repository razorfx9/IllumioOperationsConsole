import type {
  AppSettings, AppState, CommandDescriptor, JobStatus, MonitoringAnomaly, MonitoringDrilldown,
  MonitoringDrilldownRequest, MonitoringInventory, MonitoringSettingsUpdate, MonitoringState, RunRequest,
} from './types'

declare global {
  interface Window {
    go?: {
      gui: {
        App: {
          GetCatalog(): Promise<CommandDescriptor[]>
          GetState(): Promise<AppState>
          GetJobs(): Promise<JobStatus[]>
          SaveSettings(settings: AppSettings): Promise<void>
          RunCommand(request: RunRequest): Promise<JobStatus>
          CancelJob(id: string): Promise<void>
          ChooseFile(title: string, pattern: string): Promise<string>
          ChooseConfigFile(): Promise<string>
          ImportConfig(path: string): Promise<void>
          SavePCEProfile(request: unknown): Promise<void>
          SaveTenantProfile(request: unknown): Promise<void>
          RemoveProfile(name: string): Promise<void>
          OpenFolder(path: string): Promise<void>
          GetMonitoringState(): Promise<MonitoringState>
          SetMonitoringProfile(name: string): Promise<void>
          SaveMonitoringSettings(update: MonitoringSettingsUpdate): Promise<void>
          RefreshMonitoring(): Promise<void>
          GetMonitoringInventory(): Promise<MonitoringInventory>
          RefreshMonitoringInventory(policyVersion: string): Promise<MonitoringInventory>
          GetMonitoringDrilldown(request: MonitoringDrilldownRequest): Promise<MonitoringDrilldown>
          GetMonitoringAnomalies(days: number, limit: number): Promise<MonitoringAnomaly[]>
          RefreshMonitoringPolicy(): Promise<void>
          StartMonitoringBlockedReconcile(): Promise<boolean>
          StartMonitoringTamperingReconcile(): Promise<boolean>
          TestMonitoringWebhooks(): Promise<void>
          ExportMonitoringReportCSV(): Promise<string>
          ExportMonitoringDrilldownCSV(request: MonitoringDrilldownRequest): Promise<string>
          SaveMonitoringNarrative(content: string): Promise<string>
        }
      }
    }
    runtime?: {
      EventsOn(name: string, callback: (payload: unknown) => void): () => void
    }
  }
}

export {}
