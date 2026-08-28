import { useEffect, useMemo, useState } from 'react'
import {
  ArcElement, BarElement, CategoryScale, Chart as ChartJS, Filler, Legend, LinearScale,
  LineElement, PointElement, Tooltip,
} from 'chart.js'
import { Bar, Doughnut, Line } from 'react-chartjs-2'
import { api } from './api'
import type {
  MonitoringAnomaly, MonitoringDrilldown, MonitoringDrilldownRequest, MonitoringSettings,
  MonitoringInventory, MonitoringInventoryCategory, MonitoringState, PCEProfile, TrendPoint,
} from './types'

ChartJS.register(ArcElement, BarElement, CategoryScale, Filler, Legend, LinearScale, LineElement, PointElement, Tooltip)

type View = 'dashboard' | 'trends' | 'executive' | 'inventory' | 'settings'

const amber = '#ff9f1c'
const amberHot = '#ffbd52'
const amberDim = '#9d5a16'
const orangeRed = '#ff5f28'
const chartOptions = {
  responsive: true,
  maintainAspectRatio: false,
  animation: { duration: 280 },
  plugins: { legend: { labels: { color: '#b99467', boxWidth: 10, font: { family: 'Consolas', size: 9 } } } },
  scales: {
    x: { ticks: { color: '#76593b', maxTicksLimit: 8, font: { family: 'Consolas', size: 8 } }, grid: { color: 'rgba(99,58,18,.22)' } },
    y: { beginAtZero: true, ticks: { color: '#76593b', font: { family: 'Consolas', size: 8 } }, grid: { color: 'rgba(99,58,18,.22)' } },
  },
} as const

export function Monitoring({ profiles, onOpenProfiles, onError }: { profiles: PCEProfile[]; onOpenProfiles(): void; onError(message: string): void }) {
  const [state, setState] = useState<MonitoringState | null>(null)
  const [view, setView] = useState<View>('dashboard')
  const [loading, setLoading] = useState(true)
  const [notice, setNotice] = useState('')

  const refreshState = async () => {
    try { setState(await api.getMonitoringState()) } catch (reason) { onError(normalizeError(reason)) }
  }

  useEffect(() => {
    void refreshState().finally(() => setLoading(false))
    const handlers = ['monitoring:stats', 'monitoring:status', 'monitoring:reconcile'].map((event) =>
      window.runtime?.EventsOn?.(event, (payload) => setState(payload as MonitoringState)))
    const removeError = window.runtime?.EventsOn?.('monitoring:error', (payload) => onError(normalizeError(payload)))
    const timer = window.setInterval(() => void refreshState(), 30000)
    return () => { handlers.forEach((remove) => remove?.()); removeError?.(); window.clearInterval(timer) }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const run = async (action: () => Promise<unknown>, message: string) => {
    setNotice('')
    try { await action(); setNotice(message); await refreshState() } catch (reason) { onError(normalizeError(reason)) }
  }

  if (loading) return <div className="monitor-boot panel-frame">INITIALIZING MONITORING TELEMETRY...</div>
  if (!state) return <div className="monitor-boot panel-frame">MONITORING BUS UNAVAILABLE</div>
  const stats = state.stats
  const profile = profiles.find((item) => item.name.toLowerCase() === state.activeProfile.toLowerCase())

  return (
    <main className="monitoring-workspace">
      <div className="monitor-toolbar panel-frame">
        <div className="monitor-identity">
          <div className={`collector-orb ${state.status}`}><span /></div>
          <div><div className="eyebrow">ACTIVE MONITORING CHANNEL</div><b>{state.activeProfile || 'NO PROFILE SELECTED'}</b><small>{profile ? `${profile.fqdn}:${profile.port} / ORG ${profile.org}` : state.message || 'Configuration required'}</small></div>
        </div>
        <nav className="monitor-nav" aria-label="Monitoring views">
          {(['dashboard', 'trends', 'executive', 'inventory', 'settings'] as View[]).map((name, index) => <button key={name} className={view === name ? 'active' : ''} onClick={() => setView(name)}><span>0{index + 1}</span>{name.toUpperCase()}</button>)}
        </nav>
        <div className="monitor-controls">
          <label><span>PCE PROFILE</span><select aria-label="Monitoring PCE profile" value={state.activeProfile} onChange={(event) => run(() => api.setMonitoringProfile(event.target.value), 'PROFILE SWITCH INITIATED')}>
            {!state.activeProfile && <option value="">SELECT PROFILE</option>}
            {profiles.map((item) => <option key={item.name} value={item.name}>{item.name}{item.isDefault ? ' / DEFAULT' : ''}</option>)}
          </select></label>
          {profiles.length === 0 && <button onClick={onOpenProfiles}>ADD PROFILE</button>}
          <button className="primary" disabled={state.refreshing || state.status === 'paused'} onClick={() => run(() => api.refreshMonitoring(), 'REFRESH SIGNAL SENT')}>{state.refreshing ? 'COLLECTING...' : 'REFRESH NOW'}</button>
        </div>
      </div>

      <div className="collector-strip">
        <StatusTag label="COLLECTOR" value={state.status.toUpperCase()} state={state.status} />
        <StatusTag label="PIPELINE" value={state.message || 'STANDBY'} state={state.status} />
        <StatusTag label="WINDOW" value={stats?.collection?.mode?.replaceAll('_', ' ').toUpperCase() || 'AWAITING BASELINE'} />
        <StatusTag label="LAST" value={formatTimestamp(state.lastRun)} />
        <StatusTag label="NEXT" value={formatTimestamp(state.nextRun)} />
        {state.pausedReason && <div className="paused-banner">WORKLOADER PRIORITY // {state.pausedReason}</div>}
      </div>

      {notice && <div className="monitor-notice">{notice}</div>}
      {state.status === 'config_required' && <ConfigurationRequired onOpenProfiles={onOpenProfiles} />}
      {state.status !== 'config_required' && view === 'dashboard' && <Dashboard state={state} onOpen={(request) => { sessionStorage.setItem('monitor-drilldown', JSON.stringify(request)); setView('trends') }} />}
      {state.status !== 'config_required' && view === 'trends' && <Trends state={state} onError={onError} />}
      {state.status !== 'config_required' && view === 'executive' && <Executive state={state} onRun={run} />}
      {state.status !== 'config_required' && view === 'inventory' && <Inventory state={state} onError={onError} />}
      {state.status !== 'config_required' && view === 'settings' && <Settings state={state} onRun={run} onError={onError} />}
    </main>
  )
}

function Dashboard({ state, onOpen }: { state: MonitoringState; onOpen(request: MonitoringDrilldownRequest): void }) {
  const stats = state.stats
  const modes = stats.workloads?.enforcement_modes ?? {}
  const modeEntries = Object.entries(modes)
  const unhealthy = (stats.ven_status?.warning?.length ?? 0) + (stats.ven_status?.error?.length ?? 0) + (stats.ven_status?.suspended?.length ?? 0)
  return (
    <div className="monitor-grid">
      <section className="monitor-main">
        <div className="section-title"><span>01</span><div><div className="eyebrow">REAL-TIME POSTURE</div><h2>Operations overview</h2></div><time>{formatTimestamp(stats.timestamp)}</time></div>
        <div className="kpi-grid">
          <MetricCard label="VEN HEALTH EVENTS" value={unhealthy} detail={`${stats.ven_status?.warning?.length ?? 0} warn / ${stats.ven_status?.error?.length ?? 0} error / ${stats.ven_status?.suspended?.length ?? 0} suspended`} state={unhealthy ? 'warn' : 'ok'} onClick={() => onOpen({ metric: 'ven_warning' })} />
          <MetricCard label="WORKLOAD INVENTORY" value={stats.workloads?.total ?? 0} detail={`${stats.workloads?.unmanaged ?? 0} unmanaged`} state={stats.workloads?.status?.success ? 'ok' : 'error'} onClick={() => onOpen({ metric: 'mode_unmanaged' })} />
          <MetricCard label="TAMPERING" value={stats.tampering?.count ?? 0} detail="active workload events" state={stats.tampering?.count ? 'error' : 'ok'} onClick={() => onOpen({ metric: 'tampering' })} />
          <MetricCard label="POLICY OBJECTS" value={stats.rules?.rules ?? 0} detail={`${stats.rules?.rulesets ?? 0} rule sets`} state={stats.rules?.status?.success ? 'ok' : 'warn'} />
        </div>
        <div className="dashboard-split">
          <Panel number="02" title="ENFORCEMENT MODES">
            <div className="chart medium"><Doughnut data={{ labels: modeEntries.map(([key]) => readable(key)), datasets: [{ data: modeEntries.map(([, value]) => value), backgroundColor: [amberHot, amber, amberDim, '#633a12', orangeRed], borderColor: '#100b06', borderWidth: 2 }] }} options={{ responsive: true, maintainAspectRatio: false, plugins: chartOptions.plugins }} /></div>
            <div className="mode-legend">{modeEntries.map(([mode, count]) => <button key={mode} onClick={() => onOpen({ metric: `mode_${mode}` })}><span>{readable(mode)}</span><b>{count}</b></button>)}</div>
          </Panel>
          <Panel number="03" title="PIPELINE / SLO STATUS">
            <Pipeline label="VEN health" status={stats.ven_status?.status} />
            <Pipeline label="Workload inventory" status={stats.workloads?.status} />
            <Pipeline label="Tampering" status={stats.tampering?.status} />
            <Pipeline label="Blocked traffic" status={stats.blocked?.status} partial={stats.blocked?.partial} />
            <Pipeline label="Policy metrics" status={stats.rules?.status} disabled={!stats.rules?.enabled} />
          </Panel>
        </div>
        <Panel number="04" title="BLOCKED TRAFFIC TARGETS" wide>
          {stats.blocked?.warning && <div className="alert warning">{stats.blocked.warning}</div>}
          <div className="target-card-grid">{(stats.blocked?.targets ?? []).map((target) => <button key={`${target.kind}:${target.name}`} className={`blocked-target ${target.anomalous ? 'anomaly' : ''}`} onClick={() => onOpen({ metric: 'blocked_target', target: target.name })}>
            <div><span>{target.kind.toUpperCase()}</span>{target.anomalous && <em>ANOMALY</em>}</div><h3>{target.name}</h3><strong>{number(target.count)}</strong><small>24H BASELINE {number(target.baseline_24h ?? 0)} // LAST 5M {number(target.latest_5m ?? 0)}</small><i>{target.status.success ? 'PIPELINE ONLINE' : target.status.error || 'DEGRADED'}</i>
          </button>)}</div>
        </Panel>
      </section>
      <aside className="monitor-rail">
        <Panel number="A" title="COLLECTION CYCLE"><Definition label="MODE" value={readable(stats.collection?.mode)} /><Definition label="WINDOW START" value={formatTimestamp(stats.collection?.window_start)} /><Definition label="WINDOW END" value={formatTimestamp(stats.collection?.window_end)} /><Definition label="BASELINE" value={stats.collection?.warmup ? 'WARMING / 24H' : 'ESTABLISHED'} /></Panel>
        <Panel number="B" title="ACTION QUEUE">
          <ActionItem state={(stats.tampering?.count ?? 0) > 0 ? 'critical' : 'clear'} text={`${stats.tampering?.count ?? 0} tampering events`} />
          <ActionItem state={(stats.ven_status?.error?.length ?? 0) > 0 ? 'critical' : unhealthy ? 'watch' : 'clear'} text={`${unhealthy} VEN health events`} />
          <ActionItem state={stats.blocked?.targets?.some((target) => target.anomalous) ? 'watch' : 'clear'} text={`${stats.blocked?.targets?.filter((target) => target.anomalous).length ?? 0} traffic anomalies`} />
        </Panel>
      </aside>
    </div>
  )
}

function Trends({ state, onError }: { state: MonitoringState; onError(message: string): void }) {
  const fallback: MonitoringDrilldownRequest = state.stats.blocked?.targets?.[0] ? { metric: 'blocked_target', target: state.stats.blocked.targets[0].name } : { metric: 'ven_warning' }
  const saved = sessionStorage.getItem('monitor-drilldown')
  const [request, setRequest] = useState<MonitoringDrilldownRequest>(() => saved ? JSON.parse(saved) as MonitoringDrilldownRequest : fallback)
  const [detail, setDetail] = useState<MonitoringDrilldown | null>(null)
  const [anomalies, setAnomalies] = useState<MonitoringAnomaly[]>([])
  const [range, setRange] = useState<'24h' | 'daily'>('24h')
  const load = async (next = request) => {
    try { const [data, events] = await Promise.all([api.getMonitoringDrilldown(next), api.getMonitoringAnomalies(30, 300)]); setDetail(data); setAnomalies(events) } catch (reason) { onError(normalizeError(reason)) }
  }
  useEffect(() => { void load(); sessionStorage.removeItem('monitor-drilldown') }, [request.metric, request.target]) // eslint-disable-line react-hooks/exhaustive-deps
  const series = range === '24h' ? detail?.trend_24h ?? detail?.trend ?? [] : detail?.trend_daily ?? []
  return (
    <section className="monitor-page">
      <div className="section-title"><span>02</span><div><div className="eyebrow">ROLLING ANALYTICS</div><h2>Trends & drilldowns</h2></div><button onClick={() => detail && api.exportMonitoringDrilldownCSV(request).catch((reason) => onError(normalizeError(reason)))}>EXPORT DETAIL CSV</button></div>
      <div className="trend-controls">
        <label>METRIC<select value={request.metric === 'blocked_target' ? `blocked:${request.target}` : request.metric} onChange={(event) => { const [metric, target] = event.target.value.startsWith('blocked:') ? ['blocked_target', event.target.value.slice(8)] : [event.target.value, undefined]; setRequest({ metric, target }) }}><option value="ven_warning">VEN warning</option><option value="ven_error">VEN error</option><option value="ven_suspended">VEN suspended</option><option value="tampering">Tampering</option><option value="mode_full">Full enforcement</option><option value="mode_visibility_only">Visibility only</option><option value="mode_unmanaged">Unmanaged</option>{state.stats.blocked?.targets?.map((target) => <option key={target.name} value={`blocked:${target.name}`}>Blocked / {target.name}</option>)}</select></label>
        <div className="range-buttons"><button className={range === '24h' ? 'active' : ''} onClick={() => setRange('24h')}>ROLLING 24H</button><button className={range === 'daily' ? 'active' : ''} onClick={() => setRange('daily')}>DAILY HISTORY</button></div>
      </div>
      <div className="analytics-grid">
        <Panel number="01" title={detail?.title?.toUpperCase() || 'LOADING SERIES'} wide>
          <div className="trend-head"><strong>{number(detail?.count ?? 0)}</strong><span>CURRENT MEMBERS</span>{detail?.anomalous && <em>ANOMALY // {detail.anomaly_reason}</em>}</div>
          <div className="chart large"><Line data={lineData(series, detail?.title || request.metric)} options={chartOptions} /></div>
        </Panel>
        <Panel number="02" title="WORKLOAD MEMBERS"><div className="member-list">{(detail?.items ?? []).length ? detail?.items.map((item) => <div key={item}><span>◆</span>{item}</div>) : <div className="empty-state">NO MEMBERS IN CURRENT SNAPSHOT</div>}</div></Panel>
        <Panel number="03" title="ANOMALY HISTORY"><div className="event-list">{anomalies.slice(0, 20).map((event, index) => <div key={`${event.timestamp}-${index}`}><time>{formatTimestamp(event.timestamp)}</time><b>{event.state.toUpperCase()} // {readable(event.metric)}</b><span>{event.targetName || event.reason || `${event.latest5m ?? 0} vs ${Math.round(event.movingAvg5m ?? 0)} baseline`}</span></div>)}{anomalies.length === 0 && <div className="empty-state">NO ANOMALIES IN RANGE</div>}</div></Panel>
        {(detail?.blocked_ports_24h?.length || detail?.blocked_hosts_24h?.length) && <Panel number="04" title="BLOCKED ENDPOINT RANKINGS" wide><Rankings detail={detail} /></Panel>}
      </div>
    </section>
  )
}

function Executive({ state, onRun }: { state: MonitoringState; onRun(action: () => Promise<unknown>, message: string): void }) {
  const narrative = useMemo(() => buildNarrative(state), [state])
  const stats = state.stats
  const targetData = stats.blocked?.targets ?? []
  return (
    <section className="monitor-page executive-page">
      <div className="section-title"><span>03</span><div><div className="eyebrow">BOARD-READY POSTURE</div><h2>Executive command view</h2></div><div className="section-actions"><button onClick={() => onRun(() => api.saveMonitoringNarrative(narrative), 'NARRATIVE SAVED')}>SAVE NARRATIVE</button><button onClick={() => onRun(() => api.exportMonitoringReportCSV(), 'REPORT EXPORTED')}>EXPORT CSV</button><button className="primary" onClick={() => window.print()}>PRINT / SAVE PDF</button></div></div>
      <div className="executive-kpis"><MetricCard label="MANAGED COVERAGE" value={`${percent((stats.workloads?.total ?? 0) - (stats.workloads?.unmanaged ?? 0), stats.workloads?.total ?? 0)}%`} detail={`${stats.workloads?.unmanaged ?? 0} unmanaged`} state="ok" /><MetricCard label="VEN EXCEPTIONS" value={(stats.ven_status?.warning?.length ?? 0) + (stats.ven_status?.error?.length ?? 0)} detail="warning + error" state="warn" /><MetricCard label="POLICY SCALE" value={number(stats.rules?.rules ?? 0)} detail={`${stats.rules?.rulesets ?? 0} rule sets`} state="ok" /><MetricCard label="BLOCKED / 24H" value={number(targetData.reduce((sum, item) => sum + item.count, 0))} detail={`${targetData.length} monitored targets`} state={targetData.some((target) => target.anomalous) ? 'warn' : 'ok'} /></div>
      <div className="executive-layout">
        <Panel number="01" title="BLOCKED TARGET RANKING"><div className="chart large"><Bar data={{ labels: targetData.map((target) => target.name), datasets: [{ label: 'Blocked flows', data: targetData.map((target) => target.count), backgroundColor: targetData.map((target) => target.anomalous ? orangeRed : amber), borderColor: amberHot, borderWidth: 1 }] }} options={chartOptions} /></div></Panel>
        <Panel number="02" title="EXECUTIVE NARRATIVE"><pre className="narrative">{narrative}</pre></Panel>
      </div>
      <Panel number="03" title="PRIORITIZED ACTION QUEUE" wide><div className="executive-actions">{actionQueue(state).map((item, index) => <div key={item}><b>{String(index + 1).padStart(2, '0')}</b><span>{item}</span></div>)}</div></Panel>
    </section>
  )
}

function Inventory({ state, onError }: { state: MonitoringState; onError(message: string): void }) {
  const [inventory, setInventory] = useState<MonitoringInventory | null>(null)
  const [policyVersion, setPolicyVersion] = useState<'active' | 'draft'>('active')
  const [selection, setSelection] = useState('workloads')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const [loading, setLoading] = useState(false)

  const pull = async (version = policyVersion) => {
    setLoading(true)
    try {
      const next = await api.refreshMonitoringInventory(version)
      setInventory(next)
    } catch (reason) {
      onError(normalizeError(reason))
      try { setInventory(await api.getMonitoringInventory()) } catch { /* retain the last visible result */ }
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    let active = true
    api.getMonitoringInventory().then((current) => {
      if (!active) return
      const reusable = current.profile.toLowerCase() === state.activeProfile.toLowerCase() &&
        current.policyVersion === policyVersion && (current.status === 'ready' || current.status === 'partial')
      if (reusable) setInventory(current)
      else void pull(policyVersion)
    }).catch((reason) => { if (active) onError(normalizeError(reason)) })
    return () => { active = false }
    // Inventory is isolated by selected PCE profile; re-opened views reuse the
    // last successful in-memory snapshot until the operator requests a pull.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state.activeProfile])

  useEffect(() => { setPage(1) }, [selection, query])
  const categories = inventory?.categories ?? []
  const selectedCategory = categories.find((category) => category.key === selection)
  const lowered = query.trim().toLowerCase()
  const workloads = (inventory?.workloads ?? []).filter((workload) => !lowered || [workload.name, workload.hostname, workload.os, workload.ipAddresses.join(' '), workload.labels.map((label) => `${label.key} ${label.value}`).join(' '), workload.rulesetNames?.join(' ')].join(' ').toLowerCase().includes(lowered))
  const objects = (selectedCategory?.items ?? []).filter((item) => !lowered || [item.name, item.description, item.type, Object.entries(item.details ?? {}).flat().join(' ')].join(' ').toLowerCase().includes(lowered))
  const pageSize = 50
  const resultCount = selection === 'workloads' ? workloads.length : objects.length
  const pageCount = Math.max(1, Math.ceil(resultCount / pageSize))
  const safePage = Math.min(page, pageCount)
  const visibleWorkloads = workloads.slice((safePage - 1) * pageSize, safePage * pageSize)
  const visibleObjects = objects.slice((safePage - 1) * pageSize, safePage * pageSize)

  const changePolicyVersion = (version: 'active' | 'draft') => {
    setPolicyVersion(version)
    setInventory(null)
    setSelection('workloads')
    void pull(version)
  }

  return (
    <section className="monitor-page inventory-page">
      <div className="section-title"><span>04</span><div><div className="eyebrow">PCE OBJECT CATALOG</div><h2>Inventory</h2></div><div className="section-actions inventory-actions"><label>POLICY VERSION<select aria-label="Inventory policy version" value={policyVersion} disabled={loading} onChange={(event) => changePolicyVersion(event.target.value as 'active' | 'draft')}><option value="active">ACTIVE</option><option value="draft">DRAFT</option></select></label><button className="primary" disabled={loading || state.status === 'paused'} onClick={() => void pull()}>{loading ? 'PULLING FROM PCE...' : 'PULL INVENTORY'}</button></div></div>
      <div className={`inventory-banner ${inventory?.status ?? 'idle'}`}><b>{(inventory?.status ?? 'idle').toUpperCase()}</b><span>{inventory?.message ?? 'Preparing inventory channel'}</span><time>UPDATED {formatTimestamp(inventory?.lastUpdated)}</time></div>
      <div className="inventory-layout">
        <aside className="inventory-categories panel-frame" aria-label="Inventory object types">
          <button className={selection === 'workloads' ? 'active' : ''} onClick={() => setSelection('workloads')}><span>WORKLOADS</span><b>{number(inventory?.workloads?.length ?? 0)}</b><i>{inventory?.workloads?.length || inventory?.status === 'ready' || inventory?.status === 'partial' ? 'AVAILABLE' : 'AWAITING PULL'}</i></button>
          {categories.map((category) => <button key={category.key} className={selection === category.key ? 'active' : ''} onClick={() => setSelection(category.key)}><span>{category.name.toUpperCase()}</span><b>{number(category.count)}</b><i className={category.status.success ? 'ok' : 'error'}>{category.status.success ? 'AVAILABLE' : 'UNAVAILABLE'}</i></button>)}
        </aside>
        <div className="inventory-results panel-frame">
          <div className="inventory-results-head"><div><div className="eyebrow">{selection === 'workloads' ? 'COMPUTE INVENTORY' : 'POLICY / ADMIN OBJECTS'}</div><h3>{selection === 'workloads' ? 'Workloads' : selectedCategory?.name ?? 'Select an object type'}</h3></div><label>FILTER<input aria-label="Filter inventory" value={query} placeholder="NAME, LABEL, IP, OS, RULE SET..." onChange={(event) => setQuery(event.target.value)} /></label><b>{number(resultCount)} RECORDS</b></div>
          {selection === 'workloads' ? <WorkloadInventoryTable workloads={visibleWorkloads} /> : <ObjectInventoryTable category={selectedCategory} objects={visibleObjects} />}
          <div className="inventory-pagination"><span>SHOWING {resultCount ? (safePage - 1) * pageSize + 1 : 0}-{Math.min(safePage * pageSize, resultCount)} OF {resultCount}</span><div><button disabled={safePage <= 1} onClick={() => setPage((current) => Math.max(1, current - 1))}>PREV</button><b>PAGE {safePage} / {pageCount}</b><button disabled={safePage >= pageCount} onClick={() => setPage((current) => Math.min(pageCount, current + 1))}>NEXT</button></div></div>
        </div>
      </div>
      <div className="inventory-footnote">RULE-SET ASSOCIATION COUNTS UNIQUE {policyVersion.toUpperCase()} RULE SETS WHOSE LABEL-BASED SCOPE MATCHES THE WORKLOAD. LABEL GROUPS ARE EXPANDED BEFORE MATCHING.</div>
    </section>
  )
}

function WorkloadInventoryTable({ workloads }: { workloads: MonitoringInventory['workloads'] }) {
  return <div className="inventory-table-wrap"><table className="inventory-table"><thead><tr><th>NAME</th><th>HOSTNAME</th><th>LABELS</th><th>IP ADDRESS(S)</th><th>OS</th><th>PAIRED / CREATED</th><th>RULE SETS</th></tr></thead><tbody>{workloads.map((workload) => <tr key={workload.href || `${workload.hostname}:${workload.name}`}><td><strong>{workload.name || '—'}</strong><small>{workload.managed ? `MANAGED / ${readable(workload.enforcementMode)}` : 'UNMANAGED'}</small></td><td>{workload.hostname || '—'}</td><td><div className="inventory-labels">{workload.labels.length ? workload.labels.map((label) => <span key={label.href || `${label.key}:${label.value}`}><i>{label.key || 'label'}</i>{label.value || label.href}</span>) : <em>NO LABELS</em>}</div></td><td><div className="inventory-addresses">{workload.ipAddresses.length ? workload.ipAddresses.map((address) => <code key={address}>{address}</code>) : '—'}</div></td><td>{workload.os || '—'}</td><td><span className={`lifecycle ${workload.lifecycleKind}`}>{workload.lifecycleKind.toUpperCase()}</span>{formatTimestamp(workload.lifecycleAt)}</td><td><strong className="ruleset-count" title={workload.rulesetNames?.join('\n') || 'No matching label-scoped rule sets'}>{number(workload.rulesetCount)}</strong><small>{workload.rulesetCount === 1 ? 'RULE SET' : 'RULE SETS'}</small></td></tr>)}{workloads.length === 0 && <tr><td colSpan={7} className="empty-state">NO WORKLOADS MATCH THE CURRENT FILTER</td></tr>}</tbody></table></div>
}

function ObjectInventoryTable({ category, objects }: { category?: MonitoringInventoryCategory; objects: MonitoringInventoryCategory['items'] }) {
  if (category && !category.status.success) return <div className="inventory-category-error"><b>COLLECTION UNAVAILABLE</b><span>{category.status.error || 'The PCE did not return this object type.'}</span></div>
  return <div className="inventory-table-wrap"><table className="inventory-table object-table"><thead><tr><th>NAME</th><th>TYPE</th><th>DESCRIPTION</th><th>DETAILS</th><th>CREATED</th><th>UPDATED</th></tr></thead><tbody>{objects.map((item) => <tr key={item.href || `${item.type}:${item.name}`}><td><strong>{item.name}</strong><small>{item.href}</small></td><td>{item.type}</td><td>{item.description || '—'}</td><td>{Object.entries(item.details ?? {}).map(([key, value]) => <span className="object-detail" key={key}>{readable(key)}: <b>{value}</b></span>)}</td><td>{formatTimestamp(item.createdAt)}</td><td>{formatTimestamp(item.updatedAt)}</td></tr>)}{objects.length === 0 && <tr><td colSpan={6} className="empty-state">NO OBJECTS MATCH THE CURRENT FILTER</td></tr>}</tbody></table></div>
}

function Settings({ state, onRun, onError }: { state: MonitoringState; onRun(action: () => Promise<unknown>, message: string): void; onError(message: string): void }) {
  const [settings, setSettings] = useState<MonitoringSettings>(state.settings)
  const [targets, setTargets] = useState(formatTargets(state.settings.trafficTargets))
  const [exclusions, setExclusions] = useState(formatTargets(state.settings.sourceExclusions))
  const [webhookUrl, setWebhookUrl] = useState('')
  const [dailyUrl, setDailyUrl] = useState('')
  const [clearWebhook, setClearWebhook] = useState(false)
  const [clearDaily, setClearDaily] = useState(false)
  useEffect(() => { setSettings(state.settings); setTargets(formatTargets(state.settings.trafficTargets)); setExclusions(formatTargets(state.settings.sourceExclusions)) }, [state.activeProfile, state.settings])
  const update = <K extends keyof MonitoringSettings>(key: K, value: MonitoringSettings[K]) => setSettings((current) => ({ ...current, [key]: value }))
  const save = () => {
    const trafficTargets = parseTargets(targets)
    if (!trafficTargets.length) { onError('At least one traffic target is required.'); return }
    onRun(() => api.saveMonitoringSettings({ settings: { ...settings, trafficTargets, sourceExclusions: parseTargets(exclusions) }, webhookUrl, clearWebhookUrl: clearWebhook, dailySummaryWebhookUrl: dailyUrl, clearDailySummaryWebhookUrl: clearDaily }), 'MONITORING SETTINGS SAVED')
    setWebhookUrl(''); setDailyUrl(''); setClearWebhook(false); setClearDaily(false)
  }
  return (
    <section className="monitor-page settings-page">
      <div className="section-title"><span>05</span><div><div className="eyebrow">COLLECTOR ADMINISTRATION</div><h2>Monitoring settings</h2></div><button className="primary" onClick={save}>SAVE PROFILE SETTINGS</button></div>
      <div className="settings-grid">
        <Panel number="01" title="TARGETS & EXCLUSIONS"><SettingsText label="TRAFFIC TARGETS" help="One per line: name | kind. Kind may be auto, label_group, label, workload, or ip_list." value={targets} onChange={setTargets} /><SettingsText label="SOURCE EXCLUSIONS" help="Optional. Uses the same name | kind format." value={exclusions} onChange={setExclusions} /></Panel>
        <Panel number="02" title="RETENTION & API"><div className="settings-fields">
          <NumberField label="HISTORY DAYS" value={settings.historyDays} min={7} max={3650} onChange={(value) => update('historyDays', value)} />
          <NumberField label="API MAX RPM" value={settings.apiMaxRPM} min={30} max={5000} onChange={(value) => update('apiMaxRPM', value)} />
          <SelectField label="ROLLING DEDUPE" value={settings.blockedRollingDedupeBackend} options={['sqlite', 'memory']} onChange={(value) => update('blockedRollingDedupeBackend', value)} />
          <SelectField label="HOST RETENTION" value={settings.blockedHostRetentionMode} options={['rolling_24h_plus_daily', 'rolling_24h_only', 'daily_only']} onChange={(value) => update('blockedHostRetentionMode', value)} />
          <TextField label="IANA TIMEZONE (BLANK = LOCAL)" value={settings.timezone} onChange={(value) => update('timezone', value)} />
          <Toggle label="PORT DAILY HISTORY" checked={settings.blockedPortDailyEnabled} onChange={(value) => update('blockedPortDailyEnabled', value)} />
          <Toggle label="HOST METRICS" checked={settings.blockedHostMetricsEnabled} onChange={(value) => update('blockedHostMetricsEnabled', value)} />
          <Toggle label="POLICY METRICS" checked={settings.rulesMetricsEnabled} onChange={(value) => update('rulesMetricsEnabled', value)} />
          <Toggle label="DIAGNOSTICS" checked={settings.diagnosticsEnabled} onChange={(value) => update('diagnosticsEnabled', value)} />
        </div></Panel>
        <Panel number="03" title="ANOMALY POLICY"><div className="settings-fields">
          <NumberField label="BLOCKED MA POINTS" value={settings.blockedMAWindow} min={2} max={288} onChange={(value) => update('blockedMAWindow', value)} />
          <NumberField label="BLOCKED THRESHOLD %" value={settings.blockedAnomalyPct} min={1} max={1000} onChange={(value) => update('blockedAnomalyPct', value)} />
          <SelectField label="BLOCKED BASELINE" value={settings.blockedAnomalyBaseline} options={['daily', '5m']} onChange={(value) => update('blockedAnomalyBaseline', value)} />
          <NumberField label="BLOCKED BASELINE DAYS" value={settings.blockedAnomalyDays} min={1} max={90} onChange={(value) => update('blockedAnomalyDays', value)} />
          <NumberField label="MINIMUM COVERAGE %" value={settings.blockedAnomalyMinCoveragePct} min={1} max={100} onChange={(value) => update('blockedAnomalyMinCoveragePct', value)} />
          <NumberField label="VEN MA POINTS" value={settings.venMAWindow} min={2} max={288} onChange={(value) => update('venMAWindow', value)} />
          <NumberField label="VEN THRESHOLD %" value={settings.venAnomalyPct} min={1} max={1000} onChange={(value) => update('venAnomalyPct', value)} />
          <SelectField label="VEN BASELINE" value={settings.venAnomalyBaseline} options={['5m', 'daily']} onChange={(value) => update('venAnomalyBaseline', value)} />
          <NumberField label="VEN BASELINE DAYS" value={settings.venAnomalyDays} min={1} max={90} onChange={(value) => update('venAnomalyDays', value)} />
          <NumberField label="TAMPERING MA POINTS" value={settings.tamperingMAWindow} min={2} max={288} onChange={(value) => update('tamperingMAWindow', value)} />
          <NumberField label="TAMPERING THRESHOLD %" value={settings.tamperingAnomalyPct} min={1} max={1000} onChange={(value) => update('tamperingAnomalyPct', value)} />
          <SelectField label="TAMPERING BASELINE" value={settings.tamperingAnomalyBaseline} options={['daily', '5m']} onChange={(value) => update('tamperingAnomalyBaseline', value)} />
        </div></Panel>
        <Panel number="04" title="ENCRYPTED WEBHOOKS"><div className="settings-fields">
          <Toggle label="ANOMALY WEBHOOK" checked={settings.webhookEnabled} onChange={(value) => update('webhookEnabled', value)} />
          <SelectField label="PROVIDER" value={settings.webhookProvider} options={['generic', 'slack', 'teams']} onChange={(value) => update('webhookProvider', value)} />
          <SecretField label={settings.webhookUrlSet ? 'REPLACE ANOMALY URL (VAULTED)' : 'ANOMALY URL (VAULTED)'} value={webhookUrl} onChange={setWebhookUrl} />
          {settings.webhookUrlSet && <Toggle label="CLEAR STORED ANOMALY URL" checked={clearWebhook} onChange={setClearWebhook} />}
          <TextField label="SLACK CHANNEL" value={settings.webhookSlackChannel} onChange={(value) => update('webhookSlackChannel', value)} />
          <TextField label="SLACK USERNAME" value={settings.webhookSlackUsername} onChange={(value) => update('webhookSlackUsername', value)} />
          <TextField label="SLACK ICON EMOJI" value={settings.webhookSlackIconEmoji} onChange={(value) => update('webhookSlackIconEmoji', value)} />
          <TextField label="TEAMS TITLE PREFIX" value={settings.webhookTeamsTitlePrefix} onChange={(value) => update('webhookTeamsTitlePrefix', value)} />
          <Toggle label="DAILY SUMMARY" checked={settings.dailySummaryWebhookEnabled} onChange={(value) => update('dailySummaryWebhookEnabled', value)} />
          <SelectField label="DAILY PROVIDER" value={settings.dailySummaryWebhookProvider} options={['generic', 'slack', 'teams']} onChange={(value) => update('dailySummaryWebhookProvider', value)} />
          <SecretField label={settings.dailySummaryWebhookUrlSet ? 'REPLACE DAILY URL (VAULTED)' : 'DAILY URL (VAULTED)'} value={dailyUrl} onChange={setDailyUrl} />
          {settings.dailySummaryWebhookUrlSet && <Toggle label="CLEAR STORED DAILY URL" checked={clearDaily} onChange={setClearDaily} />}
          <TextField label="DAILY SLACK CHANNEL" value={settings.dailySummarySlackChannel} onChange={(value) => update('dailySummarySlackChannel', value)} />
          <TextField label="DAILY SLACK USERNAME" value={settings.dailySummarySlackUsername} onChange={(value) => update('dailySummarySlackUsername', value)} />
          <TextField label="DAILY SLACK ICON" value={settings.dailySummarySlackIconEmoji} onChange={(value) => update('dailySummarySlackIconEmoji', value)} />
          <TextField label="DAILY TEAMS TITLE" value={settings.dailySummaryTeamsTitlePrefix} onChange={(value) => update('dailySummaryTeamsTitlePrefix', value)} />
          <button onClick={() => onRun(() => api.testMonitoringWebhooks(), 'WEBHOOK TEST SENT')}>TEST ENABLED WEBHOOKS</button>
        </div></Panel>
        <Panel number="05" title="RECONCILIATION"><div className="reconcile-row"><div><b>BLOCKED TRAFFIC HISTORY</b><small>{reconcileText(state.blockedReconcile)}</small></div><button disabled={state.blockedReconcile.running} onClick={() => onRun(() => api.startMonitoringBlockedReconcile(), 'BLOCKED RECONCILIATION STARTED')}>{state.blockedReconcile.running ? 'RUNNING...' : 'START FULL RECONCILE'}</button></div><div className="reconcile-row"><div><b>TAMPERING HISTORY</b><small>{reconcileText(state.tamperingReconcile)}</small></div><button disabled={state.tamperingReconcile.running} onClick={() => onRun(() => api.startMonitoringTamperingReconcile(), 'TAMPERING RECONCILIATION STARTED')}>{state.tamperingReconcile.running ? 'RUNNING...' : 'START RECONCILE'}</button></div><button onClick={() => onRun(() => api.refreshMonitoringPolicy(), 'POLICY METRICS REFRESHED')}>REFRESH POLICY METRICS</button></Panel>
      </div>
    </section>
  )
}

function ConfigurationRequired({ onOpenProfiles }: { onOpenProfiles(): void }) { return <div className="configuration-required panel-frame"><div className="collector-orb config_required"><span /></div><div className="eyebrow">MONITORING CHANNEL OFFLINE</div><h2>Vaulted PCE credentials required</h2><p>Add a PCE profile in the shared profile manager, or select an existing profile with a vaulted API secret.</p><button className="primary" onClick={onOpenProfiles}>OPEN PROFILE MANAGER</button></div> }
function Panel({ number: id, title, children, wide = false }: { number: string; title: string; children: React.ReactNode; wide?: boolean }) { return <section className={`monitor-panel panel-frame ${wide ? 'wide' : ''}`}><div className="panel-heading"><span>{id}</span>{title}</div>{children}</section> }
function MetricCard({ label, value, detail, state, onClick }: { label: string; value: string | number; detail: string; state: string; onClick?(): void }) { const Tag = onClick ? 'button' : 'div'; return <Tag className={`metric-card ${state}`} onClick={onClick}><span>{label}</span><strong>{typeof value === 'number' ? number(value) : value}</strong><small>{detail}</small><i /></Tag> }
function Pipeline({ label, status, partial, disabled }: { label: string; status?: { success: boolean; error?: string }; partial?: boolean; disabled?: boolean }) { const mode = disabled ? 'disabled' : status?.success && !partial ? 'online' : status?.success ? 'partial' : 'failed'; return <div className={`pipeline ${mode}`}><i /><span>{label}<small>{disabled ? 'DISABLED' : status?.error || (partial ? 'PARTIAL SUCCESS' : status?.success ? 'ONLINE' : 'AWAITING DATA')}</small></span><b>{mode.toUpperCase()}</b></div> }
function StatusTag({ label, value, state = '' }: { label: string; value: string; state?: string }) { return <div className={`status-tag ${state}`}><span>{label}</span><b>{value}</b></div> }
function Definition({ label, value }: { label: string; value: string }) { return <div className="definition"><span>{label}</span><b>{value}</b></div> }
function ActionItem({ state, text }: { state: string; text: string }) { return <div className={`action-item ${state}`}><i /><span>{text}</span><b>{state.toUpperCase()}</b></div> }
function Rankings({ detail }: { detail: MonitoringDrilldown }) { return <div className="rankings"><div><h3>PORTS / 24H</h3>{(detail.blocked_ports_24h ?? []).slice(0, 12).map((item) => <p key={item.key}><span>{item.key}</span><b>{number(item.count)}</b></p>)}</div><div><h3>HOSTS / 24H</h3>{(detail.blocked_hosts_24h ?? []).slice(0, 12).map((item) => <p key={item.hostname}><span>{item.hostname}</span><b>IN {number(item.inbound)} / OUT {number(item.outbound)}</b></p>)}</div></div> }
function SettingsText({ label, help, value, onChange }: { label: string; help: string; value: string; onChange(value: string): void }) { return <label className="settings-text"><span>{label}</span><small>{help}</small><textarea value={value} onChange={(event) => onChange(event.target.value)} /></label> }
function NumberField({ label, value, min, max, onChange }: { label: string; value: number; min: number; max: number; onChange(value: number): void }) { return <label className="setting-field"><span>{label}</span><input type="number" value={value} min={min} max={max} onChange={(event) => onChange(Number(event.target.value))} /></label> }
function Toggle({ label, checked, onChange }: { label: string; checked: boolean; onChange(value: boolean): void }) { return <label className="monitor-toggle"><input type="checkbox" checked={checked} onChange={(event) => onChange(event.target.checked)} /><i /><span>{label}</span></label> }
function SelectField({ label, value, options, onChange }: { label: string; value: string; options: string[]; onChange(value: string): void }) { return <label className="setting-field"><span>{label}</span><select value={value} onChange={(event) => onChange(event.target.value)}>{options.map((option) => <option key={option}>{option}</option>)}</select></label> }
function TextField({ label, value, onChange }: { label: string; value: string; onChange(value: string): void }) { return <label className="setting-field"><span>{label}</span><input value={value} onChange={(event) => onChange(event.target.value)} /></label> }
function SecretField({ label, value, onChange }: { label: string; value: string; onChange(value: string): void }) { return <label className="setting-field"><span>{label}</span><input type="password" value={value} placeholder="LEAVE BLANK TO KEEP CURRENT" autoComplete="off" onChange={(event) => onChange(event.target.value)} /></label> }

function lineData(points: TrendPoint[], label: string) { return { labels: points.map((point) => new Date(point.timestamp).toLocaleString([], { month: 'short', day: '2-digit', hour: '2-digit', minute: '2-digit' })), datasets: [{ label, data: points.map((point) => point.value), borderColor: amberHot, backgroundColor: 'rgba(255,159,28,.13)', fill: true, pointRadius: points.length > 50 ? 0 : 2, tension: .24 }] } }
function formatTargets(targets: Array<{ name: string; kind: string }>) { return (targets ?? []).map((target) => `${target.name} | ${target.kind || 'auto'}`).join('\n') }
function parseTargets(value: string) { return value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean).map((line) => { const [name, kind = 'auto'] = line.split('|').map((part) => part.trim()); return { name, kind } }) }
function formatTimestamp(value?: string) { if (!value || value.startsWith('0001-')) return 'PENDING'; const date = new Date(value); return Number.isNaN(date.getTime()) ? 'PENDING' : date.toLocaleString([], { month: 'short', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' }).toUpperCase() }
function readable(value?: string) { return (value || 'pending').replaceAll('_', ' ').toUpperCase() }
function number(value: number) { return new Intl.NumberFormat().format(value || 0) }
function percent(part: number, total: number) { return total > 0 ? Math.round(part / total * 100) : 0 }
function reconcileText(value: { running: boolean; updated?: number; failed?: number; message?: string }) { return value.running ? 'IN PROGRESS' : value.message || `${value.updated ?? 0} updated / ${value.failed ?? 0} failed` }
function normalizeError(reason: unknown) { if (reason instanceof Error) return reason.message; if (typeof reason === 'string') return reason; try { return JSON.stringify(reason) } catch { return 'Unknown monitoring error' } }
function actionQueue(state: MonitoringState) { const stats = state.stats; const items: string[] = []; if ((stats.tampering?.count ?? 0) > 0) items.push(`Investigate ${stats.tampering.count} workload tampering events.`); const ven = (stats.ven_status?.warning?.length ?? 0) + (stats.ven_status?.error?.length ?? 0); if (ven) items.push(`Triage ${ven} VEN health exceptions and restore coverage.`); for (const target of stats.blocked?.targets ?? []) if (target.anomalous) items.push(`Review blocked-traffic anomaly for ${target.name}: ${number(target.latest_5m ?? 0)} events in the latest window.`); if ((stats.workloads?.unmanaged ?? 0) > 0) items.push(`Prioritize onboarding for ${stats.workloads.unmanaged} unmanaged workloads.`); return items.length ? items : ['No immediate posture exceptions. Continue normal five-minute collection.'] }
function buildNarrative(state: MonitoringState) { const stats = state.stats; const targetTotal = (stats.blocked?.targets ?? []).reduce((sum, target) => sum + target.count, 0); const managed = (stats.workloads?.total ?? 0) - (stats.workloads?.unmanaged ?? 0); return `ILLUMIO OPERATIONS CONSOLE // EXECUTIVE SUMMARY\nPCE profile: ${state.activeProfile}\nGenerated: ${new Date().toLocaleString()}\n\nThe monitored estate contains ${number(stats.workloads?.total ?? 0)} workloads with ${percent(managed, stats.workloads?.total ?? 0)}% managed coverage. Current telemetry reports ${(stats.ven_status?.warning?.length ?? 0) + (stats.ven_status?.error?.length ?? 0) + (stats.ven_status?.suspended?.length ?? 0)} VEN health exceptions and ${stats.tampering?.count ?? 0} tampering events.\n\nAcross ${(stats.blocked?.targets ?? []).length} configured traffic targets, the rolling 24-hour view contains ${number(targetTotal)} blocked connections. ${(stats.blocked?.targets ?? []).filter((target) => target.anomalous).length} targets are above their configured anomaly thresholds. Policy inventory contains ${number(stats.rules?.rules ?? 0)} rules in ${number(stats.rules?.rulesets ?? 0)} rule sets.\n\nPriority actions:\n${actionQueue(state).map((item, index) => `${index + 1}. ${item}`).join('\n')}` }
