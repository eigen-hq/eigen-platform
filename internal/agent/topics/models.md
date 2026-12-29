---
when: "AI in the cell: providers, own models, keys, tokens, budget and cost, the agents and their rounds, web search"
tools: [getModelJobs, getModels, setModels, setCellModel, listCellModels, listOpenModels, getModelRoom, getModelsSpend, getModelsTokens, getAIReport]
covers: [models, media, duty, knowledge-search, web-access, agents, ai, rounds]
---
- What the agents are used for, what helped and what did not: getAIReport.
- What grew: getModelsTokens (`growth` 3 is three times its usual day). What it cost: getModelsSpend. Say the numbers as they come; they say nothing about what comes next.
- What a company app asks its AI, call by call, in Langfuse or another app that takes traces: updateApp with `{"traceModels": true}`, once such an app is installed. A program that calls a provider with a key of its own sends it itself (guide-ai-quality).
- Before a model the cell runs itself: listCellModels and getModelRoom, since a copy no machine has room for waits. listOpenModels says which models run here and which is best for the machines; for any other it takes the link to its page. "Everything on our own server, no provider": setModels with provider cell and the model's name, which starts it too.
- A provider is a proposal: the admin enters its key as they approve. The first one brings a limit of 50 a month for everything that uses AI, the agents and the apps: say so, and send `monthly` when they name another amount. "50 euros" is setModelsBudget with `currency` and `monthly` alone; no price is needed for it.
- Which model does what, and what none can do: getModelJobs. setModelJob names models for one job; without any it is automatic again, which is right for most. Dictation (listen) and reading aloud (speak) stay with the cell's own models by themselves; with a provider's, recordings and texts go there: say so before you set it.
- A picture or a video: makeMedia (callOperation). A video, and a slow picture, comes in the background: getMedia until `done`, then give the person the file.
