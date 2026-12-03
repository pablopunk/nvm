// Package toolservers is the "MCP Servers" capability: Nevermind as an MCP client. It reads mcp.json, imports other
// apps' server lists, computes launch plans and their fingerprints, keeps launch approvals, credential bindings and
// grants, starts servers through the LocalPrograms and ToolServerHTTP ports, and calls their tools. Start is the only
// authorized startup path and Invoke the only way to call a tool. It is independent of ai, ext, jobs and palette; the
// composition root injects their adapters. See docs/mcp-plan.md.
package toolservers
