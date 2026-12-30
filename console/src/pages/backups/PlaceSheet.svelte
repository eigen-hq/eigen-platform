<script lang="ts">
  // One more place for the backups (E-565): an S3 bucket the cell checks
  // and then keeps a copy of every backup in; or a place there is, with
  // how its copies went and the way to remove it.
  import { quoted } from "../../lib/text";
  import { byWhom } from "../../lib/who";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { emptyForm, hetznerRegions, requestOf } from "../../lib/backup";
  import { bytes } from "../../lib/change";
  import Failure from "../../lib/ui/Failure.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import CopyTo from "./CopyTo.svelte";
  import Online from "./Online.svelte";
  import { checkFailed, placeName, placeTag, placeTitle, when } from "./backups";
  import Notice from "../../lib/ui/Notice.svelte";

  type S = components["schemas"];
  let { place, target, admin, onchanged, onclose }: { place?: S["BackupPlace"]; target: S["BackupTarget"]; admin: boolean; onchanged: () => Promise<void>; onclose: () => void } = $props();

  const hostOf = (t: S["BackupTarget"]) => t.host ?? URL.parse(t.endpoint ?? "")?.hostname ?? "";
  // Adding: the form, then the check the operator runs.
  // At the company that has the first copy a second one would go with the account, so the form starts elsewhere then.
  // svelte-ignore state_referenced_locally
  let form = $state({ ...emptyForm(), region: hetznerRegions[2].id as string, provider: /\.your-(objectstorage\.com|storagebox\.de)$/.test(hostOf(target)) ? ("other" as const) : ("hetzner" as const) });
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let asked = $state<S["BackupTarget"] | null>(null);
  // The check of this place: the polled one once it is as new as the one asked for.
  const check = $derived.by(() => {
    const mine = asked?.placeCheck;
    if (!mine) return undefined;
    const polled = target.placeCheck;
    return polled && polled.place === mine.place && Date.parse(polled.at) >= Date.parse(mine.at) ? polled : mine;
  });
  const added = $derived(check?.state === "passed" ? target.places?.find((p) => p.name === check.place) : undefined);

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    busy = true;
    failed = null;
    const { type: _, ...body } = requestOf(form);
    const title = form.provider === "hetzner" ? `Hetzner ${hetznerRegions.find((r) => r.id === form.region)?.city}` : URL.parse(form.endpoint.trim())?.hostname.slice(0, 60);
    const name = placeName(title ?? "", (target.places ?? []).map((p) => p.name));
    try {
      asked = must(await api.PUT("/v0/backup-places/{name}", { params: { path: { name } }, body: { ...body, endpoint: body.endpoint!, accessKey: body.accessKey!, secretKey: body.secretKey!, title } }));
      form.secretKey = "";
      await onchanged();
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }

  // A place there is: removing it, after a confirm.
  let removing = $state(false);
  let gone = $state(false);
  async function remove() {
    if (!place || busy) return;
    busy = true;
    failed = null;
    try {
      must(await api.DELETE("/v0/backup-places/{name}", { params: { path: { name: place.name } } }));
      gone = true;
      await onchanged();
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }

  const ofPlace = $derived(place ? placeTag(place) : undefined);
  const c = $derived(place?.copy);
</script>

{#if place}
  {#if gone}
    <Notice>{placeTitle(place)} is removed: no copy goes there any more. What it holds stays at {place.where}; delete it there once you no longer need it.</Notice>
    <p class="more"><button class="lk" onclick={onclose}>Close</button></p>
  {:else}
    <CopyTo
      title={placeTitle(place)}
      icon={place.local ? "lan" : "cloud"}
      state={!c ? "none" : c.state === "failed" ? "failed" : c.state === "copying" || !c.current ? "copying" : "ok"}
      note={!c
        ? "first copy soon"
        : c.state === "failed"
          ? `failed${c.ended ? ` ${when(c.ended)}` : ""}`
          : c.state === "copying" && !c.copied
            ? "first copy on its way"
            : [c.bytes && bytes(c.bytes), `up to ${when(c.holds ?? c.copied ?? c.started)}`].filter(Boolean).join(", ")}
    />
    {#if c?.state === "failed"}<p class="lead">The backups themselves are safe in {target.where}. I try again within the hour.</p>{/if}
    {#if c?.state === "failed" && c.message}
      <div class="why"><Failure error={quoted(`The last copy to ${placeTitle(place)} failed.`, c.message)} doing={`the copy of the backups to ${placeTitle(place)}`} /></div>
    {/if}
    <Tech
      cells={[
        ["Where", place.where],
        ["Folder", place.root],
        ["Last copy", ofPlace?.tag ?? ""],
        ["Holds", c?.bytes ? bytes(c.bytes) : "not measured yet"],
        ["Added", `${when(place.added)}${place.by ? ` by ${byWhom(place.by)}` : ""}`],
        ["Set aside", `${place.root}.removed: what a copy would delete waits there through the retention`],
      ]}
    />
    {#if admin}
      {#if failed}<Failure error={failed} doing="removing the place" onretry={remove} />{/if}
      {#if removing}
        <div class="confirm">
          <span>No copy goes to {placeTitle(place)} any more. What it holds stays there.</span>
          <button class="b p" disabled={busy} onclick={remove}>{busy ? "Removing …" : "Remove it"}</button>
          <button class="b" onclick={() => (removing = false)}>Cancel</button>
        </div>
      {:else}
        <p class="more"><button class="b" onclick={() => (removing = true)}>Remove this place</button></p>
      {/if}
    {/if}
  {/if}
{:else if added}
  <Notice>{placeTitle(added)} passed its check and is added. The first copy starts now.</Notice>
  {#if check?.state === "passed" && check.message}<p class="more">{check.message}</p>{/if}
  <p class="more"><button class="lk" onclick={onclose}>Close</button></p>
{:else if check?.state === "checking"}
  <Notice kind="wait">Checking {check.target} with a small file. This takes two minutes at most.</Notice>
{:else}
  <form onsubmit={add}>
    <p class="lead">One copy is safe already. A second one at another company also helps if the first closes or locks your account.</p>
    {#if check?.state === "failed"}<div class="why"><Failure error={checkFailed(check.target, check.message)} doing="adding a place for the backups" /></div>{/if}
    {#if failed}<Failure error={failed} />{/if}
    <span class="cap2">Where</span>
    <Seg bind:value={form.provider} options={[["hetzner", "Hetzner Object Storage", "hetzner"], ["other", "Another service"]]} label="Where" />
    <Online bind:form />
    <div class="send"><button class="b" class:p={form.provider !== "hetzner" || (!!form.accessKey.trim() && !!form.secretKey.trim())} disabled={busy}>{busy ? "Asking …" : "Check and add"}</button></div>
  </form>
{/if}

<style>
  form {
    display: grid;
    gap: 12px;
    font-size: var(--t-sm);
  }
  .lead {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .why {
    margin-bottom: var(--s3);
  }
  .more {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
  .confirm {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: var(--s3);
    font-size: var(--t-sm);
  }
  .confirm span {
    flex: 1 1 240px;
  }
  .send {
    margin-top: 4px;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
</style>
