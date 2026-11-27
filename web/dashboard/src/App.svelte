<script lang="ts">
  import { onMount } from 'svelte'
  import DashboardPage from './lib/components/DashboardPage.svelte'
  import { dashboard } from './lib/dashboard.svelte'

  onMount(() => dashboard.connect())
</script>

<DashboardPage cluster={dashboard.cluster} pods={dashboard.pods} connection={dashboard.connection} />
