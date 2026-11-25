<script lang="ts">
  import { onMount } from 'svelte'
  import type { PodStatus } from '../lib/types'
  import DashboardHeader from './components/DashboardHeader.svelte'
  import PodPanel from './components/PodPanel.svelte'
  import { cluster, pods, versions } from './fixtures'
  import { podStatusClass } from './format'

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
</script>

<DashboardHeader {cluster} {versions} bind:dark />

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
  {/each}
</main>
