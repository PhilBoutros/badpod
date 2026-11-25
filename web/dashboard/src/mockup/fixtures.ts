// Fake data for the dashboard mockup. Edit freely: the page hot-reloads.
//
// The Mock* types extend the live API types (src/lib/types.ts) with what the
// design needs but BadPod does not report yet: every enabled bad with its
// config and state, versions, and container start time.

import type { BadInfo, ClusterInfo, Pod } from '../lib/types'

/** bad: misbehaving now · idle: enabled, waiting for its chance · done: hit a limit or finished. */
export type BadState = 'bad' | 'idle' | 'done'

export interface MockBad extends BadInfo {
  state: BadState
  config: Record<string, string | number>
  lastStarted?: string
  lastStopped?: string
}

export interface MockPod extends Omit<Pod, 'activeBads'> {
  startedAt: string
  badpodVersion: string
  bads: MockBad[]
}

export interface MockCluster extends ClusterInfo {
  clusterName: string
  nodes: number
  runtime: string
  namespace: string
}

export interface MockVersions {
  badpod: string
  dashboard: string
}

/** An ISO timestamp `s` seconds before the page loaded. */
const ago = (s: number) => new Date(Date.now() - s * 1000).toISOString()

/** A ~1000-character Log Error message, to show long text fading out with a tooltip. */
const LONG_MESSAGE =
  "Failed to reconcile order 8f3c2a91-77de-4b0e-9c51-2e6d4f0a1b37 after 5 attempts: upstream payment-gateway returned HTTP 503 Service Unavailable (x-request-id=7d1e9b2c-04fa-4c8e-a3b6-5f2e8d9c1a40, retry-after=30s). Last error: context deadline exceeded while waiting for response headers from https://payments.internal.example:8443/v2/charges/authorize; connection pool stats: active=64 idle=0 waiting=212 max=64. Circuit breaker 'payment-gateway' transitioned CLOSED -> OPEN (failure rate 87.5% over last 40 calls, threshold 50%). Falling back to deferred settlement queue 'settlement-retry' (depth=18452, oldest message age=14m32s). Customer 4471-2209 notified via email template ORDER_DELAYED_v3. Stack: at PaymentClient.authorize (payment_client.go:211) at OrderService.reconcile (order_service.go:487) at worker.(*Pool).run (pool.go:96) at runtime.goexit (asm_amd64.s:1700). Additional context: region=us-east-1 zone=us-east-1c node=minikube pod=badpod-deployment-6955f64ff4-kw9tx build=v1.4.0+g1b8b059 feature-flags=[fast-checkout, async-settlement, ledger-v2] trace-id=4bf92f3577b34da6a3ce929d0e0e4736."

export const cluster: MockCluster = {
  kubernetesVersion: 'v1.37.0',
  clusterName: 'minikube',
  nodes: 1,
  runtime: 'containerd 2.4.2',
  namespace: 'badpod-ns',
}

export const versions: MockVersions = {
  badpod: 'v1.4.0',
  dashboard: 'v0.2.0',
}

export const pods: MockPod[] = [
  // Every bad enabled, to show the cards wrapping.
  {
    name: 'badpod-deployment-6955f64ff4-kw9tx',
    namespace: 'badpod-ns',
    node: 'minikube',
    ip: '10.244.0.21',
    status: 'active',
    firstSeen: ago(300),
    lastSeen: ago(3),
    startedAt: ago(300),
    restarts: 0,
    badpodVersion: 'v1.4.0',
    bads: [
      { name: 'startupCrash', displayName: 'Startup Crash', kind: 'startup', chance: 5, badCount: 0, badLimit: 0, chanceCount: 1, chanceLimit: 0, state: 'done', config: { exitCode: 22 } },
      { name: 'delayReady', displayName: 'Delay Ready', kind: 'startup', chance: 100, duration: '20s', badCount: 1, badLimit: 0, chanceCount: 1, chanceLimit: 0, state: 'done', config: {}, lastStarted: ago(300), lastStopped: ago(280) },
      { name: 'delayLive', displayName: 'Delay Live', kind: 'startup', chance: 100, duration: '20s', badCount: 1, badLimit: 0, chanceCount: 1, chanceLimit: 0, state: 'done', config: {}, lastStarted: ago(300), lastStopped: ago(280) },
      { name: 'highCpu', displayName: 'High CPU', kind: 'normal', chance: 30, interval: '60s', duration: '30s', badCount: 1, badLimit: 0, chanceCount: 4, chanceLimit: 0, state: 'bad', config: { cpu: 90, cpuUnits: '%L' }, lastStarted: ago(12) },
      { name: 'highMemory', displayName: 'High Memory', kind: 'normal', chance: 30, interval: '30s', duration: '10s', badCount: 2, badLimit: 5, chanceCount: 9, chanceLimit: 0, state: 'idle', config: { memory: 80, memoryUnits: '%L' }, lastStarted: ago(95), lastStopped: ago(85) },
      { name: 'notReady', displayName: 'Not Ready', kind: 'normal', chance: 20, interval: '30s', duration: '10s', badCount: 1, badLimit: 0, chanceCount: 9, chanceLimit: 12, state: 'idle', config: {}, lastStarted: ago(150), lastStopped: ago(140) },
      { name: 'notLive', displayName: 'Not Live', kind: 'normal', chance: 10, interval: '20s', duration: '5s', badCount: 0, badLimit: 2, chanceCount: 14, chanceLimit: 0, state: 'idle', config: {} },
      { name: 'logError', displayName: 'Log Error', kind: 'normal', chance: 50, interval: '1s', badCount: 2, badLimit: 2, chanceCount: 5, chanceLimit: 0, state: 'done', config: { message: LONG_MESSAGE }, lastStarted: ago(295), lastStopped: ago(295) },
      { name: 'runtimeCrash', displayName: 'Runtime Crash', kind: 'normal', chance: 1, interval: '10s', badCount: 0, badLimit: 0, chanceCount: 29, chanceLimit: 0, state: 'idle', config: { exitCode: 44 } },
      { name: 'testBad', displayName: 'Test Bad', kind: 'normal', chance: 50, interval: '250ms', duration: '100ms', badCount: 598, badLimit: 0, chanceCount: 1200, chanceLimit: 0, state: 'idle', config: {}, lastStarted: ago(1), lastStopped: ago(1) },
    ],
  },
  {
    name: 'badpod-deployment-6955f64ff4-lclt5',
    namespace: 'badpod-ns',
    node: 'minikube',
    ip: '10.244.0.4',
    status: 'active',
    firstSeen: ago(740),
    lastSeen: ago(2),
    startedAt: ago(740),
    restarts: 0,
    badpodVersion: 'v1.4.0',
    bads: [
      {
        name: 'highCpu',
        displayName: 'High CPU',
        kind: 'normal',
        chance: 100,
        interval: '10s',
        duration: '30h',
        badCount: 1,
        badLimit: 0,
        chanceCount: 1,
        chanceLimit: 1,
        state: 'bad',
        config: { cpu: 500, cpuUnits: 'M' },
        lastStarted: ago(730),
      },
      {
        name: 'logError',
        displayName: 'Log Error',
        kind: 'normal',
        chance: 50,
        interval: '1s',
        badCount: 1,
        badLimit: 2,
        chanceCount: 3,
        chanceLimit: 0,
        state: 'idle',
        config: { message: 'This is an error message generated by BadPod' },
        lastStarted: ago(41),
        lastStopped: ago(41),
      },
      {
        name: 'delayReady',
        displayName: 'Delay Ready',
        kind: 'startup',
        chance: 10,
        duration: '20s',
        badCount: 1,
        badLimit: 0,
        chanceCount: 1,
        chanceLimit: 0,
        state: 'done',
        config: {},
        lastStarted: ago(740),
        lastStopped: ago(720),
      },
    ],
  },
  {
    name: 'badpod-deployment-6955f64ff4-p8ghv',
    namespace: 'badpod-ns',
    node: 'minikube',
    ip: '10.244.0.17',
    status: 'active',
    firstSeen: ago(9),
    lastSeen: ago(1),
    startedAt: ago(9),
    restarts: 0,
    badpodVersion: 'v1.4.0',
    bads: [
      {
        name: 'delayReady',
        displayName: 'Delay Ready',
        kind: 'startup',
        chance: 100,
        duration: '20s',
        badCount: 1,
        badLimit: 0,
        chanceCount: 1,
        chanceLimit: 0,
        state: 'bad',
        config: {},
        lastStarted: ago(9),
      },
      {
        name: 'notReady',
        displayName: 'Not Ready',
        kind: 'normal',
        chance: 25,
        interval: '30s',
        duration: '10s',
        badCount: 0,
        badLimit: 0,
        chanceCount: 4,
        chanceLimit: 12,
        state: 'idle',
        config: {},
      },
      {
        name: 'highMemory',
        displayName: 'High Memory',
        kind: 'normal',
        chance: 20,
        interval: '10s',
        duration: '5s',
        badCount: 0,
        badLimit: 3,
        chanceCount: 0,
        chanceLimit: 0,
        state: 'idle',
        config: { memory: 40, memoryUnits: 'MB' },
      },
    ],
  },
  {
    name: 'badpod-deployment-6955f64ff4-mh2lw',
    namespace: 'badpod-ns',
    node: 'minikube',
    ip: '10.244.0.9',
    status: 'crashed',
    exitCode: 44,
    firstSeen: ago(1260),
    lastSeen: ago(6),
    startedAt: ago(16),
    restarts: 3,
    badpodVersion: 'v1.4.0',
    bads: [
      {
        name: 'runtimeCrash',
        displayName: 'Runtime Crash',
        kind: 'normal',
        chance: 100,
        interval: '10s',
        badCount: 1,
        badLimit: 0,
        chanceCount: 1,
        chanceLimit: 0,
        state: 'done',
        config: { exitCode: 44 },
        lastStarted: ago(6),
      },
      {
        name: 'highMemory',
        displayName: 'High Memory',
        kind: 'normal',
        chance: 25,
        interval: '10s',
        duration: '5s',
        badCount: 0,
        badLimit: 0,
        chanceCount: 1,
        chanceLimit: 0,
        state: 'idle',
        config: { memory: 40, memoryUnits: 'MB' },
      },
    ],
  },
  {
    name: 'badpod-deployment-6955f64ff4-bl4j8',
    namespace: 'badpod-ns',
    node: 'minikube',
    ip: '10.244.0.6',
    status: 'stale',
    firstSeen: ago(2100),
    lastSeen: ago(47),
    startedAt: ago(2100),
    restarts: 1,
    badpodVersion: 'v1.3.2',
    bads: [
      {
        name: 'highMemory',
        displayName: 'High Memory',
        kind: 'normal',
        chance: 100,
        interval: '10s',
        duration: '5m',
        badCount: 4,
        badLimit: 0,
        chanceCount: 4,
        chanceLimit: 0,
        state: 'bad',
        config: { memory: 120, memoryUnits: '%L' },
        lastStarted: ago(52),
      },
      {
        name: 'notLive',
        displayName: 'Not Live',
        kind: 'normal',
        chance: 50,
        interval: '20s',
        duration: '5s',
        badCount: 2,
        badLimit: 2,
        chanceCount: 6,
        chanceLimit: 0,
        state: 'done',
        config: {},
        lastStarted: ago(400),
        lastStopped: ago(395),
      },
    ],
  },
  {
    name: 'badpod-deployment-6955f64ff4-zqkf5',
    namespace: 'badpod-ns',
    node: 'minikube',
    ip: '10.244.0.11',
    status: 'terminated',
    firstSeen: ago(3600),
    lastSeen: ago(22),
    startedAt: ago(3600),
    restarts: 0,
    badpodVersion: 'v1.4.0',
    bads: [
      {
        name: 'testBad',
        displayName: 'Test Bad',
        kind: 'normal',
        chance: 50,
        interval: '250ms',
        duration: '100ms',
        badCount: 7120,
        badLimit: 0,
        chanceCount: 14250,
        chanceLimit: 0,
        state: 'idle',
        config: {},
        lastStarted: ago(23),
        lastStopped: ago(23),
      },
    ],
  },
]
