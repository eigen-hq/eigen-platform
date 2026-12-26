<script lang="ts">
  // The companies a person works at (E-1420): each has a platform and a
  // sign-in of its own, and one press goes over there. They add one by the
  // address they know from there; the platform looks whether one like this
  // answers. The address stands beside every name, since the name is that
  // company's own word.
  import { tick } from "svelte";
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { word } from "../../lib/soul";
  import { initials } from "../../lib/team";

  type Mine = components["schemas"]["MyCompanies"];
  type One = components["schemas"]["MyCompany"];
  let v = $state<Mine | null>(null);
  let failed = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  let typed = $state<string | null>(null);
  let busy = $state(false);
  let news = $state<{ text: string; back?: One } | null>(null);
  let box = $state<HTMLElement>();

  async function load() {
    try {
      v = must(await api.GET("/v0/me/companies"));
      failed = null;
    } catch (error) {
      failed = { error, doing: "reading your companies", again: load };
    }
  }
  $effect(() => {
    load();
  });

  async function add(address: string) {
    if (busy || !address.trim()) return;
    busy = true;
    failed = null;
    news = null;
    try {
      const before = v?.items.map((c) => c.domain) ?? [];
      v = must(await api.POST("/v0/me/companies", { body: { address } }));
      const one = v.items.find((c) => !before.includes(c.domain));
      typed = null;
      news = { text: one ? `${one.name} is on your list. You sign in there once, with your account there.` : "This company was on your list already." };
      moment.show("happy");
      await tick();
      box?.querySelector<HTMLElement>(one ? `[data-at="${one.domain}"]` : "a")?.focus();
    } catch (error) {
      failed = { error, doing: "adding the company", again: () => add(address) };
    } finally {
      busy = false;
    }
  }
  async function remove(c: One) {
    busy = true;
    failed = null;
    news = null;
    try {
      v = must(await api.DELETE("/v0/me/companies/{domain}", { params: { path: { domain: c.domain } } }));
      news = { text: `${c.name} is off your list. Your account there stays.`, back: c };
    } catch (error) {
      failed = { error, doing: "taking the company off", again: () => remove(c) };
    } finally {
      busy = false;
    }
  }
  // What is wrong with what was typed stands where it was typed.
  const TYPED = ["no-company-address", "own-company", "no-company-there", "company-away", "too-many-companies"];
  const near = $derived(typed !== null && failed?.error instanceof ApiError && TYPED.includes(failed.error.problem.code) ? failed.error.problem : undefined);
  const focus = (el: HTMLInputElement) => el.focus();
  function ask(e: SubmitEvent) {
    e.preventDefault();
    add(typed ?? "");
  }
  const close = () => ((typed = null), (failed = null));
</script>

<Section
  icon="home"
  title="Your companies"
  wide
  hold="me/companies"
  ready={!!v || !!failed}
  statement={!v ? (failed ? "Your companies did not load" : "Reading …") : v.items.length ? `You switch between ${word(v.items.length + 1)} companies` : `You work at ${v.here.name}`}
  caption={!v ? "" : v.items.length ? "Each has its own sign-in. None sees what you do in the other." : "Do you have an account at another company too? Then switch there from here."}
>
  {#if news}{@const back = news.back}<Notice {busy} onundo={back && (() => add(back.domain))}>{news.text}</Notice>{/if}
  {#if v}
    <ul bind:this={box}>
      <li class="here">
        <span class="ic" data-i={initials(v.here.name)}></span>
        <span class="nm">{v.here.name}{#if v.here.name !== v.here.domain}<small>{v.here.domain}</small>{/if}</span>
        <span class="now"><Icon name="check" size={14} />You are here</span>
      </li>
      {#each v.items as c (c.domain)}
        <li>
          <a href={c.console} data-at={c.domain}>
            <span class="ic" data-i={initials(c.name)}></span>
            <span class="nm">{c.name}{#if c.name !== c.domain}<small>{c.domain}</small>{/if}</span>
            <span class="lk">Switch ›</span>
          </a>
          <button class="x" disabled={busy} aria-label="Take {c.name} off the list" title="Take it off the list" onclick={() => remove(c)}><Icon name="x" size={16} /></button>
        </li>
      {/each}
      {#if typed !== null}
        <li class="new">
          <form onsubmit={ask}>
            <label for="company-new"><b>{near?.error ?? "Its address"}</b></label>
            <small id="company-why" role={near ? "alert" : undefined}>{near ? [near.detail, near.next?.[0]?.text].filter(Boolean).join(" ") : "It stands at the top of the browser when you work there, and in your invitation."}</small>
            <span>
              <input id="company-new" class:no={near} aria-invalid={!!near} aria-describedby="company-why" bind:value={typed} use:focus required autocapitalize="none" autocomplete="off" spellcheck="false" inputmode="url" placeholder="start.example.com" onkeydown={(e) => e.key === "Escape" && close()} />
              <button class="b p" disabled={busy || !typed.trim()}>{busy ? "Looking …" : "Add it"}</button>
              <button type="button" class="b" onclick={close}>Leave it</button>
            </span>
          </form>
        </li>
      {:else}
        <li class="add"><Ghost title="Add a company" sub="" onclick={() => ((typed = ""), (news = null), (failed = null))} /></li>
      {/if}
    </ul>
  {/if}
  {#if failed && !near}<Failure error={failed.error} doing={failed.doing} onretry={failed.again} />{/if}
</Section>

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(300px, 100%), 1fr));
    gap: 8px;
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: flex;
    align-items: center;
    min-width: 0;
    min-height: 72px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .here,
  a {
    gap: 12px;
    padding: 12px 14px;
  }
  a {
    flex: 1;
    min-width: 0;
    align-self: stretch;
    display: flex;
    align-items: center;
    border-radius: inherit;
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  a:hover,
  a:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  li:has(.x) a {
    padding-right: 56px;
  }
  .ic {
    flex: none;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 12px;
    background: var(--surface);
    color: var(--ink);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .ic::before {
    content: attr(data-i);
  }
  .here .ic {
    background: var(--ink);
    color: var(--bg-page);
  }
  .nm {
    flex: 1;
    min-width: 0;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .now {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  a .lk {
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .x {
    position: absolute;
    right: 8px;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--mute);
    cursor: pointer;
  }
  .x:hover,
  .x:focus-visible {
    background: var(--tint-ink);
    color: var(--ink);
  }
  .add {
    background: none;
  }
  .new {
    grid-column: 1 / -1;
    padding: 14px;
  }
  form {
    display: grid;
    gap: 6px;
    width: 100%;
    font-size: var(--t-sm);
  }
  form span {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 6px;
  }
  /* Two lines from the start: what the platform says about the address moves nothing. */
  form small {
    min-height: 2.8em;
    line-height: 1.4;
  }
  input {
    flex: 1 1 220px;
    min-width: 0;
    height: 40px;
    padding: 0 12px;
    border: 1px solid var(--edge);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
  }
  form .b {
    height: 40px;
  }
  @media (max-width: 600px) {
    form small {
      min-height: 5.6em;
    }
  }
  input.no {
    border-color: var(--bad);
  }
</style>
