// Shapes of the dashboard API. These mirror the Go types in
// internal/badpod/events, internal/dashboard/pods and internal/dashboard/server.

export type EventType =
  | 'hello'
  | 'heartbeat'
  | 'goodbye'
  | 'crashing'
  | 'bad.started'
  | 'bad.extended'
  | 'bad.stopped'

export type PodStatus = 'active' | 'stale' | 'crashed' | 'terminated'

export interface PodInfo {
  name: string
  namespace?: string
  node?: string
  ip?: string
}

export interface BadInfo {
  name: string
  displayName: string
  kind: 'normal' | 'startup'
  chance: number
  interval?: string
  duration?: string
  badCount: number
  badLimit: number
  chanceCount: number
  chanceLimit: number
}

/** A BadPod event as the dashboard re-broadcasts it (SSE event "badpod"). */
export interface BadpodEvent {
  type: EventType
  time: string
  pod: PodInfo
  bad?: BadInfo
  exitCode?: number
  seq: number
  receivedAt: string
  podStatus: PodStatus
}

export interface Pod {
  name: string
  namespace?: string
  node?: string
  ip?: string
  status: PodStatus
  firstSeen: string
  lastSeen: string
  restarts: number
  exitCode?: number
  activeBads: BadInfo[]
}

export interface ClusterInfo {
  kubernetesVersion?: string
  error?: string
}

/** First message on every stream (SSE event "snapshot"). */
export interface Snapshot {
  cluster: ClusterInfo
  pods: Pod[]
}
