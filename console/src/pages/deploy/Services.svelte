<script lang="ts">
  // The services an app brings (E-414): what runs in the app, what the cell
  // does instead, and what it runs without, each left-out one with what
  // people go without and a way to add it or ask.
  import { andList, CELL_GIVES, ENGINES, serviceGroups, uniqueServices, type AppService, type Deploy } from "../../lib/deploy";
  import { mark, serviceKeys } from "../../lib/logos";
  import { failureAsk } from "../../lib/task";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";

  let { d, name, onadd, onclose }: { d: Deploy; name: string; onadd?: (s: AppService, helpers: AppService[]) => void; onclose: () => void } = $props();
  const services = $derived(uniqueServices(d.detected?.scan?.services));
  const g = $derived(serviceGroups(d.services));
  const grouped = $derived(!!d.services?.length);
  const engine = $derived(ENGINES.find(([k]) => k === (d.found?.database?.engine || "postgres"))?.[1] ?? "PostgreSQL");
  const gives = (s: AppService) => (s.by === "database" ? `The cell's ${engine}` : CELL_GIVES[s.by ?? "entrance"].title);
  const from = (s: { image?: string; build?: string }) => (s.image ? "Ready-made" : `Built from ${[d.input.path, s.build && s.build !== "." ? `${s.build}/Dockerfile` : "Dockerfile"].filter(Boolean).join("/")}`);
  // The service's name comes from the app's own files: it goes along as data.
  const about = (s: AppService) => ask.open(failureAsk([`What does ${name} lose without this service of its Compose file, and ${s.blocked ? "what can I do about it" : "should I add it"}?`], s.name, "Read its files before you answer."), name, true);
</script>

{#snippet face(s: { name: string; image?: string })}<AppIcon title={s.name} mark={mark(serviceKeys(s))} size={36} />{/snippet}

<Sheet title="Services" icon="apps" wide {onclose}>
  {#if grouped}
    {#if g.out.length}
      <h3>Left out</h3>
      {#each g.out as s (s.name)}
        {@const w = g.helpers.get(s.name) ?? []}
        <Row title={s.name} note={[s.loses ?? "I do not know yet what it does here.", s.blocked ?? "", w.length ? `With ${andList(w.map((x) => x.name))}.` : "", s.profiles?.length ? "Optional in its Compose file." : ""].filter(Boolean).join(" ")}>
          {#snippet lead()}{@render face(s)}{/snippet}
          {#snippet trail()}
            {#if onadd && !s.blocked}<button class="b p" onclick={() => onadd(s, w)}>Add it</button>{/if}
            {#if ask.can}<button class="b" onclick={() => about(s)}>Ask</button>{/if}
          {/snippet}
        </Row>
      {/each}
    {/if}
    {#if g.app.length}
      <h3>In the app</h3>
      {#each g.app as s (s.name)}<Row title={s.name} note={from(s)}>{#snippet lead()}{@render face(s)}{/snippet}</Row>{/each}
    {/if}
    {#if g.cell.length}
      <h3>From the cell</h3>
      {#each g.cell as s (s.name)}<Row title={gives(s)} note="instead of {s.name}">{#snippet lead()}{@render face(s)}{/snippet}</Row>{/each}
    {/if}
  {:else}
    {#each services as s (s.name)}<Row title={s.name} note={[from(s), s.dependsOn?.length ? `needs ${andList(s.dependsOn)}` : ""].filter(Boolean).join(", ")}>{#snippet lead()}{@render face(s)}{/snippet}</Row>{/each}
  {/if}
  <h3>For technicians</h3>
  <div class="ap-t">{#each services as s (s.name)}<div><span>{s.name}</span><b>{s.image ?? from(s)}{s.ports?.length ? ` · ${s.ports.join(", ")}` : ""}</b></div>{/each}</div>
</Sheet>

<style>
  h3 {
    margin: var(--s5) 0 var(--s1);
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
  }
  h3:first-child {
    margin-top: 0;
  }
  .ap-t b {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-weight: 500;
    overflow-wrap: anywhere;
  }
</style>
