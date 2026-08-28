import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App, previewRequest } from './App'
import type { AppState, CommandDescriptor, RunRequest } from './types'

vi.mock('react-chartjs-2', () => ({
  Bar: () => <div data-testid="bar-chart" />,
  Doughnut: () => <div data-testid="doughnut-chart" />,
  Line: () => <div data-testid="line-chart" />,
}))

const command: CommandDescriptor = {
  name: 'wkld-import', use: 'wkld-import [csv file to import]', title: 'Wkld Import', short: 'Import workloads', category: 'Import / Export', mutating: true,
  fields: [
    { name: 'arg-0', label: 'CSV file', type: 'file', required: true, position: 0 },
    { name: 'password', label: 'Password', type: 'secret', sensitive: true },
    { name: 'debug', label: 'Debug', type: 'boolean', default: false },
  ],
}

const cloudCommand: CommandDescriptor = {
  name: 'aws-label', use: 'aws-label', title: 'AWS Label', short: 'Apply AWS metadata labels', category: 'Cloud', mutating: true, prerequisite: 'aws', fields: [],
}

const pceAddCommand: CommandDescriptor = {
  name: 'pce-add', use: 'pce-add', title: 'PCE Add', short: 'Add a PCE', category: 'PCE Management', mutating: true,
  fields: [
    { name: 'name', label: 'Name', description: 'Profile name', type: 'string', required: true },
    { name: 'fqdn', label: 'Fqdn', description: 'PCE hostname', type: 'string', required: true },
    { name: 'port', label: 'Port', description: 'PCE port', type: 'string', required: true, default: '8443' },
    { name: 'api-key', label: 'Api Key', description: 'Use an existing API key', type: 'boolean', default: false },
    { name: 'api-user', label: 'Api User', description: 'API username', type: 'string' },
    { name: 'api-secret', label: 'Api Secret', description: 'API secret', type: 'secret', sensitive: true },
    { name: 'org', label: 'Org', description: 'Organization', type: 'string' },
    { name: 'email', label: 'Email', description: 'Login email', type: 'string' },
    { name: 'pwd', label: 'Password', description: 'Login password', type: 'secret', sensitive: true },
    { name: 'no-auth', label: 'No Auth', description: 'Skip authentication', type: 'boolean', default: false },
  ],
}

const state: AppState = {
  version: '12.1.9', paths: { rootDir: 'C:\\Amber', dataDir: 'C:\\Amber\\data', configFile: 'C:\\Amber\\data\\config\\pce.yaml', runsDir: 'C:\\Amber\\data\\runs' },
  pces: [{ name: 'lab', fqdn: 'pce.test', port: 8443, org: 1, disableTLS: false, isDefault: true, hasSecret: true }], tenants: [],
  settings: { reducedEffects: false, favorites: [], recentCommands: [] },
  prerequisites: { aws: { name: 'aws', available: false, message: 'aws CLI is installed but no active authenticated session was detected' } },
}

let backend: Record<string, ReturnType<typeof vi.fn>>

describe('Workloader Terminal', () => {
  afterEach(() => cleanup())

  beforeEach(() => {
    backend = {
      GetCatalog: vi.fn().mockResolvedValue([command, cloudCommand, pceAddCommand]), GetState: vi.fn().mockResolvedValue(state), GetJobs: vi.fn().mockResolvedValue([]),
      SaveSettings: vi.fn().mockResolvedValue(undefined), RunCommand: vi.fn(), CancelJob: vi.fn(), ChooseFile: vi.fn(), ChooseConfigFile: vi.fn(),
	  ImportConfig: vi.fn(), SavePCEProfile: vi.fn(), SaveTenantProfile: vi.fn(), RemoveProfile: vi.fn(), OpenFolder: vi.fn().mockResolvedValue(undefined),
      GetMonitoringState: vi.fn().mockResolvedValue({
        activeProfile: 'lab', status: 'ready', message: 'All monitoring pipelines online', refreshing: false,
        lastRun: '2026-07-26T18:00:00Z', nextRun: '2026-07-26T18:05:00Z',
        settings: {
          trafficTargets: [{ name: 'LG-E-PROD-ENVS', kind: 'auto' }], sourceExclusions: [], historyDays: 365, apiMaxRPM: 450,
          blockedPortDailyEnabled: true, blockedRollingDedupeBackend: 'sqlite', blockedHostMetricsEnabled: true,
          blockedHostRetentionMode: 'rolling_24h_plus_daily', rulesMetricsEnabled: true, diagnosticsEnabled: false,
          blockedMAWindow: 12, dailyMAWindow: 7, blockedAnomalyPct: 50, blockedAlertMinLatest: 0, blockedAnomalyBaseline: 'daily',
          blockedAnomalyDays: 7, blockedAnomalyMinCoveragePct: 70, venMAWindow: 12, venAnomalyPct: 50, venAnomalyBaseline: '5m',
          venAnomalyDays: 7, venAnomalyMinCoveragePct: 70, tamperingMAWindow: 12, tamperingAnomalyPct: 50,
          tamperingAnomalyBaseline: 'daily', tamperingAnomalyDays: 7, tamperingAnomalyMinCoveragePct: 70,
          tamperingDailyAnomalyPct: 50, timezone: '', webhookEnabled: false, webhookProvider: 'generic', webhookUrlSet: false,
          webhookSlackChannel: '', webhookSlackUsername: '', webhookSlackIconEmoji: '', webhookTeamsTitlePrefix: '',
          dailySummaryWebhookEnabled: false, dailySummaryWebhookProvider: 'generic', dailySummaryWebhookUrlSet: false,
          dailySummarySlackChannel: '', dailySummarySlackUsername: '', dailySummarySlackIconEmoji: '', dailySummaryTeamsTitlePrefix: '',
        },
        stats: {
          ven_status: { warning: ['web-01'], error: [], suspended: [], status: { success: true } },
          workloads: { total: 100, unmanaged: 2, enforcement_modes: { full: 80, visibility_only: 18, unmanaged: 2 }, status: { success: true } },
          tampering: { count: 1, workloads: ['db-01'], status: { success: true } },
          rules: { enabled: true, rulesets: 10, rules: 50, status: { success: true } },
          blocked: { prod: 25, nonprod: 0, partial: false, status: { success: true }, targets: [{ name: 'LG-E-PROD-ENVS', kind: 'auto', count: 25, warmup: false, anomalous: false, status: { success: true } }] },
          collection: { mode: 'incremental_5m', window_start: '2026-07-26T17:55:00Z', window_end: '2026-07-26T18:00:00Z', warmup: false }, timestamp: '2026-07-26T18:00:00Z',
        }, blockedReconcile: { running: false }, tamperingReconcile: { running: false },
      }),
      SetMonitoringProfile: vi.fn(), SaveMonitoringSettings: vi.fn(), RefreshMonitoring: vi.fn(), GetMonitoringDrilldown: vi.fn(),
      GetMonitoringInventory: vi.fn().mockResolvedValue({
        profile: 'lab', policyVersion: 'active', status: 'ready', message: 'Inventory loaded', lastUpdated: '2026-07-26T18:00:00Z',
        workloads: [{ href: '/orgs/1/workloads/1', name: 'payments-api', hostname: 'payments-01', labels: [{ href: '/orgs/1/labels/1', key: 'app', value: 'Payments' }], ipAddresses: ['10.20.30.40'], os: 'Windows Server 2022', managed: true, lifecycleAt: '2025-02-03T04:05:06Z', lifecycleKind: 'paired', rulesetCount: 2, rulesetNames: ['Application scope', 'Production group'] }],
        categories: [{ key: 'rule_sets', name: 'Rule Sets', count: 10, status: { success: true }, items: [{ href: '/orgs/1/sec_policy/active/rule_sets/1', name: 'Application scope', type: 'Rule Sets' }] }],
      }),
      RefreshMonitoringInventory: vi.fn(),
      GetMonitoringAnomalies: vi.fn().mockResolvedValue([]), RefreshMonitoringPolicy: vi.fn(), StartMonitoringBlockedReconcile: vi.fn(),
      StartMonitoringTamperingReconcile: vi.fn(), TestMonitoringWebhooks: vi.fn(), ExportMonitoringReportCSV: vi.fn(),
      ExportMonitoringDrilldownCSV: vi.fn(), SaveMonitoringNarrative: vi.fn(),
    }
    window.go = { gui: { App: backend as never } }
    window.runtime = { EventsOn: vi.fn().mockReturnValue(() => undefined) }
  })

	it('loads the command workbench and target profile', async () => {
	  render(<App />)
	  await waitFor(() => expect(screen.getAllByText('Wkld Import').length).toBeGreaterThan(0))
	  expect(screen.getByRole('heading', { name: 'WORKLOADER TERMINAL' })).toBeInTheDocument()
	  expect(document.querySelector('.radar-mark')).toBeInTheDocument()
	  expect(screen.getByText(/lab \/ DEFAULT/)).toBeInTheDocument()
    expect(screen.getByText('EXECUTE DRY RUN')).toBeInTheDocument()
  })

  it('masks sensitive fields in previews', () => {
    const request: RunRequest = { command: 'vmsync', arguments: [], flags: {}, secretFlags: { password: 'do-not-show' }, pces: ['lab'], apply: false, confirmed: false }
    const preview = previewRequest(request)
    expect(preview).toContain('<redacted>')
    expect(preview).not.toContain('do-not-show')
  })

  it('validates required fields and shows the live-change interlock', async () => {
    render(<App />)
    const runButton = await screen.findByRole('button', { name: /EXECUTE DRY RUN/ })
    fireEvent.click(runButton)
    expect(await screen.findByText('CSV file is required.')).toBeInTheDocument()

    fireEvent.change(screen.getByRole('textbox', { name: /CSV file REQUIRED/ }), { target: { value: 'C:\\Input Files\\workloads.csv' } })
    fireEvent.click(screen.getByRole('checkbox', { name: /DRY RUN/ }))
    fireEvent.click(screen.getByText('REVIEW & APPLY'))
    expect(await screen.findByRole('dialog', { name: 'Confirm live operation' })).toBeInTheDocument()
    expect(screen.getByText('UPDATE ENABLED / NO PROMPT')).toBeInTheDocument()
  })

  it('filters commands and disables cloud execution with a precise prerequisite', async () => {
    render(<App />)
    await waitFor(() => expect(screen.getAllByText('Wkld Import').length).toBeGreaterThan(0))
    fireEvent.change(screen.getByRole('textbox', { name: 'Search commands' }), { target: { value: 'aws' } })
    fireEvent.click(screen.getByRole('button', { name: /AWS Label aws-label/ }))
    expect(screen.getByText('aws CLI is installed but no active authenticated session was detected')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /EXECUTE DRY RUN/ })).toBeDisabled()
  })

  it('persists reduced-effects mode', async () => {
    render(<App />)
    const toggle = await screen.findByRole('button', { name: 'Toggle reduced visual effects' })
    fireEvent.click(toggle)
    await waitFor(() => expect(backend.SaveSettings).toHaveBeenCalledWith(expect.objectContaining({ reducedEffects: true })))
    expect(document.querySelector('.app-shell')).toHaveClass('reduced-effects')
  })

  it('switches to the monitoring module and preserves the selected module', async () => {
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: /02 MONITORING/ }))
    expect(await screen.findByRole('heading', { name: 'Operations overview' })).toBeInTheDocument()
    expect(screen.getByText('All monitoring pipelines online')).toBeInTheDocument()
    expect(screen.getByText('LG-E-PROD-ENVS')).toBeInTheDocument()
    await waitFor(() => expect(backend.SaveSettings).toHaveBeenCalledWith(expect.objectContaining({ activeModule: 'monitoring' })))
    fireEvent.click(screen.getByRole('button', { name: /01 WORKLOADER/ }))
    expect(await screen.findByRole('heading', { name: 'WORKLOADER TERMINAL' })).toBeInTheDocument()
  })

  it('opens inventory with workload lifecycle, labels, addresses, and rule-set associations', async () => {
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: /02 MONITORING/ }))
    fireEvent.click(await screen.findByRole('button', { name: /04 INVENTORY/ }))
    expect(await screen.findByRole('heading', { name: 'Inventory' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'NAME' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'PAIRED / CREATED' })).toBeInTheDocument()
    expect(screen.getByText('payments-api')).toBeInTheDocument()
    expect(screen.getByText('10.20.30.40')).toBeInTheDocument()
    expect(screen.getByText('Payments')).toBeInTheDocument()
    expect(screen.getByText('PAIRED')).toBeInTheDocument()
    expect(screen.getByText('2')).toBeInTheDocument()
    expect(backend.GetMonitoringInventory).toHaveBeenCalledTimes(1)
    expect(backend.RefreshMonitoringInventory).not.toHaveBeenCalled()
  })

  it('adds a PCE with an existing API key without requiring email and sends port 8443', async () => {
    backend.RunCommand.mockResolvedValue({ id: 'pce-job', command: 'pce-add', state: 'queued', runDir: 'C:\\Amber\\data\\runs\\pce-job', exitCode: -1 })
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: /PCE Add pce-add/ }))
    fireEvent.click(screen.getByRole('checkbox', { name: /Api Key/ }))

    expect(screen.queryByRole('textbox', { name: /Email/ })).not.toBeInTheDocument()
    fireEvent.change(screen.getByRole('textbox', { name: /Name REQUIRED/ }), { target: { value: 'production' } })
    fireEvent.change(screen.getByRole('textbox', { name: /Fqdn REQUIRED/ }), { target: { value: 'pce.example.test' } })
    fireEvent.change(screen.getByRole('textbox', { name: /Api User/ }), { target: { value: 'api_1a2b3c' } })
    fireEvent.change(screen.getByLabelText(/Api Secret/), { target: { value: 'secret-value' } })
    fireEvent.change(screen.getByRole('textbox', { name: /Org/ }), { target: { value: '1' } })
    fireEvent.click(screen.getByRole('button', { name: /EXECUTE DRY RUN/ }))

    await waitFor(() => expect(backend.RunCommand).toHaveBeenCalledTimes(1))
    expect(backend.RunCommand).toHaveBeenCalledWith(expect.objectContaining({
      command: 'pce-add',
      flags: expect.objectContaining({ 'api-key': true, port: '8443' }),
      secretFlags: { 'api-secret': 'secret-value' },
    }))
  })

  it('opens the folder containing the generated CSV artifact', async () => {
	backend.GetJobs.mockResolvedValue([{
	  id: 'export-job', command: 'wkld-export', state: 'completed', runDir: 'C:\\Amber\\data\\runs\\export-job', exitCode: 0,
	  artifacts: [
		{ name: 'transcript.txt', path: 'C:\\Amber\\data\\runs\\export-job\\transcript.txt', size: 100 },
		{ name: 'workloads.csv', path: 'C:\\Amber\\data\\runs\\export-job\\exports\\workloads.csv', size: 200 },
	  ],
	}])
	render(<App />)
	const openButton = await screen.findByRole('button', { name: /OPEN FOLDER/ })
	fireEvent.click(openButton)
	await waitFor(() => expect(backend.OpenFolder).toHaveBeenCalledWith('C:\\Amber\\data\\runs\\export-job\\exports\\workloads.csv'))
  })
})
