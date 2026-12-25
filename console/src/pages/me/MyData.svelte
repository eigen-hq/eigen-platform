<script lang="ts">
  // What the platform keeps about the person, theirs to take along with one
  // click (E-1261): nobody has to ask an admin for it, or say why.
  import { savePersonData } from "../../lib/save";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { moment } from "../../shell/moment.svelte";

  // Someone from outside (E-939) has no agents here, and no guide.
  let { guest = false }: { guest?: boolean } = $props();
  let busy = $state(false);
  let file = $state("");
  let failed = $state<unknown>(null);

  async function take() {
    busy = true;
    failed = null;
    try {
      file = await savePersonData();
      moment.show("happy");
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<Section icon="shield" title="What is kept about you" statement="All of it, in one file for you" caption={guest ? "Your account, your sign-ins and what you did here. It says how long each of it stays." : "Your account, our conversations, what I noted about you, your sign-ins. It says how long each of it stays."}>
  {#if file}<Notice>{file} is in your downloads. Unpack it and open your-data.html.</Notice>{/if}
  {#if failed}<Failure error={failed} doing="putting your data together" onretry={take} />
  {:else}
    <div class="go">
      <button type="button" class="b" disabled={busy} onclick={take}><Icon name="out" size={14} />{busy ? "Putting it together …" : "Download it"}</button>
      {#if !guest}<a class="lk" href="/guide/data-protection">What stays how long ›</a>{/if}
    </div>
  {/if}
</Section>

<style>
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s3) var(--s4);
    margin-top: var(--s4);
  }
  .go .b {
    gap: 8px;
  }
  .lk {
    font-size: var(--t-sm);
  }
</style>
