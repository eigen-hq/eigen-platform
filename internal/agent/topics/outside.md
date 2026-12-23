---
when: "Other agents and outside tools: MCP servers, remote agents, handing part of the task to another agent"
tools: [listMCPServers, listMCPTools, callMCPTool, listRemoteAgents, sendRemoteMessage, getRemoteTask, askAgent, getAgentTask]
covers: [mcp-servers, remote-agents, web, sso-clients]
---
Tools a server marks read-only run at once. Any other call waits for the person's yes and then runs once, since the cell cannot undo it: propose one at a time, with all its arguments. Its result comes as the output of a call named approved-<step>. If it may have run, check its effect before you propose it again.
