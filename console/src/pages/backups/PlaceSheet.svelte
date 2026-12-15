<script lang="ts">
  // One more place for the backups (E-565): an S3 bucket the cell checks
  // and then keeps a copy of every backup in; or a place there is, with
  // how its copies went and the way to remove it.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { hetznerEndpoint, hetznerRegions } from "../../lib/backup";
  import { bytes } from "../../lib/change";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { placeName, placeTag, placeTitle, plainOf, when } from "./backups";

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
    <p class="lead">
      {#if !c}It passed its check. The first copy starts once no backup runs.
      {:else if c.state === "failed"}The last copy to it failed{c.ended ? ` ${when(c.ended)}` : ""}. The backups themselves are safe in {target.where}; I try again within the hour.
      {:else if c.state === "copying"}I am copying {c.copied ? "the newest backups" : "every backup"} there now{c.copied ? `; it holds everything up to ${when(c.holds ?? c.copied)}` : ". The first copy takes a while for large backups"}.
      {:else if c.current}It holds every backup, up to {when(c.holds ?? c.copied ?? c.started)}{c.bytes ? `, ${bytes(c.bytes)} in all` : ""}.
      {:else}It holds the backups up to {when(c.holds ?? c.started)}; the newest follows once no backup runs.{/if}
      {#if place.local}It is on your own network.{/if}
      The copies are encrypted with your backup key, as in {target.where}.
    </p>
    {#if c?.state === "failed" && c.message}
      <p class="why"><Icon name="warn" size={14} /><span>{plainOf(c.message)}</span></p>
      {#if ask.can}<p class="more"><button class="b" onclick={() => ask.open(`The copy of our backups to ${placeTitle(place)} (${place.where}) failed: ${c.message}. Why, and what do we do?`, "Backups")}>Ask the agent</button></p>{/if}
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
  <p class="said" role="status"><Ok text="Done" /><span>{placeTitle(added)} passed its check and is added. The first copy of every backup starts now; for large backups it takes a while, and this page shows how far it got.</span></p>
  <p class="more"><button class="lk" onclick={onclose}>Close</button></p>
{:else if check?.state === "checking"}
  <p class="said" role="status"><span class="dot"></span><span>Checking {check.target}: I write a small file there, read it back and delete it. This takes a few seconds, at most two minutes.</span></p>
{:else}
  <form onsubmit={add}>
    <p class="lead">A second place keeps a copy of every backup, so a lost provider or a lost machine leaves another copy. Best is another provider, another location, or a machine in your office that speaks S3.</p>
    {#if check?.state === "failed"}<p class="why"><Icon name="warn" size={14} /><span>{check.target} did not pass its check: {check.message || "it gave no reason"}. Nothing was added; fix it and try again.</span></p>{/if}
    {#if failed}<Failure error={failed} />{/if}
    <label>What do you call it?<input bind:value={title} required maxlength="60" autocomplete="off" placeholder="Office NAS, Second provider" /></label>
    <span class="cap2">Where</span>
    <Seg bind:value={provider} options={[["hetzner", "Hetzner Object Storage"], ["other", "Another S3 service"]]} label="Where" />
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
  .said,
  .why {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .said,
  .why {
    display: flex;
    gap: 8px;
    align-items: baseline;
  }
  .why {
    color: var(--bad);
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
