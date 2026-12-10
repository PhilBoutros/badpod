import type { BadKind, BadState, PodStatus } from './types'

/** "5s", "3m 12s", "2h 4m" between an ISO time and now (ms). "—" if missing. */
export function since(iso: string | undefined, now: number): string {
  if (!iso) return '—'
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000))
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m ${s % 60}s`
  return `${Math.floor(m / 60)}h ${m % 60}m`
}

/** "12s", "3m 5s" from now (ms) until an ISO time; "now" once it has passed. */
export function until(iso: string, now: number): string {
  if (Date.parse(iso) - now < 500) return 'now'
  return since(new Date(now).toISOString(), Date.parse(iso))
}

/**
 * Milliseconds in a Go duration string such as "1h30m", "250ms" or "1.5s".
 * For a range like "10s-30s", its low end: the shortest it can be.
 */
export function durationMs(d: string | undefined): number | undefined {
  if (!d) return undefined
  d = d.split('-')[0]
  const unit: Record<string, number> = { h: 3_600_000, m: 60_000, s: 1000, ms: 1, us: 0.001, 'µs': 0.001, ns: 0.000001 }
  let total = 0
  for (const [, n, u] of d.matchAll(/([\d.]+)(h|ms|m|s|us|µs|ns)/g)) total += parseFloat(n) * unit[u]
  return total
}

/** Countdowns are skipped for intervals and durations this short. */
export const MIN_COUNTDOWN_MS = 2000

/**
 * Shortens Go duration strings: "30h0m0s" → "30h", "5m0s" → "5m", "1m30s"
 * stays. A range is shortened at each end and shown with an en dash:
 * "10s-1m0s" → "10s–1m".
 */
export function shortDuration(d: string | undefined): string | undefined {
  if (!d) return d
  const short = (x: string) => x.replace(/(\d+[hm])0s$/, '$1').replace(/(\d+h)0m$/, '$1')
  return d.split('-').map(short).join('–')
}

/** Skeleton preset classes for each pod status. */
export const podStatusClass: Record<PodStatus, string> = {
  active: 'preset-filled-success-500',
  stale: 'preset-filled-warning-500',
  crashed: 'preset-filled-error-500',
  terminated: 'preset-filled-surface-500',
}

/** Sub-title for each kind of bad. */
export const badKindLabel: Record<BadKind, string> = {
  timed: 'Timed Bad',
  oneshot: 'One-Shot Bad',
  startup: 'Startup Bad',
}

export const badStateLabel: Record<BadState, string> = {
  bad: 'Bad now',
  idle: 'Waiting',
  done: 'Done',
  misconfigured: 'Misconfigured',
}

export const badStateClass: Record<BadState, string> = {
  bad: 'preset-filled-error-500',
  idle: 'preset-tonal-surface',
  done: 'preset-outlined-surface-500',
  misconfigured: 'preset-filled-warning-500',
}

/** One config setting, ready to show as a name/value row. */
export interface ConfigItem {
  name: string
  value: string
}

/** Display names, keyed by lower-case config key. */
const configNames: Record<string, string> = {
  cpu: 'CPU',
  memory: 'Memory',
  exitcode: 'Exit code',
  message: 'Message',
}

/** Percent keys show as the resource they're a share of, e.g. "CPU 90% of limit". */
const percentKeys: Record<string, { name: string; of: string }> = {
  percentcpurequest: { name: 'CPU', of: 'request' },
  percentcpulimit: { name: 'CPU', of: 'limit' },
  percentmemoryrequest: { name: 'Memory', of: 'request' },
  percentmemorylimit: { name: 'Memory', of: 'limit' },
}

/**
 * Turn a bad's config map into name/value rows, e.g.
 * { cpu: '500m' } → [{ name: 'CPU', value: '500m' }] and
 * { percentCpuLimit: 90 } → [{ name: 'CPU', value: '90% of limit' }].
 * Keys match case-insensitively (BadPod sends them lower-case).
 */
export function configItems(config: Record<string, unknown> | undefined): ConfigItem[] {
  if (!config) return []
  return Object.entries(config).map(([key, value]) => {
    const k = key.toLowerCase()
    const pct = percentKeys[k]
    if (pct) return { name: pct.name, value: `${value}% of ${pct.of}` }
    return { name: configNames[k] ?? key, value: `${value}` }
  })
}
