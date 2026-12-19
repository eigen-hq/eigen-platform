<script lang="ts">
  // Buttons: primary (ink), outline, plain (text only) and warn (for what
  // removes or undoes something). A link when href is set; an external one
  // opens in a new tab and tells the other site nothing.
  import type { Snippet } from "svelte";
  import type { HTMLButtonAttributes } from "svelte/elements";
  let {
    kind = "primary",
    size = "md",
    href,
    external = false,
    children,
    ...rest
  }: { kind?: "primary" | "outline" | "plain" | "warn"; size?: "sm" | "md" | "lg"; href?: string; external?: boolean; children: Snippet } & HTMLButtonAttributes = $props();
</script>

{#if href}
  <a class="btn {kind} {size}" {href} target={external ? "_blank" : undefined} rel={external ? "noopener noreferrer" : undefined}>{@render children()}</a>
{:else}
  <button class="btn {kind} {size}" type="button" {...rest}>{@render children()}</button>
{/if}

<style>
  .btn {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: 34px;
    padding: 0 14px;
    border: 1px solid transparent;
    border-radius: var(--r-md);
    font-weight: 500;
    white-space: nowrap;
    transition: background-color 0.16s ease;
  }
  .sm {
    height: 30px;
    padding: 0 11px;
    font-size: 13px;
  }
  /* A finger needs at least 32px. */
  @media (max-width: 720px) {
    .sm {
      height: 32px;
    }
  }
  .lg {
    height: 40px;
    padding: 0 16px 0 18px;
    border-radius: var(--r-md);
  }
  .primary {
    background: var(--ink);
    color: var(--bg-page);
  }
  .primary:hover:not(:disabled) {
    background: color-mix(in srgb, var(--ink) 88%, var(--bg-page));
  }
  .outline {
    border-color: var(--line);
    background: var(--surface);
    color: var(--ink);
  }
  .outline:hover:not(:disabled),
  .plain:hover:not(:disabled) {
    background: color-mix(in oklch, var(--ink) 5%, var(--surface));
  }
  .plain {
    padding: 0 8px;
    background: transparent;
    color: var(--t2);
  }
  .warn {
    border-color: color-mix(in oklch, var(--warn) 50%, transparent);
    background: color-mix(in oklab, var(--warn) 14%, var(--surface));
    color: var(--warn-ink);
  }
</style>
