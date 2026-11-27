<script lang="ts">
  import { onMount } from 'svelte'
  import { podStatusClass } from '../format'
  import type { ClusterInfo, ConnectionState, Pod, PodStatus } from '../types'
  import DashboardHeader from './DashboardHeader.svelte'
  import PodPanel from './PodPanel.svelte'

  // The whole page. The live app feeds it from the event stream; the mockup
  // (src/mockup) feeds it fake data.
  let { cluster, pods, connection }: { cluster: ClusterInfo; pods: Pod[]; connection: ConnectionState } = $props()

  // Start in the OS color scheme; the header switch overrides it.
  let dark = $state(window.matchMedia('(prefers-color-scheme: dark)').matches)
  $effect(() => {
    document.documentElement.dataset.mode = dark ? 'dark' : 'light'
  })

  // Tick once a second so "ago" and "up" times move.
  let now = $state(Date.now())
  onMount(() => {
    const timer = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(timer)
  })

  const statuses: PodStatus[] = ['active', 'stale', 'crashed', 'terminated']
  const counts = $derived(statuses.map((s) => ({ status: s, count: pods.filter((p) => p.status === s).length })))

  // Counted here rather than taken from cluster.nodes, so it follows every
  // pods update.
  const nodes = $derived(new Set(pods.map((p) => p.node).filter(Boolean)).size)

  // The BadPod version most active pods report (any pod if none are active).
  const badpodVersion = $derived.by(() => {
    const active = pods.filter((p) => p.status === 'active')
    const tally = new Map<string, number>()
    for (const p of active.length ? active : pods) {
      if (p.version) tally.set(p.version, (tally.get(p.version) ?? 0) + 1)
    }
    return [...tally].sort((a, b) => b[1] - a[1])[0]?.[0]
  })
</script>

<DashboardHeader {cluster} {nodes} {badpodVersion} {connection} bind:dark />

<main class="mx-auto max-w-7xl space-y-6 p-6">
  <div class="flex flex-wrap items-center gap-3">
    <h2 class="h5">Pods ({pods.length})</h2>
    {#each counts as c (c.status)}
      {#if c.count}
        <span class="badge {podStatusClass[c.status]}">{c.count} {c.status}</span>
      {/if}
    {/each}
  </div>

  {#each pods as pod (pod.name)}
    <PodPanel {pod} {now} />
  {:else}
    <p class="text-surface-600-400">No BadPods have reported in yet.</p>
  {/each}
</main>
