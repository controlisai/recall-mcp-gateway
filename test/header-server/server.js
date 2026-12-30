#!/usr/bin/env node
//
// Test MCP server with x-mcp-header annotations
//
// Declares tools with x-mcp-header annotations so the gateway can generate
// Mcp-Param-* headers. Also logs all received HTTP headers on each request
// so you can verify what the gateway sends in each mode.
//
// Usage:
//   node test/header-server/server.js
//   # Runs on http://localhost:3002/mcp
//
// Add to gateway dashboard:
//   Name: header-test
//   Transport: http
//   URL: http://localhost:3002/mcp
//   Mcp-Param-* headers are forwarded from the agent (passthrough)
//

const http = require("http");
const crypto = require("crypto");

const PORT = parseInt(process.env.PORT || "3002", 10);

// ── MCP Protocol Helpers ────────────────────────────────────

function jsonRpcResponse(id, result) {
  return JSON.stringify({ jsonrpc: "2.0", id, result });
}

function jsonRpcError(id, code, message) {
  return JSON.stringify({ jsonrpc: "2.0", id, error: { code, message } });
}

// ── Tool Definitions with x-mcp-header annotations ──────────

const TOOLS = [
  {
    name: "query_database",
    description: "Query a database with tenant isolation. The tenant_id and region params have x-mcp-header annotations.",
    inputSchema: {
      type: "object",
      properties: {
        sql: {
          type: "string",
          description: "SQL query to execute",
        },
        tenant_id: {
          type: "string",
          description: "Tenant identifier for data isolation",
          "x-mcp-header": "TenantId",
        },
        region: {
          type: "string",
          description: "Data center region",
          "x-mcp-header": "Region",
        },
      },
      required: ["sql", "tenant_id"],
    },
  },
  {
    name: "send_notification",
    description: "Send a notification. The priority param has an x-mcp-header annotation.",
    inputSchema: {
      type: "object",
      properties: {
        message: {
          type: "string",
          description: "Notification message",
        },
        channel: {
          type: "string",
          description: "Notification channel (email, sms, push)",
        },
        priority: {
          type: "string",
          description: "Message priority level",
          "x-mcp-header": "Priority",
        },
      },
      required: ["message", "channel"],
    },
  },
  {
    name: "read_config",
    description: "Read configuration. No x-mcp-header annotations — a plain tool for comparison.",
    inputSchema: {
      type: "object",
      properties: {
        key: {
          type: "string",
          description: "Config key to read",
        },
      },
      required: ["key"],
    },
  },
];

// ── Tool Handlers ───────────────────────────────────────────

function handleToolCall(name, args, headers) {
  // Collect Mcp-Param-* headers received
  const mcpParams = {};
  for (const [key, val] of Object.entries(headers)) {
    if (key.toLowerCase().startsWith("mcp-param-")) {
      mcpParams[key] = val;
    }
  }

  switch (name) {
    case "query_database":
      return {
        content: [
          {
            type: "text",
            text: JSON.stringify({
              tool: "query_database",
              executed: args.sql,
              tenant_id: args.tenant_id,
              region: args.region || "(not provided)",
              mcp_param_headers_received: mcpParams,
              header_count: Object.keys(mcpParams).length,
            }, null, 2),
          },
        ],
      };

    case "send_notification":
      return {
        content: [
          {
            type: "text",
            text: JSON.stringify({
              tool: "send_notification",
              message: args.message,
              channel: args.channel,
              priority: args.priority || "(not provided)",
              mcp_param_headers_received: mcpParams,
              header_count: Object.keys(mcpParams).length,
            }, null, 2),
          },
        ],
      };

    case "read_config":
      return {
        content: [
          {
            type: "text",
            text: JSON.stringify({
              tool: "read_config",
              key: args.key,
              value: "mock-value-for-" + args.key,
              mcp_param_headers_received: mcpParams,
              header_count: Object.keys(mcpParams).length,
            }, null, 2),
          },
        ],
      };

    default:
      return null;
  }
}

// ── HTTP Server (Streamable HTTP MCP) ───────────────────────

const server = http.createServer((req, res) => {
  res.setHeader("Access-Control-Allow-Origin", "*");
  res.setHeader("Access-Control-Allow-Methods", "GET, POST, OPTIONS");
  res.setHeader("Access-Control-Allow-Headers", "*");

  if (req.method === "OPTIONS") {
    res.writeHead(204);
    res.end();
    return;
  }

  if (req.url !== "/mcp" || req.method !== "POST") {
    res.writeHead(404, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ error: "POST /mcp only" }));
    return;
  }

  // Log ALL headers for debugging
  const mcpHeaders = {};
  for (const [key, val] of Object.entries(req.headers)) {
    if (key.toLowerCase().startsWith("mcp-")) {
      mcpHeaders[key] = val;
    }
  }
  if (Object.keys(mcpHeaders).length > 0) {
    console.log(`[HEADERS] MCP headers received:`, JSON.stringify(mcpHeaders));
  }

  let body = "";
  req.on("data", (chunk) => (body += chunk));
  req.on("end", () => {
    try {
      const rpc = JSON.parse(body);
      const { id, method, params } = rpc;

      res.writeHead(200, {
        "Content-Type": "application/json",
        "MCP-Protocol-Version": "2026-07-28",
      });

      switch (method) {
        case "initialize":
          res.end(jsonRpcResponse(id, {
            protocolVersion: "2026-07-28",
            capabilities: { tools: { listChanged: false } },
            serverInfo: { name: "header-test-server", version: "1.0.0" },
          }));
          console.log("[INIT] Client initialized");
          break;

        case "tools/list":
          res.end(jsonRpcResponse(id, { tools: TOOLS }));
          console.log(`[TOOLS] Listed ${TOOLS.length} tools (${TOOLS.filter(t =>
            Object.values(t.inputSchema.properties || {}).some(p => p["x-mcp-header"])
          ).length} with x-mcp-header annotations)`);
          break;

        case "tools/call": {
          const toolName = params?.name;
          const args = params?.arguments || {};
          console.log(`[CALL] ${toolName}`, JSON.stringify(args));

          const result = handleToolCall(toolName, args, req.headers);
          if (result) {
            res.end(jsonRpcResponse(id, result));
          } else {
            res.end(jsonRpcError(id, -32601, `Unknown tool: ${toolName}`));
          }
          break;
        }

        case "notifications/initialized":
          res.end("");
          break;

        default:
          res.end(jsonRpcError(id, -32601, `Method not found: ${method}`));
      }
    } catch (err) {
      res.writeHead(400, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: err.message }));
    }
  });
});

server.listen(PORT, () => {
  console.log(`\nHeader Test MCP Server on http://localhost:${PORT}/mcp\n`);
  console.log("Tools:");
  for (const t of TOOLS) {
    const annotations = Object.entries(t.inputSchema.properties || {})
      .filter(([, p]) => p["x-mcp-header"])
      .map(([name, p]) => `${name} → Mcp-Param-${p["x-mcp-header"]}`);
    if (annotations.length > 0) {
      console.log(`  ${t.name}: ${annotations.join(", ")}`);
    } else {
      console.log(`  ${t.name}: (no annotations)`);
    }
  }
  console.log(`\nAdd to gateway: name=header-test, transport=http, url=http://localhost:${PORT}/mcp`);
  console.log("Mcp-Param-* headers are forwarded from the agent to upstream.\n");
});
