<script lang="ts">
  // The proof as the folder an auditor gets (E-1793): a tab for each part,
  // and the page of the picked one as they will read it, with its numbers.
  // A complete part carries a stamp; what is still open sticks on the page
  // as a note, each with the way to close it.
  import { ICONS, labelFor, stateWord, type Section } from "../../lib/evidence";
  import Icon from "@cell/ui/Icon.svelte";

  let { parts, picked = $bindable(), period, busy = false }: { parts: Section[]; picked: string; /** The time the folder is about, in words. */ period: string; busy?: boolean } = $props();
  const at = $derived(Math.max(0, parts.findIndex((x) => x.key === picked)));
  const p = $derived(parts[at]!);
  const FEW = 4;
  let all = $state(false);
  const pick = (k: string) => {
    picked = k;
    all = false;
  };
</script>

<div class="fo" class:busy style:--n={parts.length}>
  <div class="tabs" role="group" aria-label="The parts of the proof">
    {#each parts as x, i (x.key)}
      <button type="button" class="tab {x.state}" class:on={i === at} aria-pressed={i === at} aria-label="{x.title}: {stateWord(x)}" title={x.title} onclick={() => pick(x.key)}>
        <Icon name={ICONS[x.key]} size={16} /><span>{x.title}</span>
        <i aria-hidden="true">{#if x.state === "covered"}<Icon name="check" size={11} />{:else if x.gaps.length}{x.gaps.length}{:else}–{/if}</i>
      </button>
    {/each}
  </div>
  <div class="cover">
    {#key p.key}
      <article class="page" aria-label={p.title}>
        <header>
          <h3>{p.title}</h3>
          <p>{p.holds === "period" ? period : "As it stands today"}</p>
        </header>
        <dl>
          {#each p.facts as f}<div class:nil={!f.count}><dt>{labelFor(f)}</dt><dd>{f.count.toLocaleString("en")}</dd></div>{/each}
        </dl>
        <div class="side">
          {#if p.state === "covered"}<span class="stamp">Complete</span>
          {:else if !p.gaps.length}<p class="note">The platform cannot record this yet. Tell your auditor how you cover it today.</p>
          {:else}
            <ul>
              {#each all ? p.gaps : p.gaps.slice(0, FEW) as g}
                <li class="note"><a href={g.page}>{g.text}</a></li>
              {/each}
            </ul>
            {#if p.gaps.length > FEW && !all}<button type="button" class="rest" onclick={() => (all = true)}>{p.gaps.length - FEW} more</button>{/if}
          {/if}
        </div>
        {#if p.controls.length}<footer>{p.controls.join(", ")}</footer>{/if}
      </article>
    {/key}
  </div>
</div>

<style>
  .fo {
    --cov: color-mix(in oklch, var(--g2) 46%, var(--bg-page));
    --paper: oklch(0.965 0.006 85);
    --print: oklch(0.24 0.01 265);
    --faint: oklch(0.45 0.01 265);
    margin-top: var(--s5);
    transition: opacity var(--d2) var(--ease);
  }
  .busy {
    opacity: 0.6;
  }
  .tabs {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 3px;
    padding: 0 14px;
  }
  .tab {
    display: grid;
    grid-template-columns: auto auto;
    justify-content: space-between;
    align-content: start;
    gap: 6px 4px;
    min-width: 0;
    margin-top: 8px;
    padding: 10px 10px 12px;
    border: 0;
    border-radius: 12px 12px 0 0;
    background: color-mix(in oklch, var(--cov) 46%, var(--bg-page));
    color: var(--ink);
    text-align: left;
    transition:
      margin var(--d2) var(--ease),
      background var(--d2) var(--ease);
  }
  .tab:hover {
    margin-top: 3px;
  }
  .tab.on {
    margin-top: 0;
    padding-bottom: 20px;
    background: var(--cov);
  }
  .tab span {
    grid-column: 1 / -1;
    grid-row: 2;
    font-size: var(--t-cap);
    font-weight: 600;
    line-height: 1.25;
    overflow-wrap: anywhere;
    hyphens: auto;
  }
  .tab i {
    display: grid;
    place-items: center;
    justify-self: end;
    min-width: 18px;
    height: 18px;
    padding: 0 5px;
    border-radius: 9px;
    font-size: var(--t-micro);
    font-style: normal;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    background: color-mix(in oklch, var(--ink) 14%, transparent);
  }
  .tab.gaps i {
    background: var(--warn);
    color: #000;
  }
  .cover {
    position: relative;
    padding: 14px 14px 18px;
    border-radius: 14px;
    background: linear-gradient(180deg, var(--cov), color-mix(in oklch, var(--cov) 78%, var(--bg-page)));
    box-shadow:
      inset 0 1px 0 rgb(255 255 255 / 0.14),
      0 18px 30px -18px rgb(0 0 0 / 0.6);
  }
  /* The pages under the one in front. */
  .page {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 0.9fr);
    grid-template-rows: auto 1fr auto;
    gap: var(--s4) var(--s6);
    min-height: 344px;
    padding: var(--s6);
    border-radius: 4px;
    background: linear-gradient(180deg, white, var(--paper));
    color: var(--print);
    box-shadow:
      2px 2px 0 -0.5px color-mix(in oklch, var(--paper) 88%, black),
      4px 4px 0 -0.5px color-mix(in oklch, var(--paper) 78%, black),
      6px 6px 10px rgb(0 0 0 / 0.3);
  }
  header {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 4px var(--s4);
    padding-bottom: 12px;
    border-bottom: 1.5px solid var(--print);
  }
  h3 {
    margin: 0;
    font-size: var(--t-title);
    font-weight: 650;
    letter-spacing: var(--tr-s);
  }
  header p,
  footer {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--faint);
  }
  footer {
    grid-column: 1 / -1;
  }
  dl {
    align-self: start;
    display: grid;
    margin: 0;
    font-size: var(--t-sm);
  }
  dl div {
    display: flex;
    justify-content: space-between;
    gap: var(--s3);
    padding: 7px 0;
    border-bottom: 1px solid oklch(0.24 0.01 265 / 0.12);
  }
  dt {
    min-width: 0;
  }
  dd {
    margin: 0;
    font-weight: 650;
    font-variant-numeric: tabular-nums;
  }
  .nil {
    color: var(--faint);
  }
  .side {
    display: grid;
    align-content: start;
    justify-items: end;
    gap: 8px;
  }
  .side ul {
    display: grid;
    gap: 8px;
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .note {
    margin: 0;
    padding: 10px 12px;
    border-radius: 2px 2px 10px 2px;
    background: oklch(0.91 0.105 92);
    color: var(--print);
    font-size: var(--t-sm);
    line-height: 1.35;
    box-shadow: 0 3px 6px -2px rgb(0 0 0 / 0.28);
    transition: translate var(--d1) var(--ease);
  }
  .note:has(a):hover {
    translate: -3px 0;
  }
  .note a {
    display: block;
    color: inherit;
    text-decoration: none;
  }
  .note a:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .rest {
    min-height: 28px;
    padding: 0 6px;
    border: 0;
    background: none;
    color: var(--print);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .stamp {
    margin: 26px 18px 0 0;
    padding: 10px 18px;
    border: 3px double oklch(0.48 0.13 155);
    border-radius: 8px;
    color: oklch(0.44 0.13 155);
    font-size: var(--t-title);
    font-weight: 750;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    transform: rotate(-7deg);
  }
  @media (prefers-reduced-motion: no-preference) {
    .page {
      animation: turn 0.35s var(--ease) both;
    }
    .stamp {
      animation: press 0.28s 0.22s var(--ease) both;
    }
  }
  @keyframes turn {
    from {
      transform: translateY(-10px);
      opacity: 0.4;
    }
  }
  @keyframes press {
    from {
      opacity: 0;
      transform: rotate(-7deg) scale(1.5);
    }
  }
  /* Narrow: the tabs keep their signs, the page has the name. */
  @container sec (max-width: 640px) {
    .tabs {
      padding: 0 8px;
      gap: 2px;
    }
    .tab {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
      padding: 10px 2px 12px;
    }
    .tab i {
      justify-self: center;
    }
    .tab span {
      display: none;
    }
    .cover {
      padding: 10px 8px 12px;
    }
    .page {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: none;
      min-height: 0;
      padding: var(--s4);
    }
    .side {
      justify-items: center;
    }
    .stamp {
      margin: 10px 0;
    }
  }
</style>
