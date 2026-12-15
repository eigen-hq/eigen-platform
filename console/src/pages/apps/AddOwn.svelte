<script lang="ts">
  // Bring your own app (E-186): anything an app comes as, read by the
  // platform, then set up on the deploy's page. Below it, the deploys that
  // ended without an app: one click opens one to run it again.
  import { api, must } from "../../lib/api/client";
  import { deployState, ended, given, type Deploy } from "../../lib/deploy";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Form from "../deploy/Form.svelte";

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
  <p class="says">Give me its link, its files or its Compose file. I read it, tell you what I found, and it gets sign-in, backups and updates like every other app.</p>
  <Form onnavigate={(href) => (onclose(), onnavigate(href))} />
  {#if failed}<Failure error={failed} doing="reading the earlier deploys" onretry={load} />{/if}
  {#if earlier.length}
    <h3>Earlier tries</h3>
    {#each earlier.slice(0, 5) as d (d.name)}
      <Row icon="reset" title={d.start?.name ?? d.proposedName ?? d.name} note="{d.stage === 'Ready' ? 'Removed since' : deployState(d).label} · {given(d)} · {ago(d.createdAt)}" href="/deploys/{encodeURIComponent(d.name)}">
        {#snippet trail()}<span class="lk">Open ›</span>{/snippet}
      </Row>
    {/each}
  {/if}
</Sheet>

<style>
  .says {
    margin: 0 0 var(--s4);
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.45;
  }
  h3 {
    margin: var(--s5) 0 var(--s1);
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
  }
  .lk {
    font-size: var(--t-sm);
  }
</style>
