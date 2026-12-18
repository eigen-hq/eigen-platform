<script lang="ts">
  // The cell's places (E-545): offices and partners by name, so a rule says
  // "from Office Berlin" and never an address. They belong to the cell, not
  // to one app: a place that changes changes every door that names it.
  import { api, must } from "../../../../lib/api/client";
  import type { components } from "../../../../lib/api/schema";
  import { plural } from "../../../../lib/text";
  import Failure from "../../../../lib/ui/Failure.svelte";
  import Row from "../../../../ds/page/Row.svelte";

  type Place = components["schemas"]["Place"];
  let { admin, title = (app: string) => app, onchange }: { admin: boolean; /** An app's title by its name. */ title?: (app: string) => string; onchange?: () => void } = $props();
  let places = $state<Place[] | null>(null);
  let failed = $state<unknown>(null);
  let edit = $state<{ name: string; addresses: string; why: string; old: boolean } | null>(null);
  let sure = $state("");
  let busy = $state(false);

  async function read() {
    failed = null;
    try {
      places = must(await api.GET("/v0/places")).places ?? [];
    } catch (e) {
      failed = e;
    }
  }
  read();
  async function write(what: () => Promise<unknown>) {
    busy = true;
    failed = null;
    try {
      await what();
      edit = null;
      sure = "";
      await read();
      onchange?.();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const save = () => {
    const x = edit!;
    void write(async () => must(await api.PUT("/v0/places/{place}", { params: { path: { place: x.name.trim() } }, body: { addresses: x.addresses.split(/[\s,;]+/).filter(Boolean), why: x.why.trim() || undefined } })));
  };
  const drop = (name: string) => write(async () => must(await api.DELETE("/v0/places/{place}", { params: { path: { place: name } } })));
  const open = (p?: Place) => ((failed = null), (edit = { name: p?.name ?? "", addresses: (p?.addresses ?? []).join("\n"), why: p?.why ?? "", old: !!p }));
</script>

{#snippet form()}
  <form class="ax-form pf" onsubmit={(e) => (e.preventDefault(), save())}>
    {#if !edit!.old}<label class="ax-fl">Its name<input bind:value={edit!.name} maxlength="63" required placeholder="Office Berlin" /></label>{/if}
    <label class="ax-fl">Its addresses on the internet<textarea bind:value={edit!.addresses} rows="3" required spellcheck="false" placeholder="203.0.113.7"></textarea><small>One per line, or a range such as 203.0.113.0/28. The office's internet provider names it, or open a page such as "what is my IP" from there.</small></label>
    <label class="ax-fl">What it is, if the name does not say it<input bind:value={edit!.why} maxlength="200" /></label>
    <div class="ax-acts"><button class="b p" disabled={busy || !edit!.name.trim() || !edit!.addresses.trim()}>Save</button><button type="button" class="b" onclick={() => (edit = null)}>Cancel</button></div>
  </form>
{/snippet}

<p class="ax-says">Offices, partners and homes the cell knows by name. A rule names the place; when its address changes, you change it once here.</p>
{#if failed}<Failure error={failed} doing="changing the cell's places" onretry={places ? undefined : read} />{/if}
{#if places}
  <div class="ax-card">
    {#each places as p (p.name)}
      <Row icon="home" title={p.name!} note={[p.why, p.addresses?.join(", "), p.usedBy?.length ? `named by ${p.usedBy.map(title).join(", ")}` : "no rule names it yet"].filter(Boolean).join("; ")}>
        {#snippet trail()}
          {#if admin}
            {#if sure === p.name}<button class="b p" disabled={busy} onclick={() => drop(p.name!)}>Yes, take it away</button><button class="b" onclick={() => (sure = "")}>Cancel</button>
            {:else}<button class="lk" onclick={() => open(p)}>Change ›</button><button class="lk" onclick={() => (sure = p.name!)}>Remove</button>{/if}
          {/if}
        {/snippet}
      </Row>
      {#if edit?.old && edit.name === p.name}<div class="ax-open">{@render form()}</div>{/if}
    {:else}<p class="ax-note none">No place yet. Name your office, and an app can open only from there.</p>{/each}
  </div>
  {#if admin}
    {#if edit && !edit.old}<div class="ax-card new">{@render form()}</div>{:else}<div class="ax-acts add"><button class="b" onclick={() => open()}>Add a place</button><small>{places.length ? plural(places.length, "place") : ""}</small></div>{/if}
  {/if}
{:else if !failed}<p class="ax-note">Reading the places …</p>{/if}

<style>
  .new {
    margin-top: 8px;
  }
  .pf {
    padding: 12px 0;
  }
  .none {
    margin: 8px 0;
  }
  .add {
    margin-top: var(--s3);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
