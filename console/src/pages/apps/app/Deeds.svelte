<script lang="ts">
  // What people come to an app's page to do (E-1340), in one bar under its
  // name and always in the same place: each leads right to where it is done.
  import { itemPath } from "../../../lib/route";
  import Icon from "@cell/ui/Icon.svelte";
  import { phone } from "../../../ds/phone.svelte";
  import type { AppPage } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const kept = $derived(s.admin && !!s.backups?.length && !app.owner && !app.copyOf);
  const runs = $derived(s.admin && !s.paused && app.phase !== "Removing");
</script>

{#if app.url || s.admin}
  {@const alone = phone.current && (s.confirming === "restart" || s.restarting)}
  <div class="deeds dsec" class:rounds={phone.current && !alone} role="group" aria-label="What would you like to do?">
    {#if !alone}
    {#if s.paused && s.admin && !s.pauseAsked}<button class="b p" onclick={() => s.setPaused(false)}>{#if phone.current}<Icon name="up" size={15} />{/if}Start</button>
    {:else if app.url && !app.cutOff && !s.paused}<a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open<Icon name={phone.current ? "out" : "go"} size={12} /></a>{/if}
    {#if s.admin && !app.owner && !s.block && !app.copyOf}<button class="b" onclick={() => s.show("access")}><Icon name="team" size={15} />Give access</button>{/if}
    {#if kept}<a class="b" href="{itemPath('/backups', s.name)}"><Icon name="reset" size={15} />Restore something</a>{/if}
    {#if !phone.current && s.admin && s.pods?.length}<button class="b" onclick={s.openLog}><Icon name="log" size={15} />Log</button>{/if}
    {#if s.admin && app.setup}<button class="b" onclick={() => s.show("setup")}><Icon name="sliders" size={15} />Settings</button>{/if}
    {/if}
    {#if runs && !s.block}
      {#if s.restarting}<span class="okm">A restart is on its way</span>
      {:else if !s.asking}<Sure {s} key="restart" label="Restart" icon={phone.current ? "turn" : undefined} means="It is away for a moment. Its data and settings stay." run={s.restart} />{/if}
    {/if}
  </div>
{/if}

<style>
  .deeds.dsec {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2);
    margin: var(--s5) var(--pad) 0;
    padding: 0;
    border-radius: 0;
    background: none;
    container: none;
  }
  .deeds :global(.b) {
    height: 36px;
    padding: 0 14px;
    gap: 8px;
    text-decoration: none;
  }
  .deeds :global(.b:not(.p)) {
    background: var(--surface);
  }
  @media (max-width: 720px) {
    .deeds.dsec {
      margin: var(--s4) var(--s4) 0;
    }
    .deeds :global(.b) {
      height: 44px;
    }
    .deeds:not(.rounds) :global(.b) {
      flex: 1;
      justify-content: center;
    }
  }
</style>
