<script lang="ts">
  import { Progress } from '@skeletonlabs/skeleton-svelte'
  import type { MockBad } from '../fixtures'
  import { badStateClass, badStateLabel, configItems, since } from '../format'
  import FadeText from './FadeText.svelte'

  let { bad, now }: { bad: MockBad; now: number } = $props()

  const config = $derived(configItems(bad.config))

  // Inner boxes (schedule, config). preset-tonal-surface matches the card's own
  // background when it isn't bad now, so those cards use the next grey step instead.
  const box = $derived(bad.state === 'bad' ? 'preset-tonal-surface' : 'bg-surface-100-900')
</script>

<!-- One enabled bad. Red border while it is misbehaving. -->
<article
  class="card flex flex-col gap-3 border-2 p-4 {bad.state === 'bad'
    ? 'border-error-500 preset-tonal-error'
    : 'border-surface-200-800 bg-surface-50-950'}"
>
  <header class="flex items-start justify-between gap-2">
    <div>
      <h4 class="h6">{bad.displayName}</h4>
      <p class="text-surface-600-400 text-xs uppercase tracking-wide">{bad.kind}</p>
    </div>
    <span class="badge {badStateClass[bad.state]}">
      {#if bad.state === 'bad'}<span class="size-2 animate-pulse rounded-full bg-current"></span>{/if}
      {badStateLabel[bad.state]}
    </span>
  </header>

  <!-- Schedule -->
  <dl class="grid grid-cols-3 gap-2 text-center">
    <div class="{box} rounded-base py-1">
      <dt class="text-surface-600-400 text-[10px] uppercase">Chance</dt>
      <dd class="font-semibold">{bad.chance}%</dd>
    </div>
    <div class="{box} rounded-base py-1">
      <dt class="text-surface-600-400 text-[10px] uppercase">Every</dt>
      <dd class="font-semibold">{bad.interval ?? '—'}</dd>
    </div>
    <div class="{box} rounded-base py-1">
      <dt class="text-surface-600-400 text-[10px] uppercase">For</dt>
      <dd class="font-semibold">{bad.duration ?? '—'}</dd>
    </div>
  </dl>

  <!-- Config: one name/value row per setting. Every value is one line that
       fades out if it's too long, with the full text in a tooltip. -->
  {#if config.length}
    <dl class="{box} rounded-base grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-1 px-3 py-2 text-xs">
      {#each config as item (item.name)}
        <dt class="text-surface-600-400 text-[10px] uppercase">{item.name}</dt>
        <dd class="min-w-0"><FadeText text={item.value} class="font-mono" /></dd>
      {/each}
    </dl>
  {/if}

  <!-- Counters: a bar when there's a limit, a plain count when there isn't -->
  <div class="space-y-2 text-xs">
    {#each [{ label: 'Bad', count: bad.badCount, limit: bad.badLimit }, { label: 'Chance', count: bad.chanceCount, limit: bad.chanceLimit }] as c (c.label)}
      <div>
        <div class="flex justify-between">
          <span class="text-surface-600-400">{c.label} count</span>
          <span class="font-mono">{c.count.toLocaleString()}{c.limit ? ` / ${c.limit}` : ''}</span>
        </div>
        {#if c.limit}
          <Progress value={Math.min(c.count, c.limit)} max={c.limit} class="mt-1">
            <Progress.Track>
              <Progress.Range class={c.count >= c.limit ? 'bg-error-500' : ''} />
            </Progress.Track>
          </Progress>
        {/if}
      </div>
    {/each}
  </div>

  <footer class="text-surface-600-400 mt-auto text-xs">
    {#if bad.state === 'bad' && bad.lastStarted}
      Started {since(bad.lastStarted, now)} ago
    {:else if bad.lastStopped}
      Last bad {since(bad.lastStopped, now)} ago
    {:else if bad.lastStarted}
      Triggered {since(bad.lastStarted, now)} ago
    {:else}
      Not triggered yet
    {/if}
  </footer>
</article>
