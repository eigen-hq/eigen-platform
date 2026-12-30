<script lang="ts">
  // Signing in (E-552, E-577) as the way to the apps, a thread of
  // light (E-587): the people, the two
  // locks a door asks for, the apps behind it. The first lock shows how
  // long a password has to be, the second is the switch for the second
  // factor; whoever has none yet stands before it.
  import { plural } from "../../lib/text";
  import { changedSaid, readRules, setRules } from "../../lib/signinrule";
  import { logoKeys, mark } from "../../lib/logos";
  import { firstName, initials, nameOf, type App, type User } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Switch from "../deploy/Switch.svelte";
  import type { TeamData } from "./data";
  import Notice from "../../lib/ui/Notice.svelte";

  let { d, admin, people, apps }: { d: TeamData; admin: boolean; people: User[]; apps: App[] } = $props();
  const p = $derived(d.policy!);
  const moved = $derived(changedSaid(p, d.users));
  const without = $derived(people.filter((u) => d.security?.noSecondFactor.includes(u.username)));

  let w = $state(0);
  let len = $state<number>();
  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let said = $state("");
  const minLen = $derived(len ?? p.passwordMinLength);
  async function save(change: { secondFactorRequired?: boolean; passwordMinLength?: number }, kept = false) {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      const before = p;
      const now = await setRules({ ...before, ...change });
      d.policy = now;
      len = undefined;
      said = kept ? "It stays like this." : change.passwordMinLength ? `From the next password on: ${now.passwordMinLength} characters.` : now.secondFactorRequired ? (without.length ? `${without.map(firstName).join(", ")} ${without.length === 1 ? "connects" : "connect"} a phone at the next sign-in.` : "Everyone has connected a phone already.") : "Up to each person now. Whoever signs in with a code from the phone keeps doing so.";
    } catch (e) {
      failed = { error: e, again: () => save(change, kept) };
    } finally {
      busy = false;
    }
  }

  /** Keeps what was changed outside, if it still is what this page says: somebody may have put it back meanwhile. */
  async function keep() {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      const seen = p, now = await readRules();
      d.policy = now;
      if (now.changed?.at !== seen.changed?.at || now.secondFactorRequired !== seen.secondFactorRequired || now.passwordMinLength !== seen.passwordMinLength) return;
    } catch (e) {
      failed = { error: e, again: keep };
      return;
    } finally {
      busy = false;
    }
    await save({}, true);
  }
</script>

{#snippet way(open = false)}<span class="way" aria-hidden="true">{#if w}<Thread down={w <= 720} state={open ? "rest" : "works"} dashed={open} />{/if}</span>{/snippet}

<Section icon="login" title="Signing in" statement={p.secondFactorRequired ? "Two locks, then every app is open" : "One lock, then every app is open"} wide>
  {#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
  {#if moved}
    <Notice kind="care">{moved.say} {moved.why}{#if admin && moved.settable}{" "}<button type="button" class="lk" disabled={busy} onclick={keep}>Keep it like this</button>{/if}</Notice>
  {/if}
  <ol aria-label="How people sign in" class:off={!p.secondFactorRequired} bind:clientWidth={w}>
    <li class="who">
      <span class="fs">{#each people.slice(0, 5) as u (u.username)}<i class="fa" title={nameOf(u)} data-i={initials(nameOf(u))}></i>{/each}{#if people.length > 5}<em>+{people.length - 5}</em>{/if}</span>
      <b>One account</b>
    </li>
    <li class="lock">
      <span class="pw" role="img" aria-label="A password of at least {minLen} characters">{#each { length: Math.min(minLen, 24) } as _, i (i)}<i class:new={i >= p.passwordMinLength} style:--k="{(i / Math.max(1, Math.min(minLen, 24) - 1)) * 100}%"></i>{/each}</span>
      <b>Password</b>{@render way()}
      {#if admin}
        <span class="set"><Stepper value="{minLen} characters" label="New passwords" down={() => (len = Math.max(8, minLen - 1))} up={() => (len = Math.min(128, minLen + 1))} min={minLen <= 8} max={minLen >= 128} />
          {#if len !== undefined && len !== p.passwordMinLength}<button class="b p sm" disabled={busy} onclick={() => save({ passwordMinLength: len })}>Save</button>{/if}</span>
      {:else}<small>{minLen} characters</small>{/if}
    </li>
    <li class="lock two">
      <span class="ph"><Icon name="phone" size={22} /></span>
      <b>Two-factor sign-in</b>{@render way(!p.secondFactorRequired)}
      <span class="set">{#if admin}<Switch on={p.secondFactorRequired} label="Require two-factor sign-in" disabled={busy} onflip={() => save({ secondFactorRequired: !p.secondFactorRequired })} />{/if}<small>{p.secondFactorRequired ? "Required" : "Recommended"}</small></span>
      {#if without.length}<a class="miss" href="/team" title="{without.map(nameOf).join(', ')} have none yet">{#each without.slice(0, 4) as u (u.username)}<i class="fa" data-i={initials(nameOf(u))}></i>{/each}<small>without</small></a>{/if}
    </li>
    <li class="in">
      <span class="ic">{#each apps.slice(0, 12) as a (a.name)}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={28} />{/each}</span>
      <b>{plural(apps.length, "app")}</b>{@render way(!p.secondFactorRequired)}
    </li>
  </ol>
  {#if said}<Notice>{said}</Notice>{/if}
</Section>

<style>
  ol {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.25fr) minmax(0, 1.1fr) minmax(0, 1.1fr);
    gap: 44px;
    margin: var(--s5) 0 var(--s3);
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    align-content: start;
    justify-items: center;
    gap: 8px;
    min-width: 0;
    text-align: center;
  }
  /* The way from step to step; through an open second lock it only rests. */
  .way {
    position: absolute;
    right: calc(100% + 4px);
    top: 36px;
    width: 36px;
    display: flex;
  }
  li > :first-child {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    width: 100%;
    min-height: 72px;
  }
  li > b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fs em {
    margin-left: 6px;
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fa {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    font-style: normal;
    font-size: var(--t-mark);
    font-weight: 600;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .fa + .fa {
    margin-left: -6px;
  }
  .pw {
    gap: 5px;
    padding: 0 14px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .pw i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ink);
  }
  :global(:root[data-lv]) .pw i {
    background: color-mix(in oklch, var(--g2) var(--k), var(--g1));
    box-shadow: 0 0 8px color-mix(in oklch, var(--g2) 60%, transparent);
  }
  .pw i.new {
    background: var(--link);
    animation: pop 0.25s var(--ease) both;
  }
  .ph {
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .off .ph {
    color: var(--mute);
  }
  .set {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 8px;
    min-height: 30px;
  }
  .miss {
    display: inline-flex;
    align-items: center;
    color: inherit;
    text-decoration: none;
  }
  .miss .fa {
    width: 26px;
    height: 26px;
    box-shadow: inset 0 0 0 1.5px var(--warn), 0 0 0 2px var(--surface);
  }
  .miss small {
    margin-left: 6px;
  }
  .ic {
    gap: 5px;
  }
  @container sec (max-width: 720px) {
    ol {
      grid-template-columns: minmax(0, 1fr);
      gap: 34px;
    }
    .way {
      right: auto;
      left: 50%;
      top: -30px;
      width: 0;
      height: 26px;
    }
    li > :first-child {
      min-height: 56px;
    }
    .who > :first-child,
    .in > :first-child {
      min-height: 0;
    }
  }
</style>
