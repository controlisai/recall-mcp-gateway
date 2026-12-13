#!/usr/bin/env node
//
// Local test Authorization Server for recall-mcp-gateway
//
// Generates an RSA-2048 key pair on startup, serves JWKS, and mints JWTs.
//
// Usage:
//   node test/auth-server/server.js
//   # or with options:
//   PORT=9000 ISSUER=http://localhost:9000 AUDIENCE=http://localhost:8090/mcp node test/auth-server/server.js
//
// Endpoints:
//   GET  /.well-known/jwks.json          JWKS public key
//   POST /token                          Mint a JWT (see below)
//   GET  /token?sub=agent-1&scope=mcp    Quick token via GET
//
// POST /token body (JSON):
//   {
//     "sub": "agent-1",                  // required: subject (agent identity)
//     "scope": "mcp:tools read write",   // optional: space-separated scopes
//     "ttl": 3600,                       // optional: seconds until expiry (default: 1h)
//     "client_id": "my-client",          // optional: client_id claim
//     "act": { "sub": "delegator" },     // optional: delegation actor (RFC 8693)
//     "may_act": { "sub": "delegate" }   // optional: authorized delegate
//   }
//
// Gateway config:
//   auth_server:
//     issuer: "http://localhost:9000"
//     audience: "http://localhost:8090/mcp"
//     # jwks_url auto-derived: http://localhost:9000/.well-known/jwks.json
//

const http = require("http");
const crypto = require("crypto");

// ── Config ──────────────────────────────────────────────────
const PORT = parseInt(process.env.PORT || "9000", 10);
const ISSUER = process.env.ISSUER || `http://localhost:${PORT}`;
const AUDIENCE = process.env.AUDIENCE || "http://localhost:8090/mcp";
const DEFAULT_TTL = 3600; // 1 hour
const KID = "test-key-1";

// ── RSA Key Generation ──────────────────────────────────────
console.log("Generating RSA-2048 key pair...");
const { publicKey, privateKey } = crypto.generateKeyPairSync("rsa", {
  modulusLength: 2048,
  publicKeyEncoding: { type: "spki", format: "pem" },
  privateKeyEncoding: { type: "pkcs8", format: "pem" },
});

// Extract modulus and exponent for JWKS
const pubKeyDer = crypto.createPublicKey(publicKey).export({ type: "spki", format: "der" });
const jwk = exportRSAPublicKeyToJWK(pubKeyDer);

const JWKS = {
  keys: [
    {
      kty: "RSA",
      kid: KID,
      use: "sig",
      alg: "RS256",
      n: jwk.n,
      e: jwk.e,
    },
  ],
};

// ── JWT Helpers ─────────────────────────────────────────────
function base64url(buf) {
  return Buffer.from(buf).toString("base64url");
}

function signJWT(payload) {
  const header = { alg: "RS256", typ: "JWT", kid: KID };
  const headerB64 = base64url(JSON.stringify(header));
  const payloadB64 = base64url(JSON.stringify(payload));
  const signingInput = `${headerB64}.${payloadB64}`;

  const sign = crypto.createSign("RSA-SHA256");
  sign.update(signingInput);
  const signature = sign.sign(privateKey);

  return `${signingInput}.${base64url(signature)}`;
}

function mintToken(params) {
  const now = Math.floor(Date.now() / 1000);
  const ttl = params.ttl || DEFAULT_TTL;

  const payload = {
    iss: ISSUER,
    aud: AUDIENCE,
    sub: params.sub || "anonymous",
    iat: now,
    nbf: now,
    exp: now + ttl,
  };

  // Only include jti for short-lived tokens (one-time use / token exchange).
  // Long-lived bearer tokens reused across requests must NOT have jti,
  // otherwise the gateway's replay prevention cache will reject repeat calls.
  if (params.jti !== false && ttl <= 300) {
    payload.jti = crypto.randomUUID();
  }

  if (params.scope) payload.scope = params.scope;
  if (params.client_id) payload.client_id = params.client_id;
  if (params.act) payload.act = params.act;
  if (params.may_act) payload.may_act = params.may_act;

  return signJWT(payload);
}

function exportRSAPublicKeyToJWK(spkiDer) {
  // Parse SPKI DER to extract modulus and exponent
  // SPKI wraps the RSA public key in an AlgorithmIdentifier sequence
  // We need to find the BIT STRING containing the RSA key
  const key = crypto.createPublicKey({ key: spkiDer, format: "der", type: "spki" });
  const jwk = key.export({ format: "jwk" });
  return { n: jwk.n, e: jwk.e };
}

// ── HTTP Server ─────────────────────────────────────────────
const server = http.createServer((req, res) => {
  const url = new URL(req.url, `http://localhost:${PORT}`);
  res.setHeader("Access-Control-Allow-Origin", "*");
  res.setHeader("Access-Control-Allow-Methods", "GET, POST, OPTIONS");
  res.setHeader("Access-Control-Allow-Headers", "Content-Type");

  if (req.method === "OPTIONS") {
    res.writeHead(204);
    res.end();
    return;
  }

  // JWKS endpoint
  if (url.pathname === "/.well-known/jwks.json" && req.method === "GET") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify(JWKS, null, 2));
    console.log(`[JWKS] Served public key (kid: ${KID})`);
    return;
  }

  // Token endpoint
  if (url.pathname === "/token") {
    if (req.method === "GET") {
      // Quick token via query params
      const params = {
        sub: url.searchParams.get("sub") || "test-agent",
        scope: url.searchParams.get("scope") || undefined,
        ttl: parseInt(url.searchParams.get("ttl") || DEFAULT_TTL, 10),
        client_id: url.searchParams.get("client_id") || undefined,
      };
      const token = mintToken(params);
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ access_token: token, token_type: "Bearer", expires_in: params.ttl }, null, 2));
      console.log(`[TOKEN] Minted for sub=${params.sub} ttl=${params.ttl}s (GET)`);
      return;
    }

    if (req.method === "POST") {
      let body = "";
      req.on("data", (chunk) => (body += chunk));
      req.on("end", () => {
        try {
          const params = JSON.parse(body || "{}");
          const token = mintToken(params);
          const ttl = params.ttl || DEFAULT_TTL;
          res.writeHead(200, { "Content-Type": "application/json" });
          res.end(JSON.stringify({ access_token: token, token_type: "Bearer", expires_in: ttl }, null, 2));
          console.log(`[TOKEN] Minted for sub=${params.sub || "anonymous"} ttl=${ttl}s (POST)`);
        } catch (err) {
          res.writeHead(400, { "Content-Type": "application/json" });
          res.end(JSON.stringify({ error: "invalid_request", error_description: err.message }));
        }
      });
      return;
    }
  }

  // Info endpoint
  if (url.pathname === "/" && req.method === "GET") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(
      JSON.stringify(
        {
          name: "recall-mcp-gateway test auth server",
          issuer: ISSUER,
          audience: AUDIENCE,
          jwks_uri: `${ISSUER}/.well-known/jwks.json`,
          token_endpoint: `${ISSUER}/token`,
          algorithms_supported: ["RS256"],
          kid: KID,
          usage: {
            get_token: `curl "${ISSUER}/token?sub=my-agent&scope=mcp:tools"`,
            post_token: `curl -X POST ${ISSUER}/token -H "Content-Type: application/json" -d '{"sub":"my-agent","scope":"mcp:tools","ttl":3600}'`,
            use_token: `curl http://localhost:8090/mcp -H "Authorization: Bearer <token>" -H "Content-Type: application/json" -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`,
          },
        },
        null,
        2
      )
    );
    return;
  }

  res.writeHead(404, { "Content-Type": "application/json" });
  res.end(JSON.stringify({ error: "not_found" }));
});

server.listen(PORT, () => {
  console.log(`\nTest Auth Server running on ${ISSUER}\n`);
  console.log("Endpoints:");
  console.log(`  GET  ${ISSUER}/.well-known/jwks.json    JWKS public key`);
  console.log(`  GET  ${ISSUER}/token?sub=agent-1        Quick token`);
  console.log(`  POST ${ISSUER}/token                    Mint token (JSON body)`);
  console.log(`  GET  ${ISSUER}/                         Server info + usage\n`);
  console.log("Gateway config:");
  console.log("  auth_server:");
  console.log(`    issuer: "${ISSUER}"`);
  console.log(`    audience: "${AUDIENCE}"`);
  console.log(`    approval_secret: "test-secret-at-least-32-chars!!"`);
  console.log("");
  console.log("⚠  Keys are ephemeral — restarting this server invalidates all existing tokens.\n");
  console.log("Quick test:");
  console.log(`  TOKEN=$(curl -s "${ISSUER}/token?sub=claude-agent" | jq -r .access_token)`);
  console.log(`  curl http://localhost:8090/mcp -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`);
  console.log("");
});
