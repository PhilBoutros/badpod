<script lang="ts">
  import { Portal, Tooltip } from '@skeletonlabs/skeleton-svelte'

  // One line of text. If it doesn't fit, it fades out to the right and a
  // tooltip shows the whole text on hover or keyboard focus.
  let { text, class: className = '' }: { text: string; class?: string } = $props()

  let el: HTMLElement | undefined = $state()
  let overflowing = $state(false)

  $effect(() => {
    if (!el) return
    const node = el
    const check = () => (overflowing = node.scrollWidth > node.clientWidth)
    check()
    const observer = new ResizeObserver(check)
    observer.observe(node)
    return () => observer.disconnect()
  })
</script>

<Tooltip openDelay={200} interactive disabled={!overflowing} positioning={{ placement: 'top' }}>
  <Tooltip.Trigger>
    {#snippet element(attributes)}
      <button
        {...attributes}
        type="button"
        bind:this={el}
        tabindex={overflowing ? 0 : -1}
        class="block w-full overflow-hidden text-left whitespace-nowrap {overflowing ? 'fade-right cursor-help' : 'cursor-text'} {className}"
      >
        {text}
      </button>
    {/snippet}
  </Tooltip.Trigger>
  <Portal>
    <Tooltip.Positioner class="z-50">
      <Tooltip.Content
        class="card preset-filled-surface-950-50 max-h-72 max-w-md overflow-y-auto p-3 text-xs break-words shadow-xl"
      >
        {text}
      </Tooltip.Content>
    </Tooltip.Positioner>
  </Portal>
</Tooltip>
