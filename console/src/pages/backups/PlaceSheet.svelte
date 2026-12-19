<script lang="ts">
  // One more place for the backups (E-565): an S3 bucket the cell checks
  // and then keeps a copy of every backup in; or a place there is, with
  // how its copies went and the way to remove it.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { hetznerEndpoint, hetznerRegions } from "../../lib/backup";
  import { bytes } from "../../lib/change";
  import Failure from "../../lib/ui/Failure.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import CopyTo from "./CopyTo.svelte";
  import { checkFailed, placeName, placeTag, placeTitle, plainOf, quoted, sentenceOf, when } from "./backups";

  type S = components["schemas"];
  let { place, target, admin, onchanged, onclose }: { place?: S["BackupPlace"]; target: S["BackupTarget"]; admin: boolean; onchanged: () => Promise<void>; onclose: () => void } = $props();

  // Adding: the form, then the check the operator runs.
  let title = $state("");
  let provider = $state<"hetzner" | "other">("hetzner");
  let region = $state<string>(hetznerRegions[2].id);
  let endpoint = $state("");
  let otherRegion = $state("");
  let bucket = $state("");
  let accessKey = $state("");
  let secretKey = $state("");
  let privateNetwork = $state(false);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let asked = $state<S["BackupTarget"] | null>(null);
  const plain = $derived(provider === "other" && /^http:\/\//i.test(endpoint.trim()));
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
    const hetzner = provider === "hetzner";
    const name = placeName(title, (target.places ?? []).map((p) => p.name));
    try {
      asked = must(
        await api.PUT("/v0/backup-places/{name}", {
          params: { path: { name } },
          body: {
            title: title.trim() || undefined,
            endpoint: hetzner ? hetznerEndpoint(region) : endpoint.trim(),
            region: (hetzner ? region : otherRegion.trim()) || undefined,
            bucket: bucket.trim(),
            accessKey: accessKey.trim(),
            secretKey: secretKey.trim(),
            privateNetwork: (plain && privateNetwork) || undefined,
          },
        }),
      );
      secretKey = "";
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
    <p class="said" role="status"><Ok text="Done" /><span>{placeTitle(place)} is removed: no copy goes there any more. What it holds stays at {place.where}; delete it there once you no longer need it.</span></p>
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
      <div class="why"><Failure error={quoted(`The last copy to ${placeTitle(place)} failed.`, c.message)} doing={`the copy of the backups to ${placeTitle(place)}`} /><p>{sentenceOf(plainOf(c.message))}</p></div>
    {/if}
    <Tech
      cells={[
        ["Where", place.where],
        ["Folder", place.root],
        ["Last copy", ofPlace?.tag ?? ""],
        ["Holds", c?.bytes ? bytes(c.bytes) : "not measured yet"],
        ["Added", `${when(place.added)}${place.by ? ` by ${place.by}` : ""}`],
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
  <p class="said" role="status"><Ok text="Done" /><span>{placeTitle(added)} passed its check and is added. The first copy starts now.</span></p>
  <p class="more"><button class="lk" onclick={onclose}>Close</button></p>
{:else if check?.state === "checking"}
  <p class="said" role="status"><span class="dot"></span><span>Checking {check.target} with a small file. At most two minutes.</span></p>
{:else}
  <form onsubmit={add}>
    <CopyTo title={title.trim() || "The new place"} state="none" note="another provider or city is best" />
    {#if check?.state === "failed"}<div class="why"><Failure error={checkFailed(check.target, check.message)} doing="adding a place for the backups" /><p>{sentenceOf(plainOf(check.message))}</p></div>{/if}
    {#if failed}<Failure error={failed} />{/if}
    <label>What do you call it?<input bind:value={title} required maxlength="60" autocomplete="off" placeholder="Office NAS, Second provider" /></label>
    <span class="cap2">Where</span>
    <Seg bind:value={provider} options={[["hetzner", "Hetzner Object Storage", "hetzner"], ["other", "Another S3 service"]]} label="Where" />
    {#if provider === "hetzner"}
      <span class="cap2">Location</span>
      <Seg bind:value={region} options={hetznerRegions.map((r) => [r.id, r.city] as [string, string])} label="Location" />
    {:else}
      <label>Endpoint<input type="url" bind:value={endpoint} required autocomplete="off" spellcheck="false" placeholder="https://s3.example.com or http://192.168.1.20:3900" /></label>
      <label>Region, optional<input bind:value={otherRegion} autocomplete="off" spellcheck="false" placeholder="us-east-1" /></label>
      {#if plain}<label class="pick"><input type="checkbox" bind:checked={privateNetwork} />It is on our own network, on purpose: plain http to a private address</label>{/if}
    {/if}
    <label>Bucket<input bind:value={bucket} required autocomplete="off" spellcheck="false" placeholder="cell-copies" /></label>
    <label>Access key<input bind:value={accessKey} required autocomplete="off" spellcheck="false" /></label>
    <label>Secret key<input type="password" bind:value={secretKey} required autocomplete="new-password" /></label>
    <div class="send"><button class="b p" disabled={busy || !title.trim()}>{busy ? "Asking …" : "Check and add"}</button></div>
  </form>
{/if}

<style>
  form {
    display: grid;
    gap: 12px;
    font-size: var(--t-sm);
  }
  label {
    display: grid;
    gap: 4px;
    color: var(--mute);
  }
  input:not([type="checkbox"]) {
    height: 36px;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--ink);
  }
  .lead,
  .said {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
  }
  .why {
    margin-bottom: var(--s3);
  }
  .why p {
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warn);
    flex: none;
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
