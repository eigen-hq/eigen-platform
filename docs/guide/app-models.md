> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Choose the models an app uses

See which AI models an app calls and what it used, switch one without touching the app, and know where its dictation goes.

An app that uses AI calls models of the cell with a key of its own. It may call several: a strong one for hard work, a fast and cheap one for quick work such as a title or sorting mail. Each has a name of the app's, such as `default` or `fast`, and you decide which model answers it.

Before you start: you need an admin role to switch a model. Everyone who may open the app sees which models it uses.

## See what an app uses

1. Open Apps, `https://console.cell.example.com/apps`, and open the app.
2. Under **AI**, each name the app calls is one row: who answers it, with the maker's logo, and how many calls it made since the model gateway last started. The exact model and its tokens are under **Show for technicians**.
3. **Dictation and reading aloud** shows when the app uses the cell's speech model and voice: how many recordings it had written down and how many texts it had read aloud.

Result: you see at a glance what the app costs in AI and where its requests go.

For the app's tokens per day over the last 30 days, and whether it suddenly uses more than usual, assistants and agents read `getModelsTokens` ([Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)).

## Switch a model

1. On the app's page, under **How it is set up**, press **AI**, then **Change model** beside the name.
2. Pick the model: the cell's usual model, its fast one for short, simple work, a provider's own model, a model the cell runs itself, or **Another model of a provider**, which you type as provider and model, such as `anthropic/claude-haiku-4-5`.
3. Press **Switch**.

Result: a change of the app, which may wait for approval like any other. Once it runs, the app's next request goes to the new model. The app keeps sending the same name, so it does not restart.

## See each question and answer

With Langfuse in the cell, an admin can have every question to the app's AI and its answer shown there: press **AI** on the app's page, then **Show them** ([Look into and score the AI's answers](https://get.eigen-platform.com/docs/guide/ai-quality.md)).

## Good to know

- The first name also answers any name the app sends that it did not declare, so software with a model name of its own still works.
- On AI, `https://console.cell.example.com/ai`, the picture draws which model answers each agent, app and key, and what each spent this month. **All of them ›** under **Who uses it** lists their tokens, with each one's models one click deeper.
- Dictation and reading aloud run in the cell: recordings and text reach no provider, unless an admin chose one for them ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)). The speech model finds the language by itself; the voice reads German and English.
- An app's budget covers all of its models (see [Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)). The cell's own speech model and voice cost nothing; a provider's count in the budget. An app may use them 600 times an hour, so one stuck in a loop does not keep them busy for everyone; after that it waits for the next hour.

## If it does not work

- The app's AI fails after a switch: the model you picked may not exist at that provider. Switch back, or check the model's name at the provider.
- The app's AI stops with "unauthorized": it reached its budget (see [Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)).
- **Change model** is missing: a change of its models is on its way. Open it under Changes, or wait until it ran.
- Usage reads "No calls since the gateway started": the gateway counts from its last start, which every provider change brings.

## Details

- The app declares its models in its manifest, `needs.models`, each with its own name and, if its makers suggest one, a model. `needs.speech` adds the speech model and voice. Both share one key.
- The gateway knows each name as `<app>/<name>`; a template hands the app that name, so two apps may both have a `fast` that answers differently.
- Usage counts per model that answered, so two names on the same model count together.
- Agents read an app (`getApp`) and may propose the switch as a change of the app; you approve it.
