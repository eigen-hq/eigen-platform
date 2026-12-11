<script lang="ts">
  // The company's work as a board (E-464): a strip per part of it, a tile
  // per job an app does, with the logos of the apps, marked when two do
  // it. The jobs no app does stand below in one line, so a part without
  // any app stays small. Every job opens.
  import type { Capability, CapabilityMap, Mapped } from "../lib/capabilities";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  let { map, logo, onjob }: { map: CapabilityMap; logo: (app: string) => { name: string; spec?: unknown }; onjob: (id: string) => void } = $props();
  const twice = $derived(new Set<string>(map.overlaps.flatMap((o) => o.capabilities)));
  const parts = $derived(
    map.groups.map((g) => {
      const jobs = map.capabilities.filter((c) => c.group === g.id).map((c) => ({ c, on: map.apps.filter((a) => a.capabilities.some((j) => j.capability === c.id)) }));
      return { g, done: jobs.filter((j) => j.on.length), open: jobs.filter((j) => !j.on.length) };
    }),
  );
  const label = (c: Capability, on: Mapped[]) => `${c.title}: ${on.map((a) => a.title).join(", ")}`;
</script>

<div class="board">
  {#each parts as { g, done, open } (g.id)}
    <section aria-labelledby="g-{g.id}">
      <h3 id="g-{g.id}">{g.title}</h3>
      <div>
        {#if done.length}
          <ul class="tiles">
            {#each done as { c, on } (c.id)}
              <li>
                <button type="button" class="job" class:twice={twice.has(c.id)} aria-label={label(c, on)} onclick={() => onjob(c.id)}>
                  <span class="marks" aria-hidden="true">
                    {#each on.slice(0, 3) as a (a.app)}<Logo app={logo(a.app)} title={a.title} size={32} />{/each}
                    {#if on.length > 3}<span class="n">+{on.length - 3}</span>{/if}
                  </span>
                  <span class="title">{c.title}</span>
                </button>
              </li>
            {/each}
          </ul>
        {/if}
        {#if open.length}
          <ul class="open" aria-label="No app for">
            {#each open as { c } (c.id)}
              <li><button type="button" onclick={() => onjob(c.id)} title={c.cell}>{#if c.cell}<Icon name="cell" size={13} stroke={1.7} />{/if}{c.title}</button></li>
            {/each}
          </ul>
        {/if}
      </div>
    </section>
  {/each}
</div>

<style>
  .board {
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    overflow: hidden;
  }
  section {
    display: grid;
    grid-template-columns: 148px minmax(0, 1fr);
    gap: 8px 20px;
    padding: 14px 20px 14px 24px;
  }
  section + section {
    border-top: 1px solid var(--color-hairline);
  }
  section > div {
    display: grid;
    gap: 10px;
  }
  h3 {
    margin: 0;
    padding-top: 5px;
    font-size: 13.5px;
    font-weight: 500;
    color: var(--color-text);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(144px, 1fr));
    gap: 8px;
  }
  .job {
    display: grid;
    align-content: start;
    gap: 10px;
    width: 100%;
    height: 100%;
    padding: 12px;
    border: 1px solid var(--color-hairline);
    border-radius: var(--radius-box);
    background: var(--color-surface);
    text-align: left;
    color: var(--color-ink);
    transition: background-color 0.16s ease;
  }
  .job:hover {
    background: var(--color-hover);
  }
  .twice,
  .twice:hover {
    background: var(--color-warn-bg);
    border-color: var(--color-warn-edge);
  }
  .marks {
    display: flex;
    align-items: center;
  }
  .marks > :global(.logo + .logo) {
    margin-left: -8px;
  }
  .n {
    margin-left: 6px;
    font-size: 12px;
    color: var(--color-text);
  }
  .title {
    font-size: 13.5px;
    font-weight: 500;
    line-height: 1.3;
    text-wrap: balance;
  }
  .open {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .open button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 30px;
    padding: 3px 11px;
    border: 1px dashed var(--color-line-strong);
    border-radius: 999px;
    background: none;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .open button:hover {
    border-style: solid;
    color: var(--color-ink);
  }
  @media (max-width: 720px) {
    section {
      grid-template-columns: minmax(0, 1fr);
      padding: 14px;
    }
    h3 {
      padding: 0 0 2px 2px;
    }
    .tiles {
      grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
    }
  }
</style>
