<script lang="ts">
  // Cloud storage for the backups (E-1327), the same for the first place and
  // for one more: its address, the two keys to it and nothing else. The folder
  // there is the platform's own work; who has one names it one click deeper.
  // Where to get the three is the same at every company (E-1880).
  import { plainHttp, type TargetForm } from "../../lib/backup";
  import { fetches, pasted as inOneGo } from "../../lib/fetching";
  import { provider } from "../../shell/provider.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { form = $bindable(), existing = false, lead = false, onpasted }: { form: TargetForm; /** It holds copies already: no new folder. */ existing?: boolean; /** Nothing is here yet, so the way to the keys comes first. */ lead?: boolean; /** All three are here and the last one was pasted: what comes next needs no press of its own (E-1520). */ onpasted?: () => void } = $props();

  let adjusting = $state(false);
  function how() {
    // Whoever comes back from there, also in another tab, finds this question again.
    fetches("storage");
    provider.open("backup-storage");
  }
  function put(at: "endpoint" | "accessKey" | "secretKey", now: string) {
    const whole = inOneGo(form[at], now);
    form[at] = now;
    if (whole && !existing && !adjusting && !plainHttp(form) && form.endpoint.trim() && form.accessKey.trim() && form.secretKey.trim()) onpasted?.();
  }
  const empty = $derived(!form.endpoint.trim() && !form.accessKey.trim() && !form.secretKey.trim());
</script>

<div class="online">
  <button type="button" class="b how" class:p={lead && empty} onclick={how}>Show me how to get these</button>
  <label>Its address (Endpoint)<input bind:value={() => form.endpoint, (v) => put("endpoint", v)} required inputmode="url" placeholder="https://s3.example.com" autocomplete="off" spellcheck="false" /></label>
  <div class="pair">
    <label>Access key (like a user name)<input bind:value={() => form.accessKey, (v) => put("accessKey", v)} required autocomplete="off" spellcheck="false" /></label>
    <label>Secret key (like a password)<input type="password" bind:value={() => form.secretKey, (v) => put("secretKey", v)} required autocomplete="new-password" /></label>
  </div>
  {#if existing}
    <label>Bucket (the folder there)<input bind:value={form.bucket} required autocomplete="off" spellcheck="false" /></label>
  {/if}
  {#if adjusting || existing}
    {#if !existing}<label>Bucket, only if you have one there already<input bind:value={form.bucket} autocomplete="off" spellcheck="false" /></label>{/if}
    <label>Region, only if they name one<input bind:value={form.region} placeholder="eu-central-1" autocomplete="off" spellcheck="false" /></label>
  {:else}
    <p class="mine"><Icon name="check" size={14} /><span>I make the folder there myself. <button type="button" class="lk" onclick={() => (adjusting = true)}>Change</button></span></p>
  {/if}
  {#if plainHttp(form)}<label class="pick"><input type="checkbox" bind:checked={form.privateNetwork} />It stands in our own network, so it may answer without encryption</label>{/if}
</div>

<style>
  .online {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 12px;
  }
  .how {
    justify-self: start;
    font-size: var(--t-sm);
  }
  .mine {
    display: flex;
    gap: 8px;
    margin: 0;
    font-size: var(--t-sm);
    line-height: 20px;
    color: var(--mute);
  }
  .mine > :global(svg) {
    flex: none;
    height: 20px;
    color: var(--ok);
  }
  label {
    display: grid;
    gap: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  input:not([type="checkbox"]) {
    width: 100%;
    min-width: 0;
    height: 36px;
    padding: 0 12px;
    font: inherit;
    font-size: var(--t-sm);
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--ink);
  }
</style>
