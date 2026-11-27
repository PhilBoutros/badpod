<script lang="ts">
  import { podStatusClass, since } from '../format'
  import type { Pod } from '../types'
  import BadCard from './BadCard.svelte'

  let { pod, now }: { pod: Pod; now: number } = $props()

  const gone = $derived(pod.status === 'terminated' || pod.status === 'stale')
  const badNow = $derived(pod.bads.filter((b) => b.state === 'bad').length)
  const misconfigured = $derived(pod.bads.filter((b) => b.state === 'misconfigured').length)
</script>

<!-- One BadPod pod and its enabled bads. -->
<section class="card preset-outlined-surface-200-800 bg-surface-100-900 p-5 {gone ? 'opacity-70' : ''}">
  <header class="flex flex-wrap items-center gap-x-4 gap-y-2">
    <h3 class="h5 font-mono">{pod.name}</h3>
    <span class="badge {podStatusClass[pod.status]}">
      {pod.status}{pod.status === 'crashed' && pod.exitCode !== undefined ? ` · exit ${pod.exitCode}` : ''}
    </span>
    {#if badNow}
      <span class="badge preset-tonal-error">{badNow} bad now</span>
    {/if}
    {#if misconfigured}
      <span class="badge preset-filled-warning-500">{misconfigured} misconfigured</span>
    {/if}
    <span class="text-surface-600-400 ml-auto text-sm">
      Restarts <strong class="text-surface-950-50">{pod.restarts}</strong>
      · Last seen <strong class="text-surface-950-50">{since(pod.lastSeen, now)}</strong> ago
    </span>
  </header>

  <p class="text-surface-600-400 mt-1 flex flex-wrap gap-x-3 text-sm">
    <span>Node <span class="text-surface-950-50">{pod.node ?? '—'}</span></span>
    <span>IP <span class="text-surface-950-50 font-mono">{pod.ip ?? '—'}</span></span>
    <span>Up <span class="text-surface-950-50">{since(pod.startedAt, now)}</span></span>
    <span>BadPod <span class="text-surface-950-50">{pod.version ?? '—'}</span></span>
  </p>

  <hr class="hr my-4" />

  {#if pod.bads.length}
    <!-- As many columns as fit; extra cards wrap onto new rows. -->
    <div class="grid grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] gap-4">
      {#each pod.bads as bad (bad.name)}
        <BadCard {bad} {now} />
      {/each}
    </div>
  {:else}
    <p class="text-surface-600-400 text-sm">No bads enabled. This pod is behaving.</p>
  {/if}
</section>
