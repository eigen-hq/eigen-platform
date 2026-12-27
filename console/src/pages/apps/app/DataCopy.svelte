<script lang="ts">
  // A copy of company data in the owner's own app (E-493): picked here from
  // the company databases' last backups. An admin's own runs at once, anyone else's waits for one.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { obj, open, type Change } from "../../../lib/change";
  import { waits } from "../../../lib/decide";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { quantity } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Row from "../../../ds/page/Row.svelte";

  type App = components["schemas"]["App"];
  let { app, admin, changes, onchange }: { app: App; admin: boolean; changes: Change[]; onchange: () => void } = $props();
  const title = $derived(app.title || app.name);

  type Source = { app: string; title: string; at: string; size: string; fits: boolean };
  const dataCopy = $derived(obj(obj(obj(app.spec).needs).database).copyOf as { app?: string; backup?: string } | undefined);
  const dataAsked = $derived(changes.find((c) => open(c) && c.action === "update" && !!obj(obj(obj(c.patch).needs).database).copyOf));
  let sources = $state<Source[] | null>(null);
  let failed = $state<unknown>(null);
  let busy = $state(false);
  let tries = $state(0);
  $effect(() => {
    if (dataCopy || dataAsked) return;
    void tries;
    let gone = false;
    api
      .GET("/v0/apps/{name}/data-copy", { params: { path: { name: app.name } } })
      .then(must)
      .then(
        (s) => !gone && ((sources = s), (failed = null)),
        (e: unknown) => !gone && (failed = e),
      );
    return () => (gone = true);
  });
  async function askCopy(from: string) {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      must(await api.POST("/v0/apps/{name}/data-copy", { params: { path: { name: app.name } }, body: { from } }));
      onchange();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-z"><span class="zs {dataCopy ? 'ok' : dataAsked ? 'wait' : 'none'}"><i></i>{dataCopy ? `Works on a copy of ${dataCopy.app}` : dataAsked ? waits(dataAsked) ? "A copy waits for an admin" : "A copy is on its way" : "Its own empty data"}</span></span>
  </div>
  {#if dataAsked}<span class="ap-a"><a class="lk" href={itemPath("/changes", dataAsked.name)}>See the request ›</a></span>{/if}
</div>

{#if !dataCopy && !dataAsked}
  <p class="ax-says">A copy from the last backup, never the live data. It replaces what {title} holds now{admin ? "" : ", once an admin approves it"}.</p>
  {#if sources}
    <div class="ax-card">
      {#each sources as s (s.app)}
        <Row title={s.title} note={s.fits ? `${quantity(s.size)}, from ${ago(s.at)}` : "No machine has room for it: free disk first"}>
          {#snippet lead()}<AppIcon title={s.title} mark={mark(logoKeys({ name: s.app, title: s.title }))} size={32} />{/snippet}
          {#snippet trail()}<button class="b" disabled={busy || !s.fits} onclick={() => askCopy(s.app)}>{admin ? "Take a copy" : "Ask an admin"}</button>{/snippet}
        </Row>
      {:else}<p class="ax-note">No company database has a backup yet.</p>{/each}
    </div>
  {:else if !failed}<p class="ax-note">Reading the company's databases …</p>{/if}
{/if}
{#if failed}<Failure error={failed} doing="reading the data {title} can copy" onretry={() => tries++} />{/if}
