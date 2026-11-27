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

/** Milliseconds in a Go duration string such as "1h30m", "250ms" or "1.5s". */
export function durationMs(d: string | undefined): number | undefined {
  if (!d) return undefined
  const unit: Record<string, number> = { h: 3_600_000, m: 60_000, s: 1000, ms: 1, us: 0.001, 'µs': 0.001, ns: 0.000001 }
  let total = 0
  for (const [, n, u] of d.matchAll(/([\d.]+)(h|ms|m|s|us|µs|ns)/g)) total += parseFloat(n) * unit[u]
  return total
}

/** Countdowns are skipped for intervals and durations this short. */
export const MIN_COUNTDOWN_MS = 2000

/** Shortens Go duration strings: "30h0m0s" → "30h", "5m0s" → "5m", "1m30s" stays. */
export function shortDuration(d: string | undefined): string | undefined {
  if (!d) return d
  return d.replace(/(\d+[hm])0s$/, '$1').replace(/(\d+h)0m$/, '$1')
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

/** Units suffixes BadPod accepts (M = millicores, %L / %R = share of limit / request). */
function withUnits(value: unknown, units: unknown): string {
  switch (units) {
    case undefined:
    case '':
      return `${value}`
    case 'M':
      return `${value}m`
    case '%L':
      return `${value}% of limit`
    case '%R':
      return `${value}% of request`
    default:
      return `${value} ${units}`
  }
}

/** Display names, keyed by lower-case config key. */
const configNames: Record<string, string> = {
  cpu: 'CPU',
  memory: 'Memory',
  exitcode: 'Exit code',
  message: 'Message',
  percentoftotal: 'Percent of total',
}

/**
 * Turn a bad's config map into name/value rows, e.g.
 * { cpu: 500, cpuUnits: 'M' } → [{ name: 'CPU', value: '500m' }].
 * Keys match case-insensitively (BadPod sends them lower-case), and
 * `<key>Units` entries are folded into their value.
 */
export function configItems(config: Record<string, unknown> | undefined): ConfigItem[] {
  if (!config) return []
  const lower = new Map(Object.entries(config).map(([k, v]) => [k.toLowerCase(), v]))
  return [...lower]
    .filter(([key]) => !key.endsWith('units'))
    .map(([key, value]) => ({
      name: configNames[key] ?? key,
      value: withUnits(value, lower.get(`${key}units`)),
    }))
}
