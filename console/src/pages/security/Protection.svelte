<script lang="ts">
  // How the cell protects itself, to switch and tune (E-541): the gates with
  // their switches and numbers, and who always gets in. Before a gate opens
  // it says what could go wrong. Every change applies at once and can be
  // taken back right here.
  import { api, applied } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { edgeToday } from "../../lib/layers";
  import { ceiling, isOn, LISTS, settingsOf, was, type Change, type Field, type Guard, type Reputation } from "../../lib/protections";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Gates from "./Gates.svelte";
  import Notice from "../../lib/ui/Notice.svelte";

  type Protection = components["schemas"]["Protection"];
  let { protection, admin, only, onchanged }: { protection: Protection; admin: boolean; /** Only these, such as the limits for mail. */ only?: Guard["key"][]; onchanged: (p: Protection) => void } = $props();

  const s = $derived(settingsOf(protection));
  // The small forms under the gates, one at a time.
  let form = $state<"" | "office" | "lists">("");

  // A new cap starts every app anew, so those that run get it in the update window (E-1247).
  const NIGHT = "Saved. For this every app starts anew, so I do it in tonight's quiet hours.";
  const heard = (g: Guard, said: string) => (g.key === "bandwidth" ? NIGHT : said);
  let busy = $state("");
  let sure = $state("");
  let draft = $state<Partial<Record<Field, string>>>({});
  let failed = $state<{ key: string; error: unknown; again: () => void }>();
  let done = $state<{ key: string; said: string; back?: Change }>();

  async function put(key: string, change: Change, said: string, back?: Change): Promise<boolean> {
    busy = key;
    failed = undefined;
    try {
      onchanged(applied(await api.PUT("/v0/protection", { body: change })));
      done = { key, said, back };
      sure = "";
      draft = {};
      return true;
    } catch (error) {
      failed = { key, error, again: () => void put(key, change, said, back) };
      return false;
    } finally {
      busy = "";
    }
  }
  const held = (g: Guard) => g.fields.some((f) => ceiling(protection, f.key) > 0);
  function flip(g: Guard) {
    if (isOn(s, g.key)) return g.extra ? void put(g.key, g.off, heard(g, "It is open."), was(s, g)) : void (sure = sure === g.key ? "" : g.key);
    // Known attacks are caught by the same watch that bans, so it goes on with it.
    const on = g.key === "appSec" && !s.bans ? { ...g.on, bans: true } : g.on;
    void put(g.key, on, heard(g, "Closed, for every app within a minute."), was(s, g));
  }
  const value = (f: Field) => draft[f] ?? String(s[f]);
  const changed = (g: Guard) => g.fields.some((f) => draft[f.key] !== undefined && Number(draft[f.key]) !== s[f.key]);
  const valid = (g: Guard) => g.fields.every((f) => /^\d+$/.test(value(f.key)) && Number(value(f.key)) > 0);
  const save = (g: Guard) => put(g.key, Object.fromEntries(g.fields.map((f) => [f.key, Number(value(f.key))])), heard(g, "Saved. It holds within a minute."), was(s, g));

  // The office: addresses that are never refused.
  let address = $state("");
  async function addOffice() {
    const a = address.trim();
    if (a && (await put("office", { office: [...s.office, a] }, `${a} is never refused.`, { office: s.office }))) address = "";
  }

  // The lists of known spam senders.
  let picked = $state<Reputation>();
  let other = $state("");
  let key = $state("");
  const rest = $derived(LISTS.filter((l) => !s.reputation.some((r) => r.zone === l.zone)));
  const zones = $derived(s.reputation.map((r) => ({ zone: r.zone })));
  async function addList(zone: string) {
    if (await put("lists", { reputation: [...zones, { zone }], ...(key ? { reputationKey: key } : {}) }, "It is on. The mail server asks it within 10 minutes.", { reputation: zones })) {
      picked = undefined;
      other = "";
    }
    key = "";
  }
</script>

{#snippet outcome(k: string)}
  {#if failed?.key === k}<Failure error={failed.error} onretry={failed.again} />{/if}
  {#if done?.key === k}
    <Notice>{done.said} {#if done.back}{@const back = done.back}<button type="button" class="lk" disabled={busy === k} onclick={() => put(k, back, "Put back as it was.")}>Undo</button>{/if}</Notice>
  {/if}
{/snippet}

<Gates {s} {only} {admin} caught={edgeToday(protection).caught} {busy} most={(f) => ceiling(protection, f)} {value} onflip={flip} oninput={(f, v) => (draft[f] = v)}>
  {#snippet after(g)}
    {#if changed(g)}<div class="acts"><button type="button" class="b p" disabled={busy === g.key || !valid(g)} onclick={() => save(g)}>Save</button><button type="button" class="b" onclick={() => (draft = {})}>Discard</button></div>{/if}
    {#if sure === g.key}<div class="cfm"><span>{g.risk}</span><button type="button" class="b p" disabled={busy === g.key} onclick={() => put(g.key, g.off, heard(g, "It is open."), was(s, g))}>Open it</button><button type="button" class="b" onclick={() => (sure = "")}>Keep it closed</button></div>{/if}
    {@render outcome(g.key)}
  {/snippet}
</Gates>

{#if !only}
  <div class="more">
    <div class="ln">
      <span class="h"><Icon name="lan" size={16} />Always gets in</span>
      {#each s.office as o (o)}<span class="tag">{o}{#if admin}<button type="button" aria-label="Remove {o}" disabled={busy === "office"} onclick={() => put("office", { office: s.office.filter((x) => x !== o) }, `${o} is treated like any other address again.`, { office: s.office })}><Icon name="x" size={11} /></button>{/if}</span>{/each}
      {#if admin}<button type="button" class="b add1" aria-expanded={form === "office"} onclick={() => (form = form === "office" ? "" : "office")}><Icon name="plus" size={13} />Your office</button>{:else if !s.office.length}<small>nobody</small>{/if}
    </div>
    {#if form === "office" && admin}<form class="add" onsubmit={(e) => (e.preventDefault(), addOffice())}><input type="text" bind:value={address} placeholder="203.0.113.7" aria-label="Your office's address on the internet" autocomplete="off" spellcheck="false" /><button class="b p" disabled={!address.trim() || busy === "office"}>Add</button></form>{/if}
    {@render outcome("office")}
    <div class="ln">
      <span class="h"><Icon name="mail" size={16} />Asked about spam</span>
      {#each s.reputation as r (r.zone)}<span class="tag">{r.name}{#if admin}<button type="button" aria-label="Switch off {r.name}" disabled={busy === "lists"} onclick={() => put("lists", { reputation: zones.filter((z) => z.zone !== r.zone) }, `${r.name} is not asked any more.`, r.keyed ? undefined : { reputation: zones })}><Icon name="x" size={11} /></button>{/if}</span>{/each}
      {#if admin}<button type="button" class="b add1" aria-expanded={form === "lists"} onclick={() => (form = form === "lists" ? "" : "lists")}><Icon name="plus" size={13} />A list</button>{:else if !s.reputation.length}<small>nobody</small>{/if}
    </div>
    {#if form === "lists" && admin}
      <div class="lists">
        {#each rest as l (l.zone)}<button type="button" class="chip" class:on={picked?.zone === l.zone} aria-pressed={picked?.zone === l.zone} onclick={() => ((picked = picked?.zone === l.zone ? undefined : l), (key = ""))}>{l.name}</button>{/each}
        <button type="button" class="chip" class:on={picked?.zone === ""} aria-pressed={picked?.zone === ""} onclick={() => ((picked = picked?.zone === "" ? undefined : { zone: "", name: "Another list", terms: "I do not know its terms. Read them at the list's site before you switch it on." }), (key = ""))}>Another list</button>
      </div>
      {#if picked}
        {@const p = picked}
        <form class="frm pick" onsubmit={(e) => (e.preventDefault(), addList(p.zone || other.trim().toLowerCase()))}>
          <p class="sh-p">{p.terms} Each question leaves your cell.{#if p.termsUrl} <a class="lk" href={p.termsUrl} target="_blank" rel="noreferrer">Its terms ›</a>{/if}</p>
          {#if !p.zone}<label>The list's address<input type="text" bind:value={other} placeholder="bl.example.org" autocomplete="off" spellcheck="false" /></label>{/if}
          {#if p.keyed}<label>Your account's key<input type="password" bind:value={key} autocomplete="off" /><small>No agent sees it.</small></label>{/if}
          <div class="acts"><button class="b p" disabled={busy === "lists" || (!p.zone && !other.trim()) || (p.keyed && !key)}>Switch it on</button></div>
        </form>
      {/if}
    {/if}
    {@render outcome("lists")}
  </div>
{/if}

<style>
  .acts {
    display: flex;
    gap: 6px;
    margin: 6px 0 10px;
  }
  .cfm {
    margin-bottom: 10px;
    background: var(--bg-page);
  }
  .more {
    display: grid;
    gap: 10px;
    margin-top: var(--s5);
  }
  .ln {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 8px;
    font-size: var(--t-sm);
  }
  .h {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-width: 168px;
    color: var(--t2);
  }
  .ln small {
    color: var(--mute);
  }
  .tag {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    font-weight: 500;
  }
  .tag button {
    display: grid;
    padding: 2px;
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
  }
  input[type="text"] {
    height: 32px;
    padding: 0 10px;
    border: 1px solid var(--edge);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    font-size: var(--t-sm);
  }
  .add {
    display: flex;
    gap: 6px;
    max-width: 340px;
  }
  .add input {
    flex: 1 1 auto;
    min-width: 0;
  }
  .lists {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip {
    height: 30px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .chip.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .pick {
    max-width: 420px;
  }
</style>
