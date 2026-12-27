<script lang="ts">
  // An app (E-560, the design's Programm): how it stands, opening its page;
  // one from the catalog that is not set up yet, with Set up as in the
  // catalog. Pausing an app follows once the platform can pause one.
  import { api, ApiError, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { appState } from "../../../lib/home";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { lower } from "../../../lib/weeklog";
  import AppIcon, { type AppState } from "../../AppIcon.svelte";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, missing, Reading, waits, type Props } from "./read.svelte";

  type S = components["schemas"];
  let { b, onhide }: Props = $props();
  const admin = isAdmin();
  const name = () => b.subject ?? "";

  const r = new Reading<{ app?: S["App"]; entry?: S["CatalogEntry"] }>(async () => {
    try {
      return { app: must(await api.GET("/v0/apps/{name}", { params: { path: { name: name() } } })) };
    } catch (e) {
      if (!missing(e)) throw e;
      // Not set up: the catalog's, or gone (its 404 says so).
      return { entry: must(await api.GET("/v0/catalog/{name}", { params: { path: { name: name() } } })) };
    }
  }, () => onhide());
  const act = new Act(r.run);

  const setUp = (e: S["CatalogEntry"], whenRoom = false) =>
    act.run("install", async () => {
      const c = must(await api.POST("/v0/apps", { body: { catalog: e.name, reason: "set up from an agent's answer in the console", ...(whenRoom ? { whenRoom } : {}) } }));
      return whenRoom && !waits(c) ? `${e.title || e.name} installs by itself once there is room.` : waits(c) ? "Asked for. It waits for approval under Changes." : `${e.title || e.name} is being set up. It is ready in a few minutes, with sign-in and backups.`;
    });
  const noRoom = $derived(act.failed?.error instanceof ApiError && act.failed.error.problem.code === "no-room");
  // The badge on its tile, as Start draws it.
  const badge = (a: S["App"]): AppState =>
    a.phase === "Installing" ? "new" : a.phase === "Updating" || a.phase === "RollingBack" || a.phase === "Restoring" ? "upd" : appState(a).tone === "bad" ? "need" : "";
</script>

<Frame {r} {act} reading="loading the app {b.subject}" doing="the app {b.subject}" gone="{b.subject} is no longer in the cell or its catalog.">
  {#snippet children(g)}
    {#if g.app}
      {@const a = g.app}
      {@const st = appState(a)}
      <Row title={a.title || a.name} note="{a.runningVersion || a.version} · {lower(st.label)}" href={itemPath("/apps", a.name)}>
        {#snippet lead()}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} state={badge(a)} size={32} />{/snippet}
      </Row>
    {:else if g.entry}
      {@const e = g.entry}
      <Row title={e.title || e.name} note={e.description || "from the catalog, not set up yet"}>
        {#snippet lead()}<AppIcon title={e.title || e.name} mark={mark(logoKeys(e))} size={32} />{/snippet}
        {#snippet trail()}
          {#if admin}<button type="button" class="b sm p" disabled={!!act.busy} onclick={() => setUp(e, noRoom)}>{noRoom ? "Let it wait" : "Set up"}</button>{/if}
        {/snippet}
      </Row>
    {/if}
  {/snippet}
</Frame>
