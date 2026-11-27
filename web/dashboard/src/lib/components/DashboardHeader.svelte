<script lang="ts">
  import { AppBar, Switch } from '@skeletonlabs/skeleton-svelte'
  import logoLight from '../../assets/badpod.svg'
  import logoDark from '../../assets/badpod-dark.svg'
  import type { ClusterInfo, ConnectionState } from '../types'

  let {
    cluster,
    nodes,
    badpodVersion,
    connection,
    dark = $bindable(false),
  }: {
    cluster: ClusterInfo
    /** Distinct nodes the BadPods run on. */
    nodes: number
    /** The BadPod version most active pods report. */
    badpodVersion?: string
    connection: ConnectionState
    dark?: boolean
  } = $props()

  const connectionLabel: Record<ConnectionState, string> = {
    connected: 'Live',
    connecting: 'Connecting',
    reconnecting: 'Reconnecting',
  }
</script>

<!-- Left: logo and Kubernetes badges. Right: versions and controls. -->
<AppBar class="sticky top-0 z-10 shadow-md">
  <AppBar.Toolbar class="grid-cols-[auto_1fr]">
    <AppBar.Lead class="flex flex-wrap items-center gap-4">
      <img src={dark ? logoDark : logoLight} alt="BadPod Dashboard" class="h-10 w-auto" />
      <span class="vr h-8"></span>
      <div class="flex flex-wrap gap-2">
        {#if cluster.kubernetesVersion}
          <span class="badge preset-filled-primary-500">Kubernetes {cluster.kubernetesVersion}</span>
        {:else}
          <span class="badge preset-filled-warning-500" title={cluster.error}>Kubernetes version unavailable</span>
        {/if}
        {#if cluster.clusterName}
          <span class="badge preset-tonal-primary">Cluster {cluster.clusterName}</span>
        {/if}
        <span class="badge preset-tonal-primary">{nodes} node{nodes === 1 ? '' : 's'}</span>
        {#if cluster.namespace}
          <span class="badge preset-tonal-primary">Namespace {cluster.namespace}</span>
        {/if}
      </div>
    </AppBar.Lead>

    <AppBar.Trail class="flex-col items-end gap-2">
      <div class="text-surface-600-400 flex items-center gap-4 text-xs">
        <span>
          BadPod <span class="text-surface-950-50 font-semibold">{badpodVersion ?? '—'}</span>
          · Dashboard <span class="text-surface-950-50 font-semibold">{cluster.dashboardVersion ?? '—'}</span>
        </span>
        <span class="flex items-center gap-1.5">
          <span
            class="size-2 rounded-full {connection === 'connected' ? 'bg-success-500 animate-pulse' : 'bg-warning-500'}"
          ></span>
          {connectionLabel[connection]}
        </span>
        <Switch checked={dark} onCheckedChange={(d) => (dark = d.checked)}>
          <Switch.Control>
            <Switch.Thumb />
          </Switch.Control>
          <Switch.Label class="text-xs">Dark</Switch.Label>
          <Switch.HiddenInput />
        </Switch>
      </div>
    </AppBar.Trail>
  </AppBar.Toolbar>
</AppBar>
