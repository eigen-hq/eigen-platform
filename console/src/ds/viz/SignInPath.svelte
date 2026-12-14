<script lang="ts">
  // The way in (E-552): the people, the one account they sign in with,
  // and the apps it opens. Left to right, top to bottom on a narrow screen.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "../Icon.svelte";

  let { people, account, apps }: { people: { initials: string; name: string }[]; account: string; apps: { title: string; mark?: Mark }[] } = $props();
</script>

<ol class="flw" aria-label="How people sign in">
  <li class="fl-n">
    <span class="fs">{#each people.slice(0, 6) as p, i (i)}<span class="fa" title={p.name}>{p.initials}</span>{/each}</span>
    <b>{people.length === 1 ? "1 person" : `${people.length} people`}</b>
    <small>sign in once</small>
  </li>
  <li class="fl-a" aria-hidden="true"></li>
  <li class="fl-n key">
    <span class="ic"><Icon name="login" /></span>
    <b>One account</b>
    <small>{account}</small>
  </li>
  <li class="fl-a" aria-hidden="true"></li>
  <li class="fl-n">
    <span class="fl-ic">{#each apps.slice(0, 12) as a, i (i)}<AppIcon title={a.title} mark={a.mark} size={24} />{/each}</span>
    <b>{apps.length === 1 ? "1 app" : `${apps.length} apps`}</b>
    <small>open with it, without another password</small>
  </li>
</ol>

<style>
  .flw {
    display: flex;
    align-items: stretch;
    margin: var(--s4) 0 var(--s2);
    padding: 0;
    list-style: none;
  }
  .fl-n {
    flex: 1 1 0;
    min-width: 0;
    display: grid;
    justify-items: stretch;
    align-content: start;
    gap: 4px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .fl-n > :first-child {
    justify-self: start;
  }
  .fl-n > b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    margin-top: 8px;
  }
  .fl-n > small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .fl-n.key {
    background: var(--ink);
    color: var(--bg-page);
  }
  .fl-n.key > small {
    color: color-mix(in oklch, var(--bg-page) 66%, transparent);
  }
  .ic {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    background: color-mix(in oklch, var(--bg-page) 16%, transparent);
    color: var(--bg-page);
  }
  .fs {
    display: flex;
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
    background: var(--surface);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .fa + .fa {
    margin-left: -4px;
  }
  .fl-ic {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    max-width: 168px;
  }
  .fl-a {
    flex: none;
    align-self: center;
    width: 28px;
    height: 1.5px;
    background: var(--line);
    position: relative;
    margin: 0 4px;
  }
  .fl-a::after {
    content: "";
    position: absolute;
    right: -1px;
    top: 50%;
    width: 7px;
    height: 7px;
    border-top: 1.5px solid var(--hl3);
    border-right: 1.5px solid var(--hl3);
    transform: translateY(-50%) rotate(45deg);
  }
  @container sec (max-width: 720px) {
    .flw {
      flex-direction: column;
    }
    .fl-a {
      width: 1.5px;
      height: 20px;
      margin: 4px 0 4px 30px;
      align-self: flex-start;
    }
    .fl-a::after {
      right: auto;
      left: 50%;
      top: auto;
      bottom: -1px;
      transform: translateX(-50%) rotate(135deg);
    }
    .fl-n {
      grid-template-columns: auto minmax(0, 1fr);
      column-gap: 12px;
      align-items: center;
    }
    .fl-n > b {
      margin-top: 0;
      align-self: end;
    }
    .fl-n > small {
      grid-column: 2;
    }
    .fl-n > :first-child {
      grid-row: 1 / span 2;
    }
    .fl-ic {
      max-width: 84px;
    }
  }
</style>
