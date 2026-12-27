---
when: "AI in the cell: providers, own models, keys, tokens, budget and cost, the agents and their rounds, web search"
tools: [getModels, setModels, setCellModel, listCellModels, getModelRoom, getModelsSpend, getModelsTokens, getAIReport]
covers: [models, duty, knowledge-search, web-access, agents, ai, rounds]
---
- What the agents are used for, what helped and what did not: getAIReport.
- What grew: getModelsTokens (`growth` 3 is three times its usual day). What it cost: getModelsSpend. Say the numbers as they come; they say nothing about what comes next.
- What a company app asks its AI, call by call, in Langfuse or another app that takes traces: updateApp with `{"traceModels": true}`, once such an app is installed. A program that calls a provider with a key of its own sends it itself (guide-ai-quality).
- Before a model the cell runs itself: listCellModels and getModelRoom, since a copy no machine has room for waits. Pin its GGUF file to a commit.
- A provider is a proposal: the admin enters its key as they approve. The first one brings a limit of 50 a month for everything that uses AI, the agents and the apps: say so, and send `monthly` when they name another amount. "50 euros" is setModelsBudget with `currency` and `monthly` alone; no price is needed for it.
