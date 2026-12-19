<script lang="ts">
  // One AI provider (E-511): what it got this month, what it cost, where it
  // sits, and who asked it. An app opens its own sheet.
  import { appOfUse, money, nameOf, providerLogo, providerPlace, providerTitle, tokens, useKind, type Boundary, type BProvider } from "../../lib/boundary";
  import { mark, type Mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Sheet from "../../ds/Sheet.svelte";
  import Tech from "../../ds/page/Tech.svelte";

  let { b, provider, appMark, onapp, onclose }: { b: Boundary; provider: BProvider; appMark: (name: string) => Mark | undefined; onapp: (name: string) => void; onclose: () => void } = $props();

  const useTitle = (u: BProvider["users"][number]) => (u.kind === "app" || u.kind === "own" ? (b.apps.find((a) => a.name === appOfUse(u))?.title ?? u.name) : u.kind === "person" ? nameOf(b, u.name) : u.name);
  const groups = $derived(Object.entries(useKind).map(([k, label]) => ({ label, users: provider.users.filter((u) => u.kind === k) })).filter((g) => g.users.length));
</script>

{#snippet logo(name: string, title: string)}<AppIcon {title} mark={appMark(name)} size={32} />{/snippet}
{#snippet icon(n: IconName)}<span class="mt neu"><Icon name={n} size={17} /></span>{/snippet}

<Sheet title={providerTitle(provider)} icon="ai" wide {onclose}>
  {#snippet lead()}{@const m = provider.inside ? undefined : mark(providerLogo(provider))}{#if m}<AppIcon title={providerTitle(provider)} mark={m} size={32} />{:else}<Icon name={provider.inside ? "server" : "spark"} />{/if}{/snippet}
  <div class="nums">
    <span><b>{tokens(provider.input)}</b>tokens in</span><span><b>{tokens(provider.output)}</b>tokens out</span><span><b>{provider.inside ? "free" : money(provider.cost, b.models.currency)}</b>{provider.unpriced.length ? `without ${provider.unpriced.join(", ")}` : "this month"}</span><span><b>{provider.inside ? "Your cell" : provider.country ? providerPlace(provider).replace("Based in ", "") : "Unknown"}</b>{provider.inside ? "nothing leaves" : provider.country ? "based in" : "country, ask them"}</span>
  </div>
  {#each groups as g (g.label)}
    <div class="lg-d">{g.label}</div>
    {#each g.users as u (u.kind + u.name)}
      {@const an = appOfUse(u)}
      {#if an}
        <button type="button" class="prow sr" onclick={() => onapp(an)}>
          {@render logo(an, useTitle(u))}
          <span class="nm">{useTitle(u)}<small>{u.data} · {u.models.join(", ")}</small></span>
          <span class="tr"><time>{tokens(u.input + u.output)} tokens · {provider.inside ? "free" : money(u.cost, b.models.currency)}</time></span>
        </button>
      {:else}
        <div class="prow">
          {@render icon(u.kind === "agent" ? "robot" : u.kind === "person" ? "user" : u.kind === "key" ? "key" : "know")}
          <span class="nm">{useTitle(u)}<small>{u.data} · {u.models.join(", ")}</small></span>
          <span class="tr"><time>{tokens(u.input + u.output)} tokens · {provider.inside ? "free" : money(u.cost, b.models.currency)}</time></span>
        </div>
      {/if}
    {/each}
  {:else}
    <p class="says">Nobody used it this month.</p>
  {/each}
  <Tech cells={[["Provider", provider.name || "none named"], ["Kind", provider.kind], ["Address", provider.host ?? "–"], ["Models", provider.models.join(", ") || "–"]]} />
</Sheet>

<style>
  .nums {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3) var(--s6, 32px);
    margin-bottom: var(--s4);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .nums span {
    display: grid;
  }
  .nums b {
    font-size: var(--t-title);
    font-weight: 600;
    color: var(--ink);
  }
  button.prow {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-cap);
    color: inherit;
    text-align: left;
  }
  .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
    font-size: var(--t-sm);
  }
</style>
