# Guide: Models and keys

The cell's agents, and the apps that use AI, reach a language model only through the cell's own model gateway. You choose the providers behind it; their keys stay in the cell. Everything about models is in Organization, `https://console.{{domain}}/organization`, sections **Models**, **Models in the cell**, **Keys from outside** and **Budget**. Until a provider is set, agent tasks wait.

Add a provider: under **Models**, press **Set up** (or **Add provider**). Enter **Name**, choose **Provider** (Anthropic, any OpenAI-compatible API, hosted or on your own hardware, or an open model the cell runs itself), the **Model** and the **Key**, and press **Check and save**. The cell checks the key with the provider first; the gateway takes the change within a minute, and no agent needs a restart.

Several providers: they serve in an order. The first serves the cell's model; when it fails, the next takes over. **Routing** sets the order and the **Model for long conversations**. **Models** also lists the tokens per account since the gateway last started.

What reaches the provider: the task's messages and the tool results the agent reads, for example an app's state or a log excerpt. Choose the provider with that in mind; an open model in the cell keeps everything inside it.

An open model the cell runs itself: under **Models in the cell**, press **Add a model**. The cell downloads the model file and runs it with llama.cpp on its machines; a copy no machine has room for waits and says why. **Memory for copies** shows the room.

Ask the agents: "use Anthropic for the agents" or "run an open model in the cell". The agent reads the current setting (`getModels`, `listCellModels`, `getModelRoom`) and proposes the change; you approve it in the task and enter the key yourself. Agents never see a key.

Keys from outside, for a client beyond the cell such as an editor on a laptop: under **Keys from outside**, press **Make a key**, enter **What it is for** (lowercase letters, digits and hyphens) and copy the key: the console shows it once, and the cell keeps only a fingerprint of it. The client uses the cell's model gateway at `https://models.{{domain}}`: Anthropic's Messages API there, or the OpenAI-compatible API at `https://models.{{domain}}/v1`, with the key. A key reaches the same models as the agents: ask for the model `default`, the cell's model, or a provider's model by its name. **Remove** ends a key at once. Only admins make keys.

Budget: under **Budget**, set a monthly budget (per calendar month, UTC) for all agents together, per agent, department, app and key from outside. An agent that reaches its budget, or the one of all, ends its task, and new tasks wait; an app or a key from outside at its budget is refused within a minute, until the next month or a higher budget. The section lists what each spent this month.
