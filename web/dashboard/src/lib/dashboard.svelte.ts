// Live dashboard state, fed by the server-sent event stream at /api/stream.

import type { BadpodEvent, ClusterInfo, Pod, Snapshot } from './types'

const MAX_EVENTS = 200

export type ConnectionState = 'connecting' | 'connected' | 'reconnecting'

class Dashboard {
  connection = $state<ConnectionState>('connecting')
  cluster = $state<ClusterInfo>({})
  pods = $state<Pod[]>([])
  /** Newest first, at most MAX_EVENTS. */
  events = $state<BadpodEvent[]>([])

  #source: EventSource | null = null

  /** Opens the stream. EventSource reconnects by itself after errors. */
  connect() {
    if (this.#source) return
    const source = new EventSource('/api/stream')
    this.#source = source

    source.onopen = () => {
      this.connection = 'connected'
    }
    source.onerror = () => {
      this.connection = 'reconnecting'
    }

    source.addEventListener('snapshot', (e) => {
      const snap = parse<Snapshot>(e)
      if (!snap) return
      this.cluster = snap.cluster
      this.pods = snap.pods
      this.connection = 'connected'
    })

    source.addEventListener('pods', (e) => {
      const pods = parse<Pod[]>(e)
      if (pods) this.pods = pods
    })

    source.addEventListener('badpod', (e) => {
      const ev = parse<BadpodEvent>(e)
      if (!ev || ev.type === 'heartbeat') return
      this.events = [ev, ...this.events].slice(0, MAX_EVENTS)
    })
  }

  clearEvents() {
    this.events = []
  }
}

function parse<T>(e: Event): T | null {
  try {
    return JSON.parse((e as MessageEvent<string>).data) as T
  } catch {
    console.warn('Could not parse dashboard message', e)
    return null
  }
}

export const dashboard = new Dashboard()
