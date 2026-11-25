<script lang="ts">
  import { AppBar, Switch } from '@skeletonlabs/skeleton-svelte'
  import logoLight from '../../assets/badpod.svg'
  import logoDark from '../../assets/badpod-dark.svg'
  import type { MockCluster, MockVersions } from '../fixtures'

  let {
    cluster,
    versions,
    dark = $bindable(false),
  }: { cluster: MockCluster; versions: MockVersions; dark?: boolean } = $props()
</script>

<!-- Left: logo and Kubernetes badges. Right: versions and controls. -->
<AppBar class="sticky top-0 z-10 shadow-md">
  <AppBar.Toolbar class="grid-cols-[auto_1fr]">
    <AppBar.Lead class="flex flex-wrap items-center gap-4">
      <img src={dark ? logoDark : logoLight} alt="BadPod Dashboard" class="h-10 w-auto" />
      <span class="vr h-8"></span>
      <div class="flex flex-wrap gap-2">
        <span class="badge preset-filled-primary-500">Kubernetes {cluster.kubernetesVersion}</span>
        <span class="badge preset-tonal-primary">Cluster {cluster.clusterName}</span>
        <span class="badge preset-tonal-primary">{cluster.nodes} node{cluster.nodes === 1 ? '' : 's'}</span>
        <span class="badge preset-tonal-primary">{cluster.runtime}</span>
        <span class="badge preset-tonal-primary">Namespace {cluster.namespace}</span>
      </div>
    </AppBar.Lead>

    <AppBar.Trail class="flex-col items-end gap-2">
      <div class="text-surface-600-400 flex items-center gap-4 text-xs">
        <span>
          BadPod <span class="text-surface-950-50 font-semibold">{versions.badpod}</span>
          · Dashboard <span class="text-surface-950-50 font-semibold">{versions.dashboard}</span>
        </span>
        <span class="flex items-center gap-1.5">
          <span class="bg-success-500 size-2 animate-pulse rounded-full"></span> Live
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
