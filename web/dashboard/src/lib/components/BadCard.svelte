<script lang="ts">
  import { Progress } from '@skeletonlabs/skeleton-svelte'
  import {
    MIN_COUNTDOWN_MS,
    badKindLabel,
    badStateClass,
    badStateLabel,
    configItems,
    durationMs,
    shortDuration,
    since,
    until,
  } from '../format'
  import { badIcon } from '../badIcons'
  import type { BadInfo } from '../types'
  import FadeText from './FadeText.svelte'

  let { bad, now }: { bad: BadInfo; now: number } = $props()

  const config = $derived(configItems(bad.config))
  const Icon = $derived(badIcon(bad.name))
  const misconfigured = $derived(bad.state === 'misconfigured')

  // Schedule boxes: Chance always; Every and For only for kinds that use them
  // (BadPod leaves out the settings a kind doesn't have). Boxes keep their
  // width and fill from the left.
  const schedule = $derived(
    [
      { label: 'Chance', value: `${bad.chance}%` },
      bad.interval && { label: 'Every', value: shortDuration(bad.interval) },
      bad.duration && { label: 'For', value: shortDuration(bad.duration) },
    ].filter((b): b is { label: string; value: string } => !!b),
  )

  // Countdowns: to the next chance while waiting, to the end while bad. Not
  // worth showing when the interval or duration is MIN_COUNTDOWN_MS or less.
  const longEnough = (d: string | undefined) => (durationMs(d) ?? 0) > MIN_COUNTDOWN_MS
  const nextChanceIn = $derived(
    bad.state === 'idle' && bad.nextChance && longEnough(bad.interval) ? until(bad.nextChance, now) : undefined,
  )
  const badEndsIn = $derived(
    bad.state === 'bad' && bad.badUntil && longEnough(bad.duration) ? until(bad.badUntil, now) : undefined,
  )

  // Inner boxes (schedule, config). preset-tonal-surface matches the card's own
  // background when it isn't bad now, so those cards use the next grey step instead.
  const box = $derived(bad.state === 'bad' ? 'preset-tonal-surface' : 'bg-surface-100-900')

  const cardClass = $derived(
    bad.state === 'bad'
      ? 'border-error-500 preset-tonal-error'
      : misconfigured
        ? 'border-warning-500 bg-surface-50-950'
        : 'border-surface-200-800 bg-surface-50-950',
  )
</script>

<!-- One enabled (or misconfigured) bad. Red border while it is misbehaving. -->
<!-- min-w-0: content never widens the grid column. -->
<article class="card flex min-w-0 flex-col gap-3 border-2 p-4 {cardClass}">
  <header class="flex items-start justify-between gap-2">
    <div class="flex min-w-0 items-center gap-3">
      <!-- The bad's icon, beside its name and type. It takes the text colour,
           so it turns red with the rest of the card while bad. -->
      <Icon class="size-7 shrink-0" aria-hidden="true" />
      <div class="min-w-0">
        <h4 class="h6">{bad.displayName}</h4>
        <p class="text-surface-600-400 text-xs uppercase tracking-wide">{badKindLabel[bad.kind] ?? bad.kind}</p>
      </div>
    </div>
    <span class="badge {badStateClass[bad.state]}">
      {#if bad.state === 'bad'}<span class="size-2 animate-pulse rounded-full bg-current"></span>{/if}
      {badStateLabel[bad.state]}
    </span>
  </header>

  {#if misconfigured}
    <!-- Why the bad can't run (rejected settings, or something it needs from
         the container, like its cgroup), in full. It is off until fixed. -->
    <div class="preset-tonal-warning rounded-base p-3 text-sm">
      <p class="mb-1 font-semibold">This bad is turned off until this is fixed:</p>
      <p class="break-words">{bad.configError}</p>
    </div>
  {:else}
    <!-- Schedule -->
    <dl class="grid grid-cols-3 gap-2 text-center">
      {#each schedule as s (s.label)}
        <div class="{box} rounded-base py-1">
          <dt class="text-surface-600-400 text-[10px] uppercase">{s.label}</dt>
          <!-- A range ("10s–30s") is longer, so it's a size smaller, at the same height. -->
          <dd class="font-semibold {s.value?.includes('–') ? 'text-sm leading-6' : ''}">{s.value}</dd>
        </div>
      {/each}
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

    <!-- Counters (not for startup bads, which have no limits): a bar when
         there's a limit, a plain count when there isn't -->
    {#if bad.kind !== 'startup'}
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
    {/if}

    <!-- One fixed-height line, so changing text (countdowns) never resizes the card. -->
    <footer class="text-surface-600-400 mt-auto h-4 truncate text-xs leading-4">
      {#if badEndsIn === 'now'}
        Ending now
      {:else if badEndsIn}
        Bad for another <strong class="text-surface-950-50 tabular-nums">{badEndsIn}</strong>
      {:else if nextChanceIn === 'now'}
        Next chance now
      {:else if nextChanceIn}
        Next chance in <strong class="text-surface-950-50 tabular-nums">{nextChanceIn}</strong>
      {:else if bad.lastStarted}
        <!-- Same words for every kind: lastStarted is when it was last bad. -->
        Last bad {since(bad.lastStarted, now)} ago
      {:else if bad.state === 'done'}
        Never bad
      {:else}
        Not bad yet
      {/if}
    </footer>
  {/if}
</article>
