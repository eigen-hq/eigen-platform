<script lang="ts">
  // Apps that do the same job, as a picture (E-464): the app to keep on the
  // left, the others on the right, and between them, where they meet, the
  // job they share. What to do with each other app stands in its part, with
  // the platform's own numbers and a way to act on it.
  import { advice, type Mapped, type Overlap } from "../lib/capabilities";
  import { itemPath } from "../lib/route";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import UseDots from "../lib/ui/UseDots.svelte";

  let {
    overlap,
    apps,
    logo,
    jobTitle,
    busy = false,
    onask,
    onjob,
  }: {
    overlap: Overlap;
    apps: Mapped[];
    logo: (app: string) => { name: string; spec?: unknown };
    jobTitle: (id: string) => string;
    busy?: boolean;
    onask: (o: Overlap, other: Overlap["others"][number]) => void;
    onjob: (id: string) => void;
  } = $props();

  const app = (name: string) => apps.find((a) => a.app === name)!;
  const keep = $derived(app(overlap.keep));
  // The jobs an app does besides the shared ones.
  const also = (a: Mapped) => a.capabilities.filter((j) => !overlap.capabilities.includes(j.capability));
</script>

{#snippet head(a: Mapped, label: string, tone: "ok" | "warn" | "neutral")}
  <div class="who">
    <Logo app={logo(a.app)} title={a.title} size={44} />
    <span>
      <a class="name" href={itemPath("/apps", a.app)}>{a.title}</a>
      <Tag {tone}>{label}</Tag>
    </span>
  </div>
{/snippet}
{#snippet more(a: Mapped)}
  {#if also(a).length}
    <p class="also"><span>Also here for</span>{#each also(a) as j (j.capability)}<button type="button" onclick={() => onjob(j.capability)}>{j.title}</button>{/each}</p>
  {/if}
{/snippet}

<article class="fig" aria-label="{overlap.capabilities.map(jobTitle).join(', ')}: {overlap.others.length + 1} apps">
  <div class="lobe keep">
    {@render head(keep, "Keep", "ok")}
    <UseDots use={keep.use} />
    <ul class="why">{#each overlap.why as w (w)}<li>{w}</li>{/each}</ul>
    {@render more(keep)}
  </div>
  <div class="lens">
    <span class="count mono" aria-hidden="true">{overlap.others.length + 1}</span>
    {#each overlap.capabilities as id (id)}
      <button type="button" onclick={() => onjob(id)}>{jobTitle(id)}</button>
    {/each}
    <small>the same job</small>
  </div>
  <ul class="others">
    {#each overlap.others as o (o.app)}
      {@const a = app(o.app)}
      <li class="lobe">
        {@render head(a, advice[o.advice].label, advice[o.advice].tone)}
        <UseDots use={a.use} />
        <ul class="why">{#each o.why as w (w)}<li>{w}</li>{/each}</ul>
        {@render more(a)}
        <div class="act">
          <Button kind="outline" size="sm" disabled={busy} onclick={() => onask(overlap, o)}><Icon name="spark" size={13} stroke={2} />{o.advice === "agree" ? "Ask Ops which to use" : "Ask Ops how to move it"}</Button>
          <Button kind="plain" size="sm" href={itemPath("/apps", a.app)}>Open<Icon name="right" size={13} stroke={2} /></Button>
        </div>
      </li>
    {/each}
  </ul>
</article>

<style>
  /* Two fields that run into each other; the lens lies over where they meet. */
  .fig {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 156px minmax(0, 1.2fr);
    align-items: stretch;
  }
  .lobe {
    display: grid;
    align-content: start;
    gap: 14px;
    min-width: 0;
    padding: 24px 26px;
  }
  .keep {
    border: 1px solid var(--color-line);
    border-radius: 34px 0 0 34px;
    border-right: 0;
    background: var(--color-surface);
    align-content: center;
    padding-right: 100px;
    margin-right: -78px;
  }
  .others {
    display: grid;
    margin: 0 0 0 -78px;
    padding: 0;
    list-style: none;
    border: 1px solid var(--color-line);
    border-left: 0;
    border-radius: 0 34px 34px 0;
    background: var(--color-surface-2);
  }
  .others .lobe {
    padding-left: 104px;
  }
  .others .lobe + .lobe {
    border-top: 1px solid var(--color-hairline);
  }
  .lens {
    position: relative;
    z-index: 1;
    display: grid;
    align-self: center;
    align-content: center;
    justify-items: center;
    gap: 5px;
    min-height: 156px;
    margin: 16px 0;
    padding: 24px 14px;
    border: 1px solid var(--color-warn-edge);
    border-radius: 78px;
    background: var(--color-warn-bg);
    text-align: center;
  }
  .count {
    font-size: 30px;
    line-height: 1;
    color: var(--color-warn-ink);
  }
  .lens button {
    padding: 0;
    border: 0;
    background: none;
    font-size: 16px;
    font-weight: 600;
    line-height: 1.2;
    letter-spacing: -0.01em;
    color: var(--color-ink);
    text-wrap: balance;
  }
  .lens button:hover {
    color: var(--color-warn-text);
  }
  .lens small {
    font-size: 12px;
    color: var(--color-warn-text);
  }
  .who {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .who > span {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 10px;
    min-width: 0;
  }
  .name {
    font-size: 17px;
    font-weight: 600;
    letter-spacing: -0.015em;
    overflow-wrap: anywhere;
  }
  .name:hover {
    color: var(--color-agent-ink);
  }
  .why {
    display: grid;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 13.5px;
    color: var(--color-text);
  }
  .also {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .also button {
    padding: 2px 9px;
    border: 1px solid var(--color-chip-line);
    border-radius: 999px;
    background: none;
    color: var(--color-text);
  }
  .also button:hover {
    color: var(--color-ink);
    border-color: var(--color-line-strong);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  @media (max-width: 860px) {
    .fig {
      grid-template-columns: minmax(0, 1fr);
    }
    .keep,
    .others {
      align-content: start;
      margin: 0;
      border: 1px solid var(--color-line);
    }
    .keep {
      border-radius: 26px 26px 0 0;
      border-bottom: 0;
      padding: 20px 20px 46px;
    }
    .others {
      border-radius: 0 0 26px 26px;
      border-top: 0;
    }
    .others .lobe {
      padding: 22px 20px;
    }
    .others .lobe:first-child {
      padding-top: 46px;
    }
    .lens {
      grid-auto-flow: column;
      gap: 10px;
      justify-self: center;
      min-height: 0;
      margin: -26px 16px;
      padding: 12px 24px;
    }
    .lens small {
      display: none;
    }
    .count {
      font-size: 22px;
    }
  }
</style>
