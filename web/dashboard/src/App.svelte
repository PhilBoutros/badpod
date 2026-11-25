<script lang="ts">
  import { onMount } from 'svelte'
  import { dashboard } from './lib/dashboard.svelte'
  import type { BadpodEvent, EventType, PodStatus } from './lib/types'

  // Re-render "last seen" times every second.
  let now = $state(Date.now())

  onMount(() => {
    dashboard.connect()
    const timer = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(timer)
  })

  const statusClass: Record<PodStatus, string> = {
    active: 'bg-emerald-100 text-emerald-800',
    stale: 'bg-amber-100 text-amber-800',
    crashed: 'bg-red-100 text-red-800',
    terminated: 'bg-slate-200 text-slate-600',
  }

  const typeClass: Partial<Record<EventType, string>> = {
    'bad.started': 'text-red-700',
    'bad.extended': 'text-orange-700',
    'bad.stopped': 'text-emerald-700',
    crashing: 'text-red-700 font-semibold',
    goodbye: 'text-slate-500',
    hello: 'text-sky-700',
  }

  function ago(iso: string): string {
    const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000))
    if (s < 60) return `${s}s ago`
    const m = Math.floor(s / 60)
    return m < 60 ? `${m}m ${s % 60}s ago` : `${Math.floor(m / 60)}h ${m % 60}m ago`
  }

  function clock(iso: string): string {
    return new Date(iso).toLocaleTimeString()
  }

  function counts(e: BadpodEvent): string {
    const b = e.bad
    if (!b) return ''
    const parts = [`bad ${b.badCount}${b.badLimit ? `/${b.badLimit}` : ''}`]
    if (b.kind === 'normal') parts.push(`chance ${b.chanceCount}${b.chanceLimit ? `/${b.chanceLimit}` : ''}`)
    return parts.join(' · ')
  }
</script>

<main class="mx-auto max-w-6xl space-y-6 p-6">
  <header class="flex items-center justify-between">
    <h1 class="text-2xl font-bold">BadPod Dashboard</h1>
    <span
      class="rounded-full px-3 py-1 text-sm {dashboard.connection === 'connected'
        ? 'bg-emerald-100 text-emerald-800'
        : 'bg-amber-100 text-amber-800'}"
    >
      {dashboard.connection}
    </span>
  </header>

  <!-- Cluster -->
  <section class="rounded-lg border border-slate-200 bg-white p-4">
    <h2 class="mb-2 font-semibold">Cluster</h2>
    {#if dashboard.cluster.kubernetesVersion}
      <p>Kubernetes <span class="font-mono">{dashboard.cluster.kubernetesVersion}</span></p>
    {:else if dashboard.cluster.error}
      <p class="text-amber-700">Kubernetes version unavailable: {dashboard.cluster.error}</p>
    {:else}
      <p class="text-slate-500">Loading…</p>
    {/if}
  </section>

  <!-- Pods -->
  <section class="rounded-lg border border-slate-200 bg-white p-4">
    <h2 class="mb-2 font-semibold">BadPods ({dashboard.pods.length})</h2>
    {#if dashboard.pods.length === 0}
      <p class="text-slate-500">No BadPods have reported in yet.</p>
    {:else}
      <table class="w-full text-left text-sm">
        <thead class="text-slate-500">
          <tr>
            <th class="py-1 pr-4 font-medium">Pod</th>
            <th class="py-1 pr-4 font-medium">Node</th>
            <th class="py-1 pr-4 font-medium">IP</th>
            <th class="py-1 pr-4 font-medium">Status</th>
            <th class="py-1 pr-4 font-medium">Restarts</th>
            <th class="py-1 pr-4 font-medium">Last seen</th>
            <th class="py-1 font-medium">Active bads</th>
          </tr>
        </thead>
        <tbody>
          {#each dashboard.pods as pod (pod.name)}
            <tr class="border-t border-slate-100">
              <td class="py-1.5 pr-4 font-mono">{pod.name}</td>
              <td class="py-1.5 pr-4">{pod.node ?? '—'}</td>
              <td class="py-1.5 pr-4 font-mono">{pod.ip ?? '—'}</td>
              <td class="py-1.5 pr-4">
                <span class="rounded px-2 py-0.5 text-xs {statusClass[pod.status]}">
                  {pod.status}{pod.status === 'crashed' && pod.exitCode !== undefined ? ` (exit ${pod.exitCode})` : ''}
                </span>
              </td>
              <td class="py-1.5 pr-4">
                {pod.restarts}{pod.restarts > 0 && pod.exitCode !== undefined ? ` (last exit ${pod.exitCode})` : ''}
              </td>
              <td class="py-1.5 pr-4 text-slate-500">{ago(pod.lastSeen)}</td>
              <td class="py-1.5">
                {#each pod.activeBads as bad (bad.name)}
                  <span class="mr-1 rounded bg-red-100 px-2 py-0.5 text-xs text-red-800">{bad.displayName}</span>
                {:else}
                  <span class="text-slate-400">none</span>
                {/each}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>

  <!-- Events -->
  <section class="rounded-lg border border-slate-200 bg-white p-4">
    <div class="mb-2 flex items-center justify-between">
      <h2 class="font-semibold">Events ({dashboard.events.length})</h2>
      <button
        class="rounded border border-slate-300 px-2 py-0.5 text-sm hover:bg-slate-100"
        onclick={() => dashboard.clearEvents()}
      >
        Clear
      </button>
    </div>
    {#if dashboard.events.length === 0}
      <p class="text-slate-500">Waiting for events…</p>
    {:else}
      <table class="w-full text-left text-sm">
        <thead class="text-slate-500">
          <tr>
            <th class="py-1 pr-4 font-medium">Time</th>
            <th class="py-1 pr-4 font-medium">Pod</th>
            <th class="py-1 pr-4 font-medium">Event</th>
            <th class="py-1 pr-4 font-medium">Bad</th>
            <th class="py-1 font-medium">Details</th>
          </tr>
        </thead>
        <tbody>
          {#each dashboard.events as e (e.seq)}
            <tr class="border-t border-slate-100">
              <td class="py-1 pr-4 font-mono text-slate-500">{clock(e.time)}</td>
              <td class="py-1 pr-4 font-mono">{e.pod.name}</td>
              <td class="py-1 pr-4 {typeClass[e.type] ?? ''}">
                {e.type}{e.exitCode !== undefined ? ` (exit ${e.exitCode})` : ''}
              </td>
              <td class="py-1 pr-4">{e.bad?.displayName ?? '—'}</td>
              <td class="py-1 text-slate-600">
                {#if e.bad}
                  chance {e.bad.chance}%
                  {#if e.bad.interval}· every {e.bad.interval}{/if}
                  {#if e.bad.duration}· for {e.bad.duration}{/if}
                  · {counts(e)}
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>
</main>
