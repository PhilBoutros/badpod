<script lang="ts">
  import DashboardPage from '../lib/components/DashboardPage.svelte'
  import { cluster, pods } from './fixtures'
</script>

<!-- The real dashboard page, fed fake data. -->
<DashboardPage {cluster} {pods} connection="connected" />
