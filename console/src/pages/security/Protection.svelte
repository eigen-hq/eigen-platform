<script lang="ts">
  // How the cell protects itself, to switch and tune (E-541): each
  // protection says what it keeps out, and before it goes off what could go
  // wrong. Every change applies at once and can be taken back right here.
  import { api, applied } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { ceiling, GUARDS, isOn, LISTS, settingsOf, was, type Change, type Field, type Guard, type Reputation } from "../../lib/protections";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Switch from "../deploy/Switch.svelte";
  import "../../ds/page/sheet.css";

  type Protection = components["schemas"]["Protection"];
  let { protection, admin, only, onchanged }: { protection: Protection; admin: boolean; /** Only these, such as the limits for mail. */ only?: Guard["key"][]; onchanged: (p: Protection) => void } = $props();

  const s = $derived(settingsOf(protection));
  const groups = $derived(
    ([["in", "What comes in"], ["out", "What goes out"]] as const)
      .map(([side, label]) => ({ label, guards: GUARDS.filter((g) => g.side === side && (!only || only.includes(g.key))) }))
      .filter((g) => g.guards.length),
  );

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
    if (isOn(s, g.key)) return g.extra ? void put(g.key, g.off, "Switched off.", was(s, g)) : void (sure = sure === g.key ? "" : g.key);
    // Known attacks are caught by the same watch that bans, so it goes on with it.
    const on = g.key === "appSec" && !s.bans ? { ...g.on, bans: true } : g.on;
    void put(g.key, on, "It is on. It takes about a minute to reach every app.", was(s, g));
  }
  const value = (f: Field) => draft[f] ?? String(s[f]);
  const changed = (g: Guard) => g.fields.some((f) => draft[f.key] !== undefined && Number(draft[f.key]) !== s[f.key]);
  const valid = (g: Guard) => g.fields.every((f) => /^\d+$/.test(value(f.key)) && Number(value(f.key)) > 0);
  const save = (g: Guard) => put(g.key, Object.fromEntries(g.fields.map((f) => [f.key, Number(value(f.key))])), "Saved. It holds within a minute.", was(s, g));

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

{#snippet after(k: string)}
  {#if failed?.key === k}<Failure error={failed.error} onretry={failed.again} />{/if}
  {#if done?.key === k}
    <p class="did" role="status"><Icon name="check" size={14} /><span>{done.said}</span>{#if done.back}{@const back = done.back}<button type="button" class="lk" disabled={busy === k} onclick={() => put(k, back, "Put back as it was.")}>Undo</button>{/if}</p>
  {/if}
{/snippet}

{#each groups as group (group.label)}
  <h3 class="sh-h">{group.label}</h3>
  <div class="pcard">
    {#each group.guards as g (g.key)}
      {@const on = isOn(s, g.key)}
      <div class="g" class:gap={!on && !g.extra}>
        <span class="mt neu"><Icon name={g.icon} /></span>
        <div class="gt">
          <b>{g.label}</b>
          <p>{on || g.extra ? g.does : g.risk}</p>
          {#if on && g.fields.length}
            <div class="nums">
              {#each g.fields as f (f.key)}
                {@const most = ceiling(protection, f.key)}
                <label><input type="text" inputmode="numeric" value={Number(value(f.key)).toLocaleString("en")} disabled={!admin} aria-label="{g.label}: {f.unit}" oninput={(e) => (draft[f.key] = e.currentTarget.value.replace(/\D/g, ""))} /><span>{f.unit}{most ? `, at most ${most.toLocaleString("en")}` : ""}</span></label>
              {/each}
              {#if changed(g)}<button type="button" class="b p" disabled={busy === g.key || !valid(g)} onclick={() => save(g)}>Save</button><button type="button" class="b" onclick={() => (draft = {})}>Discard</button>{/if}
            </div>
          {/if}
          {#if held(g)}<p class="host">Whoever hosts your cell keeps this one on.</p>{/if}
        </div>
        {#if admin}<Switch {on} label={g.label} disabled={busy === g.key || (on && held(g))} onflip={() => flip(g)} />{:else}<span class="zs" class:warn={!on && !g.extra} class:off={!on && !!g.extra}><i></i>{on ? "on" : "off"}</span>{/if}
        {#if sure === g.key || failed?.key === g.key || done?.key === g.key}
          <div class="after">
            {#if sure === g.key}
              <div class="cfm"><span><b>If you switch it off:</b> {g.risk}</span><button type="button" class="b p" disabled={busy === g.key} onclick={() => put(g.key, g.off, "Switched off. I will remind you that it is open.", was(s, g))}>Switch it off</button><button type="button" class="b" onclick={() => (sure = "")}>Keep it on</button></div>
            {/if}
            {@render after(g.key)}
          </div>
        {/if}
      </div>
    {/each}
  </div>
{/each}

{#if !only}
  <h3 class="sh-h">Your office</h3>
  <div class="pcard form">
    <p class="sh-p">Your own network is never refused, even when somebody there mistypes a password ten times. Give its address on the internet; whoever set up your connection knows it.</p>
    {#each s.office as o (o)}
      <div class="line"><Icon name="lan" /><b>{o}</b><span>never refused</span>{#if admin}<button type="button" class="b" disabled={busy === "office"} onclick={() => put("office", { office: s.office.filter((x) => x !== o) }, `${o} is treated like any other address again.`, { office: s.office })}>Remove</button>{/if}</div>
    {/each}
    {#if admin}<form class="add" onsubmit={(e) => (e.preventDefault(), addOffice())}><input type="text" bind:value={address} placeholder="203.0.113.7" aria-label="Your office's address" autocomplete="off" spellcheck="false" /><button class="b" disabled={!address.trim() || busy === "office"}>Add</button></form>{:else if !s.office.length}<p class="sh-p">None is set.</p>{/if}
    {@render after("office")}
  </div>

  <h3 class="sh-h">Lists of known spam senders</h3>
  <div class="pcard form">
    <p class="sh-p">Mail is already checked by what is in it and where it comes from. A list adds what others know. None is on from the start: most allow only some uses, and each question leaves your cell.</p>
    {#each s.reputation as r (r.zone)}
      <div class="line"><Icon name="check" /><b>{r.name}</b><span>asked for every mail</span>{#if admin}<button type="button" class="b" disabled={busy === "lists"} onclick={() => put("lists", { reputation: zones.filter((z) => z.zone !== r.zone) }, `${r.name} is not asked any more.`, r.keyed ? undefined : { reputation: zones })}>Switch off</button>{/if}</div>
    {/each}
    {#if admin}
      <div class="lists">
        {#each rest as l (l.zone)}<button type="button" class="chip" class:on={picked?.zone === l.zone} aria-pressed={picked?.zone === l.zone} onclick={() => ((picked = picked?.zone === l.zone ? undefined : l), (key = ""))}>{l.name}</button>{/each}
        <button type="button" class="chip" class:on={picked?.zone === ""} aria-pressed={picked?.zone === ""} onclick={() => ((picked = picked?.zone === "" ? undefined : { zone: "", name: "Another list", terms: "I do not know its terms. Read them at the list's site before you switch it on." }), (key = ""))}>Another list</button>
      </div>
      {#if picked}
        {@const p = picked}
        <form class="frm pick" onsubmit={(e) => (e.preventDefault(), addList(p.zone || other.trim().toLowerCase()))}>
          <p class="sh-p">{p.terms}{#if p.termsUrl} <a class="lk" href={p.termsUrl} target="_blank" rel="noreferrer">Its terms ›</a>{/if}</p>
          {#if !p.zone}<label>The list's address<input type="text" bind:value={other} placeholder="bl.example.org" autocomplete="off" spellcheck="false" /></label>{/if}
          {#if p.keyed}<label>Your account's key<input type="password" bind:value={key} autocomplete="off" /><small>It stays in your cell. No agent sees it.</small></label>{/if}
          <div class="acts"><button class="b p" disabled={busy === "lists" || (!p.zone && !other.trim()) || (p.keyed && !key)}>Switch it on</button></div>
        </form>
      {/if}
    {:else if !s.reputation.length}<p class="sh-p">None is on.</p>{/if}
    {@render after("lists")}
  </div>
{/if}

<style>
  .g {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    gap: 2px 12px;
    align-items: start;
    padding: 12px 0;
  }
  .g + .g {
    border-top: 1px solid var(--hl);
  }
  .g .mt {
    width: 32px;
    height: 32px;
    background: var(--surface);
  }
  .g .mt :global(svg) {
    width: 17px;
    height: 17px;
  }
  .gap .mt {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--warn);
    color: var(--ink);
  }
  .gt b {
    font-size: var(--t-sm);
  }
  .gt p {
    margin: 2px 0 0;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
    max-width: 56ch;
    text-wrap: pretty;
  }
  .gap .gt p {
    color: var(--t2);
  }
  .gt .host {
    margin-top: 6px;
  }
  .nums {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    margin-top: 10px;
  }
  .nums label {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  input[type="text"] {
    height: 32px;
    padding: 0 10px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  .nums input {
    width: 104px;
    text-align: right;
    font-weight: 600;
  }
  .after {
    grid-column: 1 / -1;
  }
  .cfm {
    background: var(--surface);
  }
  .cfm .b:not(.p) {
    background: var(--bg-page);
  }
  .did {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .form {
    padding: 14px 16px;
  }
  .form .sh-p {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .line {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 40px;
    font-size: var(--t-sm);
  }
  .line :global(svg) {
    width: 16px;
    height: 16px;
  }
  .line span {
    flex: 1 1 auto;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .add {
    display: flex;
    gap: 6px;
  }
  .add input {
    flex: 1 1 auto;
    min-width: 0;
    max-width: 260px;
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
    background: var(--surface);
    font-size: var(--t-sm);
  }
  .chip.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .pick {
    margin-top: 12px;
    max-width: 420px;
  }
</style>
