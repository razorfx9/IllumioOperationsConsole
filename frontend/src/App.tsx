import { useEffect, useMemo, useRef, useState } from 'react'
import { api } from './api'
import { Monitoring } from './Monitoring'
import type {
  AppSettings,
  AppState,
  CommandDescriptor,
  FieldDescriptor,
  JobEvent,
  JobStatus,
  PCEProfile,
  RunRequest,
  TenantProfile,
} from './types'

const categoryOrder = [
  'PCE Management',
  'Import / Export',
  'Cloud',
  'Automation',
  'Workload Management',
  'Labels',
  'Reporting',
  'Integrations',
  'Advanced / Deprecated',
]

type Values = Record<string, unknown>
type TerminalLine = { stream: string; message: string; key: number }

export function App() {
  const [catalog, setCatalog] = useState<CommandDescriptor[]>([])
  const [state, setState] = useState<AppState | null>(null)
  const [jobs, setJobs] = useState<JobStatus[]>([])
  const [selected, setSelected] = useState<CommandDescriptor | null>(null)
  const [values, setValues] = useState<Values>({})
  const [selectedPCEs, setSelectedPCEs] = useState<string[]>([])
  const [search, setSearch] = useState('')
  const [category, setCategory] = useState('All Systems')
  const [advanced, setAdvanced] = useState(false)
  const [applyChanges, setApplyChanges] = useState(false)
  const [terminal, setTerminal] = useState<TerminalLine[]>([])
  const [confirming, setConfirming] = useState<RunRequest | null>(null)
  const [profilesOpen, setProfilesOpen] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const lineKey = useRef(0)
  const terminalEnd = useRef<HTMLDivElement>(null)

  const refreshState = async () => {
    const [nextState, nextJobs] = await Promise.all([api.getState(), api.getJobs()])
    setState(nextState)
    setJobs(nextJobs)
    if (selectedPCEs.length === 0) {
      const defaultPCE = nextState.pces.find((pce) => pce.isDefault) ?? nextState.pces[0]
      if (defaultPCE) setSelectedPCEs([defaultPCE.name])
    }
  }

  useEffect(() => {
    Promise.all([api.getCatalog(), api.getState(), api.getJobs()])
      .then(([commands, nextState, nextJobs]) => {
        setCatalog(commands)
        setState(nextState)
        setJobs(nextJobs)
        const defaultPCE = nextState.pces.find((pce) => pce.isDefault) ?? nextState.pces[0]
        if (defaultPCE) setSelectedPCEs([defaultPCE.name])
        const first = commands.find((command) => command.name === nextState.settings.recentCommands[0]) ?? commands[0]
        if (first) selectCommand(first)
      })
      .catch((reason) => setError(normalizeError(reason)))
      .finally(() => setLoading(false))

    const removeOutput = window.runtime?.EventsOn?.('amber:job-output', (payload) => {
      const event = payload as JobEvent
      setTerminal((current) => {
        const next = [...current, { stream: event.stream, message: event.message, key: ++lineKey.current }]
        return next.length > 4000 ? next.slice(next.length - 4000) : next
      })
    })
    const removeStatus = window.runtime?.EventsOn?.('amber:job-status', (payload) => {
      const status = payload as JobStatus
      setJobs((current) => [status, ...current.filter((job) => job.id !== status.id)])
    })
    return () => {
      removeOutput?.()
      removeStatus?.()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
	terminalEnd.current?.scrollIntoView?.({ behavior: 'smooth', block: 'end' })
  }, [terminal])

  const selectCommand = (command: CommandDescriptor) => {
    const defaults: Values = {}
    for (const field of command.fields) {
      if (field.default !== undefined) defaults[field.name] = field.default
    }
    setSelected(command)
    setValues(defaults)
    setApplyChanges(false)
    setAdvanced(false)
  }

  const settings = state?.settings ?? { reducedEffects: false, favorites: [], recentCommands: [], activeModule: 'workloader' as const }
  const activeModule = settings.activeModule === 'monitoring' ? 'monitoring' : 'workloader'
  const filteredCommands = useMemo(() => {
    const needle = search.trim().toLowerCase()
    return catalog.filter((command) => {
      if (category === 'Favorites' && !settings.favorites.includes(command.name)) return false
      if (category === 'Recent' && !settings.recentCommands.includes(command.name)) return false
      if (!['All Systems', 'Favorites', 'Recent'].includes(category) && command.category !== category) return false
      return !needle || `${command.title} ${command.name} ${command.short}`.toLowerCase().includes(needle)
    })
  }, [catalog, category, search, settings.favorites, settings.recentCommands])

  const activeJob = jobs.find((job) => job.state === 'running')
  const queuedJobs = jobs.filter((job) => job.state === 'queued')
  const prereq = selected?.prerequisite ? state?.prerequisites[selected.prerequisite] : undefined

  const toggleFavorite = async (name: string) => {
    if (!state) return
    const favorites = settings.favorites.includes(name)
      ? settings.favorites.filter((item) => item !== name)
      : [...settings.favorites, name]
    const nextSettings = { ...settings, favorites }
    setState({ ...state, settings: nextSettings })
    await api.saveSettings(nextSettings)
  }

  const toggleEffects = async () => {
    if (!state) return
    const nextSettings = { ...settings, reducedEffects: !settings.reducedEffects }
    setState({ ...state, settings: nextSettings })
    await api.saveSettings(nextSettings)
  }

  const switchModule = async (module: 'workloader' | 'monitoring') => {
    if (!state || module === activeModule) return
    const nextSettings = { ...settings, activeModule: module }
    setState({ ...state, settings: nextSettings })
    try { await api.saveSettings(nextSettings) } catch (reason) { setError(normalizeError(reason)) }
  }

  const buildRequest = (confirmed: boolean): RunRequest | null => {
    if (!selected) return null
    const positional = selected.fields
      .filter((field) => field.name.startsWith('arg-'))
      .sort((a, b) => (a.position ?? 0) - (b.position ?? 0))
      .map((field) => String(values[field.name] ?? '').trim())
    const flags: Record<string, unknown> = {}
    const secretFlags: Record<string, string> = {}
    for (const field of selected.fields.filter((candidate) => !candidate.name.startsWith('arg-'))) {
	  if (!isPCEAuthFieldActive(selected.name, field.name, values)) continue
      const value = values[field.name]
      if (field.sensitive || field.type === 'secret') {
        if (String(value ?? '').trim()) secretFlags[field.name] = String(value)
	  } else if (field.required || !isDefaultValue(value, field.default)) {
        flags[field.name] = value
      }
    }
    return { command: selected.name, arguments: positional, flags, secretFlags, pces: selectedPCEs, apply: applyChanges, confirmed }
  }

  const validate = () => {
    if (!selected) return 'Select a command.'
    for (const field of selected.fields) {
	  if (field.required && isPCEAuthFieldActive(selected.name, field.name, values) && !String(values[field.name] ?? '').trim()) return `${field.label} is required.`
    }
    if (selected.name === 'pce-add' && !Boolean(values['no-auth'])) {
      if (Boolean(values['api-key'])) {
        for (const name of ['api-user', 'api-secret', 'org']) {
          if (!String(values[name] ?? '').trim()) return `${selected.fields.find((field) => field.name === name)?.label ?? name} is required for API-key authentication.`
        }
      } else {
        for (const name of ['email', 'pwd']) {
          if (!String(values[name] ?? '').trim()) return `${selected.fields.find((field) => field.name === name)?.label ?? name} is required to generate credentials.`
        }
      }
    }
    if (selected.prerequisite && !prereq?.available) return prereq?.message ?? `${selected.prerequisite} is unavailable.`
    if (state?.pces.length && selectedPCEs.length === 0 && !['version', 'check-version', 'pce-add', 'tenant-add'].includes(selected.name)) {
      return 'Select at least one PCE target.'
    }
    return ''
  }

  const requestRun = () => {
    const validation = validate()
    if (validation) {
      setError(validation)
      return
    }
    const request = buildRequest(false)
    if (!request) return
    const riskyFlag = ['update-panos', 'clean', 'clear-keys', 'provision'].some((name) => Boolean(request.flags[name]))
    const generatesPCEKey = request.command === 'pce-add' && !Boolean(request.flags['api-key']) && !Boolean(request.flags['no-auth']) && !Boolean(request.flags.session)
    if (request.apply || riskyFlag || generatesPCEKey) {
	  setConfirming({ ...request, apply: true })
    } else {
      void submitRun({ ...request, confirmed: false })
    }
  }

  const submitRun = async (request: RunRequest) => {
    setError('')
    setTerminal((lines) => [
      ...lines,
      { stream: 'system', message: `\n> QUEUED ${previewRequest(request)}\n`, key: ++lineKey.current },
    ])
    try {
      const job = await api.runCommand(request)
      setJobs((current) => [job, ...current.filter((item) => item.id !== job.id)])
      setConfirming(null)
      await refreshState()
    } catch (reason) {
      setError(normalizeError(reason))
    }
  }

  if (loading || !state) {
    return <BootScreen error={error} />
  }

  return (
    <div className={`app-shell module-${activeModule} ${settings.reducedEffects ? 'reduced-effects' : ''}`}>
      <div className="scanlines" aria-hidden="true" />
	  <header className="topbar">
		<div className="brand-block">
		  <RadarMark />
		  <div>
			<div className="eyebrow">ILLUMIO OPERATIONS // PORTABLE SYSTEM</div>
			<h1>ILLUMIO <span>OPERATIONS CONSOLE</span></h1>
            {activeModule === 'workloader' && <span className="sr-only" role="heading" aria-level={2}>WORKLOADER TERMINAL</span>}
          </div>
        </div>
        <nav className="module-tabs" aria-label="Application modules">
          <button className={activeModule === 'workloader' ? 'active' : ''} onClick={() => switchModule('workloader')}><span>01</span>WORKLOADER</button>
          <button className={activeModule === 'monitoring' ? 'active' : ''} onClick={() => switchModule('monitoring')}><span>02</span>MONITORING</button>
        </nav>
        <div className="telemetry">
          <StatusLamp label="PCE PROFILES" value={String(state.pces.length).padStart(2, '0')} active={state.pces.length > 0} />
          <StatusLamp label="ACTIVE JOB" value={activeJob ? 'RUN' : 'IDLE'} active={Boolean(activeJob)} />
          <StatusLamp label="QUEUE" value={String(queuedJobs.length).padStart(2, '0')} active={queuedJobs.length > 0} />
          <button className="icon-button" onClick={toggleEffects} title="Toggle reduced visual effects" aria-label="Toggle reduced visual effects">
            {settings.reducedEffects ? 'FX−' : 'FX+'}
          </button>
          <button className="primary small" onClick={() => setProfilesOpen(true)}>CONFIG</button>
        </div>
      </header>

      {activeModule === 'workloader' && <div className="target-strip">
        <div className="target-label"><span className="pulse-dot" /> TARGET MATRIX</div>
        <div className="target-pills" role="group" aria-label="Target PCEs">
          {state.pces.length === 0 ? (
            <button className="target-pill warning" onClick={() => setProfilesOpen(true)}>+ ADD PCE PROFILE</button>
          ) : state.pces.map((pce) => {
            const checked = selectedPCEs.includes(pce.name)
            return (
              <button
                key={pce.name}
                className={`target-pill ${checked ? 'selected' : ''}`}
                aria-pressed={checked}
                onClick={() => setSelectedPCEs((current) => checked ? current.filter((name) => name !== pce.name) : [...current, pce.name])}
              >
                <span>{checked ? '◆' : '◇'}</span> {pce.name}{pce.isDefault ? ' / DEFAULT' : ''}
              </button>
            )
          })}
        </div>
        <div className="version-tag">CONSOLE {state.version || '1.0.0'} // WORKLOADER 12.1.9</div>
      </div>}

      {activeModule === 'workloader' && <main className="workspace">
        <aside className="sidebar panel-frame">
          <div className="panel-heading"><span>01</span> COMMAND INDEX</div>
          <label className="searchbox">
            <span>⌕</span>
            <input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="SEARCH COMMANDS" aria-label="Search commands" />
          </label>
          <nav className="categories" aria-label="Command categories">
            {['All Systems', 'Favorites', 'Recent', ...categoryOrder].map((name) => (
              <button key={name} className={category === name ? 'active' : ''} onClick={() => setCategory(name)}>
                <span>{category === name ? '▰' : '▱'}</span>{name}<b>{categoryCount(name, catalog, settings)}</b>
              </button>
            ))}
          </nav>
          <div className="command-list" aria-label="Commands">
            {filteredCommands.map((command) => (
              <button key={command.name} className={selected?.name === command.name ? 'active' : ''} onClick={() => selectCommand(command)}>
                <span className="command-glyph">{command.mutating ? '▲' : '●'}</span>
                <span><strong>{command.title}</strong><small>{command.name}</small></span>
                {command.deprecated && <em>LEGACY</em>}
              </button>
            ))}
            {filteredCommands.length === 0 && <div className="empty-state">NO MATCHING CIRCUITS</div>}
          </div>
        </aside>

        <section className="command-panel panel-frame">
          {selected ? (
            <>
              <div className="command-header">
                <div>
                  <div className="eyebrow">02 // COMMAND WORKBENCH</div>
                  <h2>{selected.title}</h2>
                  <code>workloader {selected.name}</code>
                </div>
                <button className={`favorite ${settings.favorites.includes(selected.name) ? 'active' : ''}`} onClick={() => toggleFavorite(selected.name)} aria-label="Toggle favorite">★</button>
              </div>
              <p className="command-summary">{selected.short}</p>
              {selected.deprecated && <div className="alert warning"><b>LEGACY CIRCUIT</b> This command is deprecated or retained for compatibility. Review its help before use.</div>}
              {prereq && !prereq.available && <div className="alert error"><b>PREREQUISITE OFFLINE</b> {prereq.message}</div>}

              <div className="field-grid">
				{selected.fields.filter((field) => !field.hidden && (!field.advanced || advanced) && isPCEAuthFieldActive(selected.name, field.name, values)).map((field) => (
                  <CommandField
                    key={field.name}
                    field={field}
                    value={values[field.name]}
                    onChange={(value) => setValues((current) => ({ ...current, [field.name]: value }))}
                  />
                ))}
              </div>

              {selected.fields.some((field) => field.advanced && !field.hidden) && (
                <button className="text-button" onClick={() => setAdvanced((value) => !value)}>{advanced ? '− HIDE' : '+ SHOW'} ADVANCED PARAMETERS</button>
              )}

              <div className="execution-deck">
                <div className="preview-block">
                  <div className="mini-label">COMMAND PREVIEW // SECRETS MASKED</div>
                  <code>{previewRequest(buildRequest(false))}</code>
                </div>
                {selected.mutating && (
                  <label className={`apply-switch ${applyChanges ? 'armed' : ''}`}>
                    <input type="checkbox" checked={applyChanges} onChange={(event) => setApplyChanges(event.target.checked)} />
                    <span className="switch-track"><i /></span>
                    <span><b>{applyChanges ? 'APPLY ARMED' : 'DRY RUN'}</b><small>{applyChanges ? 'PCE changes enabled after confirmation' : 'No PCE changes will be committed'}</small></span>
                  </label>
                )}
                <button className={`run-button ${applyChanges ? 'danger' : ''}`} onClick={requestRun} disabled={Boolean(prereq && !prereq.available)}>
                  <span>{applyChanges ? '▲' : '▶'}</span>
                  <div><b>{applyChanges ? 'REVIEW & APPLY' : 'EXECUTE DRY RUN'}</b><small>{selectedPCEs.length || 1} target channel{selectedPCEs.length === 1 ? '' : 's'}</small></div>
                </button>
              </div>

              <details className="help-drawer">
                <summary>COMMAND DOCUMENTATION</summary>
                <pre>{selected.long || selected.short}</pre>
              </details>
            </>
          ) : <div className="empty-state large">SELECT A COMMAND CIRCUIT</div>}
        </section>

        <section className="terminal-panel panel-frame">
          <div className="terminal-header">
            <div className="panel-heading"><span>03</span> LIVE OUTPUT</div>
            <div className="terminal-actions">
              {activeJob && <button className="danger-outline" onClick={() => api.cancelJob(activeJob.id).catch((reason) => setError(normalizeError(reason)))}>■ CANCEL</button>}
              <button onClick={() => setTerminal([])}>CLEAR</button>
            </div>
          </div>
          <div className="job-rail">
            {jobs.slice(0, 5).map((job) => (
              <div key={job.id} className={`job-chip ${job.state}`} title={job.runDir}>
                <span /> <b>{job.command}</b> {job.state.toUpperCase()}
              </div>
            ))}
            {jobs.length === 0 && <span className="dim">NO JOB HISTORY</span>}
          </div>
          <div className="terminal" role="log" aria-live="polite">
			<div className="terminal-intro">WORKLOADER TERMINAL // OUTPUT BUS READY<br />CONFIG: {state.paths.configFile}<br />────────────────────────────────────────────────────────</div>
            {terminal.map((line) => <span key={line.key} className={line.stream}>{line.message}</span>)}
            {terminal.length === 0 && <span className="cursor-line">READY<span className="cursor">█</span></span>}
            <div ref={terminalEnd} />
          </div>
          {jobs[0]?.artifacts && jobs[0].artifacts.length > 0 && (
            <div className="artifacts">
              <div><b>RUN ARTIFACTS</b><small>{jobs[0].artifacts.length} files // {formatBytes(jobs[0].artifacts.reduce((sum, file) => sum + file.size, 0))}</small></div>
			  <button onClick={() => api.openFolder(preferredArtifactPath(jobs[0])).catch((reason) => setError(normalizeError(reason)))}>OPEN FOLDER ↗</button>
            </div>
          )}
        </section>
      </main>}

      {activeModule === 'monitoring' && <Monitoring profiles={state.pces} onOpenProfiles={() => setProfilesOpen(true)} onError={(message) => setError(message)} />}

      <footer>
        <span>LOCAL PORTABLE MODE // {activeModule.toUpperCase()}</span>
        <span>{state.paths.rootDir}</span>
        <span className={state.pces.length ? 'ok' : 'warning'}>{state.pces.length ? '● CONFIG ONLINE' : '○ CONFIG REQUIRED'}</span>
      </footer>

      {error && <div className="toast error" role="alert"><b>SYSTEM ALERT</b><span>{error}</span><button onClick={() => setError('')}>×</button></div>}
      {confirming && <Confirmation request={confirming} onCancel={() => setConfirming(null)} onConfirm={() => submitRun({ ...confirming, confirmed: true })} />}
      {profilesOpen && <ProfileManager state={state} onClose={() => setProfilesOpen(false)} onChanged={refreshState} onError={(message) => setError(message)} />}
    </div>
  )
}

function CommandField({ field, value, onChange }: { field: FieldDescriptor; value: unknown; onChange(value: unknown): void }) {
  const id = `field-${field.name}`
  if (field.type === 'boolean') {
    return (
      <label className="boolean-field" htmlFor={id}>
        <input id={id} type="checkbox" checked={Boolean(value)} onChange={(event) => onChange(event.target.checked)} />
        <span className="checkbox">✓</span>
        <span><b>{field.label}</b><small>{field.description}</small></span>
      </label>
    )
  }
  return (
    <label className="field" htmlFor={id}>
      <span>{field.label}{field.required && <i> REQUIRED</i>}</span>
      <small>{field.description}</small>
      <div className="input-shell">
        {field.choices?.length ? (
          <select id={id} value={String(value ?? '')} onChange={(event) => onChange(event.target.value)}>
            {field.choices.map((choice) => <option key={choice}>{choice}</option>)}
          </select>
        ) : (
          <input
            id={id}
            type={field.type === 'secret' ? 'password' : field.type === 'number' ? 'number' : 'text'}
            value={Array.isArray(value) ? value.join(', ') : String(value ?? '')}
            placeholder={field.placeholder || (field.type === 'file' ? 'SELECT OR ENTER PATH' : 'OPTIONAL')}
            autoComplete="off"
            onChange={(event) => onChange(field.type === 'number' ? Number(event.target.value) : field.type === 'string-list' ? event.target.value.split(',').map((item) => item.trim()).filter(Boolean) : event.target.value)}
          />
        )}
        {field.type === 'file' && <button type="button" onClick={() => api.chooseFile(`Select ${field.label}`, filePattern(field)).then((path) => path && onChange(path))}>BROWSE</button>}
        {field.type === 'secret' && <span className="secret-indicator">◆ MASKED</span>}
      </div>
    </label>
  )
}

function Confirmation({ request, onCancel, onConfirm }: { request: RunRequest; onCancel(): void; onConfirm(): void }) {
  return (
    <div className="modal-backdrop" role="presentation">
      <div className="modal confirmation" role="dialog" aria-modal="true" aria-labelledby="confirm-title">
        <div className="hazard-stripe" />
        <div className="modal-icon">▲</div>
        <div className="eyebrow">EXTERNAL CHANGE INTERLOCK</div>
        <h2 id="confirm-title">Confirm live operation</h2>
        <p>This command may modify the selected PCE or an integrated system. Review the exact target matrix before continuing.</p>
        <div className="confirm-grid"><span>COMMAND</span><b>{request.command}</b><span>TARGETS</span><b>{request.pces.join(', ') || 'DEFAULT'}</b><span>MODE</span><b>UPDATE ENABLED / NO PROMPT</b></div>
        <code>{previewRequest(request)}</code>
        <div className="modal-actions"><button onClick={onCancel}>RETURN TO DRY RUN</button><button className="danger" onClick={onConfirm}>CONFIRM & EXECUTE</button></div>
      </div>
    </div>
  )
}

function ProfileManager({ state, onClose, onChanged, onError }: { state: AppState; onClose(): void; onChanged(): Promise<void>; onError(message: string): void }) {
  const [tab, setTab] = useState<'pce' | 'tenant' | 'import'>('pce')
  const [pce, setPCE] = useState<PCEProfile>({ name: '', fqdn: '', port: 8443, org: 1, user: '', proxy: '', disableTLS: false, isDefault: state.pces.length === 0, hasSecret: false })
  const [apiKey, setAPIKey] = useState('')
  const [tenant, setTenant] = useState<TenantProfile>({ name: '', tenantId: '', clientId: '', hasSecret: false })
  const [clientSecret, setClientSecret] = useState('')
  const [busy, setBusy] = useState(false)

  const act = async (operation: () => Promise<void>) => {
    setBusy(true)
    try { await operation(); await onChanged() } catch (reason) { onError(normalizeError(reason)) } finally { setBusy(false) }
  }

  return (
    <div className="modal-backdrop">
      <div className="modal profile-modal" role="dialog" aria-modal="true" aria-labelledby="profiles-title">
        <div className="modal-title"><div><div className="eyebrow">PORTABLE CONFIGURATION VAULT</div><h2 id="profiles-title">Connection profiles</h2></div><button onClick={onClose}>×</button></div>
        <div className="tabs"><button className={tab === 'pce' ? 'active' : ''} onClick={() => setTab('pce')}>PCE PROFILES</button><button className={tab === 'tenant' ? 'active' : ''} onClick={() => setTab('tenant')}>TENANTS</button><button className={tab === 'import' ? 'active' : ''} onClick={() => setTab('import')}>IMPORT YAML</button></div>
        {tab === 'pce' && <div className="profile-layout">
          <div className="profile-list">{state.pces.map((profile) => <div key={profile.name}><button onClick={() => setPCE(profile)}><b>{profile.name}{profile.isDefault ? ' ★' : ''}</b><small>{profile.fqdn}:{profile.port}</small><em>{profile.hasSecret ? 'VAULTED' : 'KEY NEEDED'}</em></button><button className="remove" onClick={() => act(() => api.removeProfile(profile.name))}>×</button></div>)}{state.pces.length === 0 && <div className="empty-state">NO PCE PROFILES</div>}</div>
          <div className="profile-form">
            <Input label="Profile name" value={pce.name} onChange={(name) => setPCE({ ...pce, name })} />
            <Input label="PCE FQDN" value={pce.fqdn} onChange={(fqdn) => setPCE({ ...pce, fqdn })} />
            <div className="split"><Input label="Port" type="number" value={String(pce.port)} onChange={(port) => setPCE({ ...pce, port: Number(port) })} /><Input label="Organization" type="number" value={String(pce.org)} onChange={(org) => setPCE({ ...pce, org: Number(org) })} /></div>
            <Input label="API user" value={pce.user ?? ''} onChange={(user) => setPCE({ ...pce, user })} />
            <Input label="API secret" type="password" value={apiKey} onChange={setAPIKey} placeholder={pce.hasSecret ? 'UNCHANGED IF BLANK' : 'REQUIRED'} />
            <Input label="Proxy (optional)" value={pce.proxy ?? ''} onChange={(proxy) => setPCE({ ...pce, proxy })} />
            <div className="split toggles"><label><input type="checkbox" checked={pce.isDefault} onChange={(event) => setPCE({ ...pce, isDefault: event.target.checked })} /> DEFAULT PCE</label><label><input type="checkbox" checked={pce.disableTLS} onChange={(event) => setPCE({ ...pce, disableTLS: event.target.checked })} /> DISABLE TLS VERIFY</label></div>
            <button className="primary" disabled={busy} onClick={() => act(() => api.savePCE({ profile: pce, apiUser: pce.user ?? '', apiKey }))}>SAVE ENCRYPTED PROFILE</button>
          </div>
        </div>}
        {tab === 'tenant' && <div className="profile-layout">
          <div className="profile-list">{state.tenants.map((profile) => <div key={profile.name}><button onClick={() => setTenant(profile)}><b>{profile.name}</b><small>{profile.tenantId}</small><em>{profile.hasSecret ? 'VAULTED' : 'SECRET NEEDED'}</em></button><button className="remove" onClick={() => act(() => api.removeProfile(profile.name))}>×</button></div>)}</div>
          <div className="profile-form"><Input label="Tenant name" value={tenant.name} onChange={(name) => setTenant({ ...tenant, name })} /><Input label="Tenant ID" value={tenant.tenantId} onChange={(tenantId) => setTenant({ ...tenant, tenantId })} /><Input label="Client ID" value={tenant.clientId ?? ''} onChange={(clientId) => setTenant({ ...tenant, clientId })} /><Input label="Client secret" type="password" value={clientSecret} onChange={setClientSecret} placeholder={tenant.hasSecret ? 'UNCHANGED IF BLANK' : 'REQUIRED'} /><button className="primary" disabled={busy} onClick={() => act(() => api.saveTenant({ profile: tenant, clientSecret }))}>SAVE ENCRYPTED TENANT</button></div>
        </div>}
        {tab === 'import' && <div className="import-panel"><div className="import-icon">⇲</div><h3>Import an existing pce.yaml</h3><p>The source file is never modified. Profiles are copied into the portable configuration, API keys and tenant secrets are encrypted with Windows DPAPI, and plaintext secret fields are cleared from the new copy.</p><button className="primary" disabled={busy} onClick={() => act(async () => { const path = await api.chooseConfigFile(); if (path) await api.importConfig(path) })}>SELECT PCE.YAML</button><code>{state.paths.configFile}</code></div>}
      </div>
    </div>
  )
}

function Input({ label, value, onChange, type = 'text', placeholder = '' }: { label: string; value: string; onChange(value: string): void; type?: string; placeholder?: string }) {
  return <label className="field"><span>{label}</span><div className="input-shell"><input type={type} value={value} placeholder={placeholder} onChange={(event) => onChange(event.target.value)} /></div></label>
}

function StatusLamp({ label, value, active }: { label: string; value: string; active: boolean }) {
  return <div className={`status-lamp ${active ? 'active' : ''}`}><span>{label}</span><b><i />{value}</b></div>
}

function RadarMark({ large = false }: { large?: boolean }) {
  return <div className={`radar-mark ${large ? 'large' : ''}`} aria-hidden="true"><span className="radar-core" /><i className="contact contact-a" /><i className="contact contact-b" /><i className="contact contact-c" /></div>
}

function BootScreen({ error }: { error: string }) {
	return <div className="boot-screen"><RadarMark large /><div className="eyebrow">INITIALIZING PORTABLE SYSTEM</div><h1>WORKLOADER <span>TERMINAL</span></h1><div className="boot-bar"><i /></div><code>{error || 'LOADING COMMAND CATALOG // CHECKING VAULT // PROBING INTEGRATIONS'}</code></div>
}

function isDefaultValue(value: unknown, defaultValue: unknown) {
  if (value === undefined || value === null || value === '') return true
  return JSON.stringify(value) === JSON.stringify(defaultValue)
}

function isPCEAuthFieldActive(command: string, field: string, values: Values) {
  if (command !== 'pce-add') return true
  const apiKeyMode = Boolean(values['api-key'])
  const noAuthMode = Boolean(values['no-auth'])
  if (apiKeyMode) return !['email', 'pwd', 'login-server', 'session', 'no-auth'].includes(field)
  if (noAuthMode) return !['email', 'pwd', 'login-server', 'session', 'api-user', 'api-secret', 'org'].includes(field)
  return !['api-user', 'api-secret', 'org'].includes(field)
}

export function previewRequest(request: RunRequest | null) {
  if (!request) return 'workloader'
  const parts = ['workloader', request.command, ...request.arguments.filter(Boolean).map(quote)]
  for (const name of Object.keys(request.flags).sort()) {
    const value = request.flags[name]
    if (value === true) parts.push(`--${name}`)
    else if (value !== false && value !== '' && value !== undefined) parts.push(`--${name}`, quote(Array.isArray(value) ? value.join(',') : String(value)))
  }
  for (const name of Object.keys(request.secretFlags).sort()) parts.push(`--${name}`, '<redacted>')
  if (request.pces.length === 1) parts.push('--pce', quote(request.pces[0]))
  else if (request.pces.length > 1) parts.push(`--targets=${request.pces.join(',')}`)
  if (request.apply) parts.push('--update-pce', '--no-prompt')
  return parts.join(' ')
}

function quote(value: string) { return /\s|"/.test(value) ? `"${value.replaceAll('"', '\\"')}"` : value }
function filePattern(field: FieldDescriptor) { return `${field.name} ${field.description}`.toLowerCase().includes('csv') ? '*.csv' : '*.*' }
function normalizeError(reason: unknown) { return reason instanceof Error ? reason.message : String(reason).replace(/^Error:\s*/, '') }
function formatBytes(value: number) { return value < 1024 ? `${value} B` : value < 1024 * 1024 ? `${(value / 1024).toFixed(1)} KB` : `${(value / 1024 / 1024).toFixed(1)} MB` }
function preferredArtifactPath(job: JobStatus) { return job.artifacts?.find((artifact) => artifact.name.toLowerCase().endsWith('.csv'))?.path ?? job.artifacts?.[0]?.path ?? job.runDir }
function categoryCount(name: string, catalog: CommandDescriptor[], settings: AppSettings) { if (name === 'All Systems') return catalog.length; if (name === 'Favorites') return settings.favorites.length; if (name === 'Recent') return settings.recentCommands.length; return catalog.filter((command) => command.category === name).length }
