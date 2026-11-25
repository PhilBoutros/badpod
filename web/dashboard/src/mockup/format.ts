import type { PodStatus } from '../lib/types'
import type { BadState } from './fixtures'

/** "5s", "3m 12s", "2h 4m" between an ISO time and now (ms). */
export function since(iso: string, now: number): string {
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000))
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m ${s % 60}s`
  return `${Math.floor(m / 60)}h ${m % 60}m`
}

/** Skeleton preset classes for each pod status. */
export const podStatusClass: Record<PodStatus, string> = {
  active: 'preset-filled-success-500',
  stale: 'preset-filled-warning-500',
  crashed: 'preset-filled-error-500',
  terminated: 'preset-filled-surface-500',
}

export const badStateLabel: Record<BadState, string> = {
  bad: 'Bad now',
  idle: 'Waiting',
  done: 'Done',
}

export const badStateClass: Record<BadState, string> = {
  bad: 'preset-filled-error-500',
  idle: 'preset-tonal-surface',
  done: 'preset-outlined-surface-500',
}

/** One config setting, ready to show as a name/value row. */
export interface ConfigItem {
  name: string
  value: string
}

/** Units suffixes BadPod accepts (M = millicores, %L / %R = share of limit / request). */
function withUnits(value: string | number, units: string | number | undefined): string {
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

const configNames: Record<string, string> = {
  cpu: 'CPU',
  memory: 'Memory',
  exitCode: 'Exit code',
  message: 'Message',
}

/**
 * Turn a bad's config map into name/value rows, e.g.
 * { cpu: 500, cpuUnits: 'M' } → [{ name: 'CPU', value: '500m' }].
 * `<key>Units` entries are folded into their value.
 */
export function configItems(config: Record<string, string | number>): ConfigItem[] {
  return Object.entries(config)
    .filter(([key]) => !key.endsWith('Units'))
    .map(([key, value]) => ({
      name: configNames[key] ?? key,
      value: withUnits(value, config[`${key}Units`]),
    }))
}
