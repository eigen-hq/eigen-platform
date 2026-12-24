<script lang="ts">
  // How the person signs in (E-933): their password, then the phone, each
  // changed by themselves. The change happens at the sign-in, which asks who
  // it is once more; they come back here and read that it is done. A phone
  // that is replaced goes out with one tap.
  import { api, must } from "../../lib/api/client";
  import { change, justChanged, type Change } from "../../lib/api/auth";
  import type { components } from "../../lib/api/schema";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";

  type SignIn = components["schemas"]["MySignIn"];
  let v = $state<SignIn | null>(null);
  let failed = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  let busy = $state(false);
  // What they come back from.
  const done = justChanged();
  let out = $state("");
  let box = $state<HTMLElement>();

  async function load() {
    try {
      v = must(await api.GET("/v0/me/sign-in"));
      failed = null;
    } catch (error) {
      failed = { error, doing: "reading how you sign in", again: load };
    }
  }
  $effect(() => {
    load();
  });
  $effect(() => {
    if (!done || !v) return;
    box?.scrollIntoView({ block: "center" });
    moment.show("happy");
  });

  async function go(what: Change) {
    busy = true;
    try {
      await change(what);
    } catch (error) {
      failed = { error, doing: "opening the sign-in", again: () => go(what) };
      busy = false;
    }
  }
  async function takeOut(p: SignIn["phones"][number]) {
    busy = true;
    try {
      v = must(await api.DELETE("/v0/me/sign-in/phones/{id}", { params: { path: { id: p.id } } }));
      out = named(p.name);
      failed = null;
      moment.show("happy");
    } catch (error) {
      failed = { error, doing: "taking the phone out", again: () => takeOut(p) };
    } finally {
      busy = false;
    }
  }
  const named = (name: string) => name || "Your phone";
  // Right after a new phone, the ones before it are what is left to clear up.
  const old = $derived(done === "phone" && v ? v.phones.slice(0, -1) : []);
</script>

<div bind:this={box} class="box">
<Section
  icon="login"
  title="How you sign in"
  statement={!v ? (failed ? "Your sign-in did not load" : "Reading …") : v.phones.length ? "Your password, then your phone" : "Your password"}
  caption={!v ? "" : v.forgotten === "mail" ? "Forgot it one day? The sign-in page mails you a link." : "Forgot it one day? An admin lets you in again."}
>
  {#if done && v}
    <Notice>{done === "password" ? "Your new password is set." : `${named(v.phones.at(-1)?.name ?? "")} is connected.`}{#if old.length && !out}{" "}You can take the old one out now.{/if}</Notice>
  {/if}
  {#if out}<Notice>{out} is out. Its codes open nothing any more.</Notice>{/if}
  {#if v}
    <ul>
      <li>
        <span class="ic"><Icon name="key" size={18} /></span>
        <span class="nm">Password<small>{v.passwordSet ? `since ${ago(v.passwordSet)}` : "none yet"}</small></span>
        <button class="b" disabled={busy} onclick={() => go("password")}>Change it</button>
      </li>
      {#each v.phones as p, i (p.id)}
        <li>
          <span class="ic"><Icon name="phone" size={18} /></span>
          <span class="nm">{named(p.name)}<small>since {ago(p.added)}</small></span>
          {#if v.phones.length > 1}<button class="b" class:p={old.some((x) => x.id === p.id)} disabled={busy} onclick={() => takeOut(p)}>Take it out</button>
          {:else if i === 0}<button class="b" disabled={busy} onclick={() => go("phone")}>New phone</button>{/if}
        </li>
      {/each}
      {#if !v.phones.length}
        <li class="none">
          <span class="ic"><Icon name="phone" size={18} /></span>
          <span class="nm">No phone yet<small>With one, a stolen password alone opens nothing</small></span>
          <button class="b p" disabled={busy} onclick={() => go("phone")}>Connect it</button>
        </li>
      {/if}
    </ul>
  {/if}
  {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.again} />{/if}
</Section>
</div>

<style>
  .box {
    display: contents;
  }
  ul {
    display: grid;
    gap: 8px;
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 12px;
    min-height: 68px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  /* First the one, then the other: the line between them. */
  li + li::before {
    content: "";
    position: absolute;
    left: 33px;
    top: -22px;
    width: 2px;
    height: 36px;
    background: linear-gradient(var(--g2, var(--accent)), var(--g1, var(--ok)));
  }
  .ic {
    position: relative;
    flex: none;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .none .ic {
    background: var(--surface);
    color: var(--mute);
  }
  .nm {
    flex: 1 1 116px;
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
</style>
