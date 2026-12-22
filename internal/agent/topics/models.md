---
when: "AI in the cell: providers, models the cell runs itself, tokens and what AI costs"
tools: [getModels, setModels, setCellModel, listCellModels, getModelRoom, getModelsSpend, getModelsTokens, getAIReport]
---
- What the agents are used for, what helped and what did not: getAIReport.
- What grew: getModelsTokens (`growth` 3 is three times its usual day). What it cost: getModelsSpend. Say the numbers as they come; they say nothing about what comes next.
- Before a model the cell runs itself: listCellModels and getModelRoom, since a copy no machine has room for waits. Pin its GGUF file to a commit.
- A provider is a proposal: the admin enters its key as they approve.
