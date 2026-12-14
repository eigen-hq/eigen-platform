<script lang="ts">
  // Bring your own app (E-186): anything an app comes as, read by the
  // platform, then started on the deploy's page. The form is the old one,
  // one click deeper than the ghost card that opens it.
  // Below it, the deploys that ended without an app: one click runs one again.
  import { api, must } from "../../lib/api/client";
  import { deployState, ended, given, type Deploy } from "../../lib/deploy";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import DeployForm from "../../views/DeployForm.svelte";

  let { onnavigate, onclose }: { onnavigate: (href: string) => void; onclose: () => void } = $props();

  let earlier = $state<Deploy[]>([]);
  let failed = $state<unknown>(null);
  async function load() {
    failed = null;
    try {
      const [d, a] = await Promise.all([api.GET("/v0/deploys").then(must), api.GET("/v0/apps").then(must)]);
      const uids = new Set(a.map((x) => x.uid).filter(Boolean));
      // A deploy that failed within a day still shows as a card on Your apps.
      const fresh = (x: Deploy) => x.stage === "Failed" && Date.now() - Date.parse(x.history?.at(-1)?.at ?? x.createdAt) < 864e5;
      earlier = d.filter((x) => ended(x) && !fresh(x) && !uids.has(x.appUID || x.start?.appUID || ""));
    } catch (e) {
      failed = e;
    }
  }
  void load();
</script>

<Sheet title="Bring your own app" icon="tools" wide {onclose}>
  <p class="says">Give me a link to its repository or image, its files, or a Compose file. I read it, tell you what I found, and set it up with sign-in, backups and updates like every other app.</p>
  <DeployForm onnavigate={(href) => (onclose(), onnavigate(href))} />
  {#if failed}<Failure error={failed} doing="reading the earlier deploys" onretry={load} />{/if}
  {#if earlier.length}
    <h3 class="sh">Earlier deploys</h3>
    <p class="says">Cancelled, failed or removed since: open one to run it again.</p>
    {#each earlier as d (d.name)}
      <Row icon="tools" title={d.start?.name ?? d.proposedName ?? d.name} note="{d.stage === 'Ready' ? 'Removed since' : deployState(d).label} · {given(d)} · {ago(d.createdAt)}" href="/deploys/{encodeURIComponent(d.name)}" />
    {/each}
  {/if}
</Sheet>

<style>
  .says {
    margin: 0 0 var(--s4);
    color: var(--t2);
  }
  .sh {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--mute);
  }
</style>
