<script lang="ts">
  // Who asks for something, in their own words, and what went back and forth
  // with each (E-496). ask opens a question to one of them.
  import { forWhom, type Request } from "../lib/request";
  import { ago } from "../lib/time";
  import Avatar from "../lib/ui/Avatar.svelte";
  import Button from "../lib/ui/Button.svelte";

  let { request: r, ask }: { request: Request; ask?: (id: string) => void } = $props();
  const day = (d: string) => new Date(`${d}T12:00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
</script>

<ul class="people">
  {#each r.people as p (p.request)}
    <li>
      <Avatar name={p.username} size={26} />
      <div>
        <p class="line">
          <strong>{p.username}</strong>
          <span>{forWhom(p)}{p.until ? `, by ${day(p.until)}` : ""}, asked {ago(p.at)}{p.via === "assistant" ? " through their assistant" : p.via?.startsWith("app/") ? ` in ${p.via.slice(4)}` : ""}</span>
          {#if ask && r.people.length > 1}<Button kind="plain" size="sm" onclick={() => ask(p.request)}>Ask {p.username}</Button>{/if}
        </p>
        {#if p.what}<p class="said">{p.what}</p>{:else}<p class="said none">No words of their own.</p>{/if}
        {#each p.messages as m, i (i)}
          <p class="said" class:ours={m.from === "admin"}><b>{m.name}</b>{m.text}</p>
        {/each}
        {#if p.state === "question"}<p class="said none">The answer is still to come.</p>{/if}
      </div>
    </li>
  {/each}
</ul>

<style>
  .people {
    display: grid;
    gap: 16px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 11px;
  }
  p {
    margin: 0;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 8px;
    min-height: 26px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .line strong {
    font-size: 14px;
    font-weight: 500;
    color: var(--color-ink);
  }
  .said {
    max-width: 68ch;
    margin-top: 4px;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .said.ours {
    color: var(--color-text);
  }
  .said b {
    margin-right: 8px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-muted);
  }
  .none {
    color: var(--color-muted);
    font-size: 13px;
  }
</style>
