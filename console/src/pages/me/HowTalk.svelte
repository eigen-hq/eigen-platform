<script lang="ts">
  // How the platform talks to the person (E-554, E-1130): the answers as they
  // look, short or long, plain or technical, in their language, and the same
  // message beside them as each setting says it.
  import { LANGUAGE, LANGUAGES, type Language } from "../../lib/languages";
  import type { Preferences } from "../../lib/prefs.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Result from "./Result.svelte";

  let { draft, lost, result, save, onretry }: { draft: Preferences | null; lost: unknown; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onretry: () => void } = $props();

  // One made-up outage, as each setting says it.
  const SAY: Record<Language, Record<Preferences["words"], Record<Preferences["length"], string>>> = {
    en: {
      plain: {
        short: "Passwords was down briefly. It runs again.",
        normal: "Passwords could not be reached for two minutes. I restarted it, and it runs again. You need not do anything.",
        long: "Passwords could not be reached today from 9:12 to 9:14: the app had run out of memory. I gave it more, restarted it and then checked that signing in works. You need not do anything.",
      },
      technical: {
        short: "Vaultwarden: OOM, limit raised to 512 MB, restarted.",
        normal: "Vaultwarden was killed twice (OOM at 256 MB). Limit set to 512 MB, restarted, sign-in checked.",
        long: "Vaultwarden was killed by the kernel at 9:12 and 9:13 (OOM, limit 256 MB). Since the update to 1.32.5 it holds more in memory. I set the limit to 512 MB, restarted the container and checked the sign-in.",
      },
    },
    de: {
      plain: {
        short: "Passwörter war kurz nicht erreichbar. Es läuft wieder.",
        normal: "Passwörter war zwei Minuten lang nicht erreichbar. Ich habe es neu gestartet, jetzt läuft es wieder. Du musst nichts tun.",
        long: "Passwörter war heute von 9:12 bis 9:14 Uhr nicht erreichbar, weil der App der Arbeitsspeicher ausging. Ich habe ihr mehr gegeben, sie neu gestartet und geprüft, dass das Anmelden klappt. Du musst nichts tun.",
      },
      technical: {
        short: "Vaultwarden: OOM, Limit auf 512 MB erhöht, neu gestartet.",
        normal: "Vaultwarden wurde zweimal beendet (OOM bei 256 MB). Limit auf 512 MB gesetzt, neu gestartet, Anmeldung geprüft.",
        long: "Vaultwarden wurde um 9:12 und 9:13 Uhr vom Kernel beendet (OOM, Limit 256 MB). Seit dem Update auf 1.32.5 hält es mehr im Speicher. Ich habe das Limit auf 512 MB gesetzt, den Container neu gestartet und die Anmeldung geprüft.",
      },
    },
  };
  const HELLO: Record<Language, string> = { en: "Hello", de: "Hallo" };
  const MEMORY: Record<Language, string> = { en: "memory", de: "Speicher" };
  const speaks = $derived(draft?.language ?? "en");
  // Each length by the lines of its answer.
  const LENGTHS: [Preferences["length"], string, number[]][] = [["short", "Short", [70]], ["normal", "Normal", [100, 60]], ["long", "In detail", [100, 86, 100, 48]]];
  const WORDS: [Preferences["words"], string][] = [["plain", "Plain"], ["technical", "Technical"]];
  const LENGTH: Record<Preferences["length"], string> = { short: "Short", normal: "Normal length", long: "In detail" };
</script>

{#if !draft}
  <div class="dsec"><Failure error={lost} doing="reading how I talk to you" {onretry} /></div>
{:else}
  <div class="dsec ht">
    <div>
      <div class="ds-b first"><b>{LENGTH[draft.length]}, in {draft.words} {LANGUAGE[speaks]}</b></div>
      <div class="pk" role="radiogroup" aria-label="Length of the answers">
        {#each LENGTHS as [k, name, lines] (k)}
          <button type="button" role="radio" aria-checked={draft.length === k} class:on={draft.length === k} onclick={() => save({ length: k })}>
            <span class="bb" aria-hidden="true">{#each lines as w, i (i)}<i style:width="{w}%"></i>{/each}</span>{name}
          </button>
        {/each}
      </div>
      <div class="pk" role="radiogroup" aria-label="Words of the answers">
        {#each WORDS as [k, name] (k)}
          <button type="button" role="radio" aria-checked={draft.words === k} class:on={draft.words === k} onclick={() => save({ words: k })}>
            <span class="bb w" aria-hidden="true">{#if k === "plain"}<u lang={speaks}>{MEMORY[speaks]}</u>{:else}<code>512 MB</code>{/if}</span>{name}
          </button>
        {/each}
      </div>
      <div class="pk" role="radiogroup" aria-label="Language">
        {#each LANGUAGES as [k, name] (k)}
          <button type="button" role="radio" lang={k} aria-checked={speaks === k} class:on={speaks === k} onclick={() => save({ language: k })}>
            <span class="bb w" aria-hidden="true">{HELLO[k]}</span>{name}
          </button>
        {/each}
      </div>
      <Result {result} doing="saving how I talk to you" />
    </div>
    <div class="say" aria-live="polite" aria-label="An example">
      <Mascot mood="hello" size={44} ring /><p lang={speaks}>{SAY[speaks][draft.words][draft.length]}</p>
      {#if speaks !== "en"}<small>I write to you like this, in mails and answers. The sign-in and your apps follow; the pages here still speak English.</small>{/if}
    </div>
  </div>
{/if}

<style>
  .ht {
    display: grid;
    grid-template-columns: minmax(0, 0.9fr) minmax(0, 1fr);
    gap: var(--s5) var(--s8);
    align-items: center;
  }
  /* The answers as bubbles: as many lines as each has. */
  .pk {
    display: flex;
    gap: 8px;
    margin-top: var(--s4);
  }
  .pk button {
    flex: 1 1 0;
    display: grid;
    gap: 10px;
    min-width: 0;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 500;
    text-align: left;
    transition: box-shadow var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .pk button:is(:hover, :focus-visible) {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .pk button.on {
    color: var(--ink);
    font-weight: 600;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .bb {
    display: grid;
    gap: 5px;
    align-content: center;
    height: 48px;
    padding: 0 12px;
    border-radius: 10px 10px 10px 3px;
    background: var(--surface);
  }
  .bb i {
    height: 4px;
    border-radius: 2px;
    background: var(--hl3);
    transform-origin: left;
  }
  .on .bb i {
    background: var(--ink);
  }
  :global(:root[data-lv]) .on .bb i {
    background: linear-gradient(90deg, var(--g1), var(--g2));
  }
  .bb.w {
    font-size: var(--t-sm);
  }
  .bb u {
    justify-self: start;
    text-decoration: underline dotted;
    text-underline-offset: 4px;
  }
  .bb code {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: var(--t-cap);
  }
  .say {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr);
    gap: 14px;
    align-items: end;
  }
  .say small {
    grid-column: 2;
    font-size: var(--t-sm);
    color: var(--mute);
    text-wrap: pretty;
  }
  .say p {
    margin: 0;
    padding: 18px 20px;
    border-radius: var(--r-lg) var(--r-lg) var(--r-lg) 4px;
    background: var(--bg-page);
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: var(--lh);
    letter-spacing: var(--tr-s);
    text-wrap: pretty;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .bb i {
      animation: growx 0.4s var(--ease) 0.2s backwards;
    }
  }
  @container sheet (max-width: 860px) {
    .ht {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
