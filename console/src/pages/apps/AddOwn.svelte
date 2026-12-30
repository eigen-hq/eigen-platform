<script module lang="ts">
  import { Code } from "../../shell/code.svelte";
  /** What the sheet asks: its code comes once the page stands. */
  export const FORM = new Code(() => import("../deploy/Form.svelte"));
</script>

<script lang="ts">
  // Bring your own app (E-186): anything an app comes as, read by the
  // platform, then set up on the deploy's page. Below it, the deploys that
  // ended without an app: one click opens one to run it again.
  import { api, must } from "../../lib/api/client";
  import { deployState, ended, given, type Deploy } from "../../lib/deploy";
  import { ago } from "../../lib/time";
  import { called } from "../deploy/words";
  import Failure from "../../lib/ui/Failure.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Part from "../../shell/Part.svelte";

  let { what = "link", onnavigate, onclose }: { /** What the person has, picked before. */ what?: "link" | "archive" | "file"; onnavigate: (href: string) => void; onclose: () => void } = $props();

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
  <Part of={FORM} height={220}>{#snippet children(P)}<P start={what} onnavigate={(href) => (onclose(), onnavigate(href))} />{/snippet}</Part>
  {#if failed}<Failure error={failed} doing="loading the earlier deploys" onretry={load} />{/if}
  {#if earlier.length}
    <h3>Earlier tries</h3>
    {#each earlier.slice(0, 5) as d (d.name)}
      <Row icon="reset" title={called(d)} note="{d.stage === 'Ready' ? 'Removed since' : deployState(d).label} · {given(d)} · {ago(d.createdAt)}" href="/deploys/{encodeURIComponent(d.name)}">
        {#snippet trail()}<span class="lk">Open ›</span>{/snippet}
      </Row>
    {/each}
  {/if}
</Sheet>

<style>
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
