<script lang="ts">
  // An app's address (E-560, the design's Adresse): where it answers and
  // from where people may open it, switched as on the app's page, and
  // until when its certificate keeps it encrypted (E-566) for who reads
  // the certificates.
  import { api, must } from "../../../lib/api/client";
  import { certOf, shortDay } from "../../../lib/addressview";
  import type { components } from "../../../lib/api/schema";
  import { logoKeys, mark } from "../../../lib/logos";
  import { reaches, reachLine, type Reach } from "../../../lib/phase";
  import AppIcon from "../../AppIcon.svelte";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, maybe, Reading, waits, type Props } from "./read.svelte";

  type App = components["schemas"]["App"];
  let { b, onhide }: Props = $props();
  const admin = isAdmin();

  const r = new Reading(async () => {
    const [app, certs] = await Promise.all([api.GET("/v0/apps/{name}", { params: { path: { name: b.subject ?? "" } } }).then(must), maybe(api.GET("/v0/certificates").then(must))]);
    return { app, certs: certs?.certificates };
  }, () => onhide());
  const act = new Act(r.run);
  const short = { anyone: "Anyone", signedIn: "Signed in", network: "Office only" } as const;
  const opens = { anyone: "opens for anyone who reaches the cell", signedIn: "opens only for people signed in to the cell", network: "opens only from your company's network" } as const;
  const host = (url: string) => url.replace(/^https?:\/\//, "").replace(/\/$/, "");

  const set = (a: App, to: Reach) =>
    act.run("reach", async () => {
      const c = must(await api.PUT("/v0/apps/{name}/reach", { params: { path: { name: a.name } }, body: { reach: to, reason: `${a.title || a.name}: ${short[to].toLowerCase()}, from an agent's answer in the console` } }));
      return waits(c) ? "Asked for. It waits for approval under Changes." : `${reachLine(to)}, from now on.`;
    });
</script>

<Frame {r} {act} reading="loading the address of {b.subject}" doing="the address of {b.subject}" gone="{b.subject} is no longer in the cell.">
  {#snippet children(g)}
    {@const a = g.app}
    {@const now = a.reach as Reach | ""}
    {@const cert = a.url && g.certs ? certOf(host(a.url), g.certs) : undefined}
    <Row title={a.url ? host(a.url) : a.title || a.name} note="{a.title || a.name} · {now ? opens[now] : 'nobody opens it in a browser'}">
      {#snippet lead()}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={32} />{/snippet}
      {#snippet trail()}
        {#if cert?.late}<span class="late" title={cert.why}>certificate not renewed</span>{:else if cert?.notAfter}<time>encrypted until {shortDay(cert.notAfter)}</time>{/if}
      {/snippet}
    </Row>
    {#if admin && now && !a.owner}
      <div class="pline">
        <span class="seg2" role="group" aria-label="From where people open it">
          {#each reaches as x (x.reach)}<button type="button" class:on={now === x.reach} aria-pressed={now === x.reach} title={x.hint} disabled={!!act.busy} onclick={() => now !== x.reach && set(a, x.reach)}>{short[x.reach]}</button>{/each}
        </span>
      </div>
    {/if}
  {/snippet}
</Frame>

<style>
  .late {
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--bad);
    white-space: nowrap;
  }
  .pline {
    padding-left: 44px;
  }
  .seg2 button {
    border: 0;
    background: none;
    font: inherit;
    color: var(--mute);
    padding: 4px 12px;
    border-radius: var(--r-pill);
    cursor: pointer;
    white-space: nowrap;
  }
  .seg2 button.on {
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow-sm);
  }
</style>
