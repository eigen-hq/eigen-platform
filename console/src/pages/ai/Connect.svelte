<script lang="ts">
  // The cell's first AI, connected right where somebody needs one (E-1870):
  // every way the page AI and the first setup have, in one form. Whoever
  // opened it goes on from there.
  import { setContext } from "svelte";
  import { api, applied } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { fetched } from "../../lib/fetching";
  import { AI_SERVICES, ANTHROPIC } from "../../lib/keyhelp";
  import { ask } from "../../shell/ask.svelte";
  import { setup } from "../../shell/setup.svelte";
  import DutySteps from "./DutySteps.svelte";
  import ProviderForm from "./ProviderForm.svelte";

  let { onready }: { /** One is connected, or somebody's assistant came by. */ onready?: () => void } = $props();

  // What goes wrong in here is no case for an agent: there is none yet.
  setContext("talk", true);

  // It is connected by now, whatever the setup's list says.
  const relist = () => setup.load().catch((e: unknown) => console.error("the setup did not load; the AI is connected all the same", e));
  async function save(body: components["schemas"]["ModelsRequest"]) {
    applied(await api.PUT("/v0/models", { body }));
    fetched(ANTHROPIC.id, ...AI_SERVICES.map((s) => s.id));
    ask.brain = true;
    await relist();
    onready?.();
  }
</script>

<ProviderForm first asks {save}>
  {#snippet mine()}<DutySteps away onhere={(d) => ((ask.duty = d.by ?? ""), void relist(), onready?.())} />{/snippet}
</ProviderForm>
