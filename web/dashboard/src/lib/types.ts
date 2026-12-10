// Shapes of the dashboard API. These mirror the Go types in
// internal/badpod/events, internal/dashboard/pods and internal/dashboard/server.

export type PodStatus = 'active' | 'stale' | 'crashed' | 'terminated'

/**
 * bad: misbehaving now · idle: enabled, waiting for its chance · done: hit a
 * limit or finished · misconfigured: its settings were rejected (see
 * configError), so it is off.
 */
export type BadState = 'bad' | 'idle' | 'done' | 'misconfigured'

/** timed: bad for a duration · oneshot: does one thing per hit · startup: rolls once at startup. */
export type BadKind = 'timed' | 'oneshot' | 'startup'

/** One enabled bad on one pod. */
export interface BadInfo {
  name: string
  displayName: string
  kind: BadKind
  chance: number
  /**
   * Go duration string, e.g. "10s" or "30h0m0s". Only sent for kinds that use
   * it. duration may also be a range, "10s-30s", picked from for each spell.
   */
  interval?: string
  duration?: string
  badCount: number
  badLimit: number
  chanceCount: number
  chanceLimit: number
  state: BadState
  /** Why the bad can't run, when state is "misconfigured": rejected settings, or a failed check (e.g. no cgroup). */
  configError?: string
  /** The bad's config. BadPod sends keys lower-case (viper), e.g. "exitcode". */
  config?: Record<string, string | number | boolean>
  lastStarted?: string
  lastStopped?: string
  /** When a waiting bad next rolls its chance. */
  nextChance?: string
  /** When a bad that is misbehaving stops. A hit while bad moves it later. */
  badUntil?: string
}

export interface Pod {
  name: string
  namespace?: string
  node?: string
  ip?: string
  /** BadPod version, e.g. "v1.0.2-9-g1a2b3c4". */
  version?: string
  /** When the BadPod container started. */
  startedAt?: string
  status: PodStatus
  firstSeen: string
  lastSeen: string
  restarts: number
  exitCode?: number
  /** Every enabled bad, sorted by name. */
  bads: BadInfo[]
}

export interface ClusterInfo {
  kubernetesVersion?: string
  clusterName?: string
  namespace?: string
  /** Distinct nodes the BadPods run on. */
  nodes?: number
  dashboardVersion?: string
  /** Why the Kubernetes version is missing. */
  error?: string
}

/** First message on every stream (SSE event "snapshot"). */
export interface Snapshot {
  cluster: ClusterInfo
  pods: Pod[]
}

export type ConnectionState = 'connecting' | 'connected' | 'reconnecting'
