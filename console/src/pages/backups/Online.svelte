<script lang="ts">
  // Online storage for the backups (E-1327), the same for the first place and
  // for one more: where it is made, the two keys to it and nothing else. The
  // folder there is the platform's own work; who has one names it one click deeper.
  import { hetznerRegions, plainHttp, type TargetForm } from "../../lib/backup";
  import { fetches, fetching, pasted as inOneGo } from "../../lib/fetching";
  import { HETZNER } from "../../lib/keyhelp";
  import Icon from "@cell/ui/Icon.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Step from "../../ds/page/Step.svelte";

  let { form = $bindable(), existing = false, begun = $bindable(false), onpasted }: { form: TargetForm; /** It holds copies already: no new folder, no way to an account. */ existing?: boolean; /** They were at the provider, or have the keys: until then only the way there shows, for its words help nobody who is not in front of its page (E-1334). */ begun?: boolean; /** Both keys are here and the last one was pasted: what comes next needs no press of its own (E-1520). */ onpasted?: () => void } = $props();

  let adjusting = $state(false);
  const guided = $derived(form.provider === "hetzner" && !existing);
  const city = $derived(hetznerRegions.find((r) => r.id === form.region)?.city ?? "");
  // Whoever comes back from there, also in another tab, goes on where they left.
  // svelte-ignore state_referenced_locally
  if (form.provider === "hetzner" && !existing && fetching("hetzner")) begun = true;
  function went() {
    begun = true;
    fetches("hetzner");
  }
  function key(at: "accessKey" | "secretKey", now: string) {
    const whole = inOneGo(form[at], now);
    form[at] = now;
    if (whole && guided && !adjusting && form.accessKey.trim() && form.secretKey.trim()) onpasted?.();
  }
  const pasted = $derived(!!form.accessKey.trim() && !!form.secretKey.trim());
</script>

{#snippet keys(upper: string, lower: string)}
  <div class="pair">
    <label>{upper}<input bind:value={() => form.accessKey, (v) => key("accessKey", v)} required autocomplete="off" spellcheck="false" /></label>
    <label>{lower}<input type="password" bind:value={() => form.secretKey, (v) => key("secretKey", v)} required autocomplete="new-password" /></label>
  </div>
{/snippet}
{#snippet region()}
  <span class="cap2">Location</span>
  <Seg bind:value={form.region} options={hetznerRegions.map((r) => [r.id, r.city] as [string, string])} label="Location" />
{/snippet}

<div class="online">
  {#if guided}
    <ol class="steps">
      <Step n={1} title="Open Hetzner" note="Sign in, or create an account in about ten minutes. Then choose a project." state={pasted || begun ? "done" : "now"} always>
        <div class="go"><a class="b" class:p={!begun && !pasted} href={HETZNER} target="_blank" rel="noreferrer" onclick={went}>Open Hetzner <span aria-hidden="true">↗</span></a>{#if !begun}<button type="button" class="lk" onclick={went}>I have the keys already</button>{/if}</div>
      </Step>
      <Step n={2} title="Get two keys there" note={begun ? "They let me store there, like a user name and a password. Hetzner shows them only once, so leave that page open until both are here." : "They let me store there, like a user name and a password. I show you what to press once you are there."} state={pasted ? "done" : begun ? "now" : "later"}>
        <ol class="path" aria-label="What to press at Hetzner"><li>Security</li><li>S3 Credentials</li><li>Generate credentials</li></ol>
      </Step>
      <Step n={3} title="Paste both here" note={begun && onpasted ? "Once both are here, I try them right away." : ""} state={pasted ? "now" : "later"} always={begun}>
        {@render keys("The upper one (Access Key)", "The lower one (Secret Key)")}
      </Step>
    </ol>
    {#if !begun}
      <!-- The folder and where it lies come with the keys. -->
    {:else if adjusting}
      {@render region()}
      <label>Bucket, only if you have one there already<input bind:value={form.bucket} autocomplete="off" spellcheck="false" /></label>
    {:else}
      <p class="mine"><Icon name="check" size={14} /><span>I make the folder there myself, in {city}. <button type="button" class="lk" onclick={() => (adjusting = true)}>Change</button></span></p>
    {/if}
  {:else}
    {#if form.provider === "hetzner"}
      {@render region()}
    {:else}
      <label>Its address (Endpoint)<input type="url" bind:value={form.endpoint} required placeholder="https://s3.example.com" autocomplete="off" spellcheck="false" /></label>
    {/if}
    {@render keys("Access key (like a user name)", "Secret key (like a password)")}
    {#if existing}
      <label>Bucket (the folder there)<input bind:value={form.bucket} required autocomplete="off" spellcheck="false" /></label>
    {/if}
    {#if form.provider === "other" && (adjusting || existing)}
      {#if !existing}<label>Bucket, only if you have one there already<input bind:value={form.bucket} autocomplete="off" spellcheck="false" /></label>{/if}
      <label>Region, optional<input bind:value={form.otherRegion} placeholder="us-east-1" autocomplete="off" spellcheck="false" /></label>
    {:else if !existing}
      <p class="mine"><Icon name="check" size={14} /><span>I make the folder there myself. <button type="button" class="lk" onclick={() => (adjusting = true)}>Change</button></span></p>
    {/if}
  {/if}
  {#if plainHttp(form)}<label class="pick"><input type="checkbox" bind:checked={form.privateNetwork} />It stands in our own network, so it may answer without encryption</label>{/if}
</div>

<style>
  .online {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
  }
  .steps {
    margin: var(--s2) 0;
    padding: 0;
  }
  a.b {
    text-decoration: none;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s4);
    font-size: var(--t-sm);
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 12px;
  }
  /* The way through their pages, as one sees it there: button after button. */
  .path {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .path li {
    display: flex;
    align-items: center;
    padding: 4px 12px;
    border-radius: var(--r-md);
    background: var(--tint2);
  }
  .path li:not(:last-child) {
    margin-right: 14px;
    position: relative;
  }
  .path li:not(:last-child)::after {
    content: "";
    position: absolute;
    right: -13px;
    width: 6px;
    height: 6px;
    border: solid var(--mute);
    border-width: 1.5px 1.5px 0 0;
    transform: rotate(45deg);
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
  /* What a switch is about stands as close to it as a label to its field. */
  .cap2 {
    margin-bottom: -8px;
    font-size: var(--t-cap);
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
