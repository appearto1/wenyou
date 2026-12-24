import http from "node:http";
import fs from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { createHash } from "node:crypto";
import {
  discoverMagpieModels,
  inspectMagpiePackage,
  invokeMagpieProvider,
  listInstalledMagpiePackages,
  pollMagpieAuth,
  queryMagpieUsage,
  runMagpieCheckin,
  runMagpieMiddleware,
  startMagpieAuth,
  submitMagpieAuthCode,
} from "./magpie_runtime.mjs";

const PORT = Number(process.env.PLUGIN_HOST_PORT || 9090);
const HOST = process.env.PLUGIN_HOST_ADDR || "127.0.0.1";
const TOKEN = process.env.PLUGIN_HOST_TOKEN || "";
const STORAGE_DIR = path.resolve(process.env.PLUGIN_STORAGE_DIR || "./examples");
const DEV_MODE = process.env.PLUGIN_DEV_MODE === "1";

/** @type {Map<string, { mod: any, file: string, sha256: string, trust: string }>} */
const loaded = new Map();

async function loadPluginFile(pluginId, filePath, trust = "cloud_signed") {
  const abs = path.resolve(filePath);
  const raw = await fs.readFile(abs);
  const sha256 = createHash("sha256").update(raw).digest("hex");
  const url = `${pathToFileURL(abs).href}?t=${Date.now()}`;
  const mod = await import(url);
  const id = pluginId || mod.manifest?.id || path.basename(abs, path.extname(abs));
  loaded.set(id, { mod, file: abs, sha256, trust });
  return { id, sha256, trust, kind: mod.manifest?.kind || "provider" };
}

async function preloadDirectory(dir) {
  try {
    const entries = await fs.readdir(dir, { withFileTypes: true });
    for (const entry of entries) {
      if (entry.isFile() && (entry.name.endsWith(".mjs") || entry.name.endsWith(".js"))) {
        await loadPluginFile("", path.join(dir, entry.name), DEV_MODE ? "dev_unsigned" : "cloud_signed");
      }
    }
  } catch {
    // Directory may not exist yet on first boot.
  }
}

async function readBody(req) {
  const chunks = [];
  let total = 0;
  for await (const chunk of req) {
    total += chunk.length;
    if (total > 32 * 1024 * 1024) throw new Error("payload too large");
    chunks.push(chunk);
  }
  return Buffer.concat(chunks);
}

function sendJSON(res, status, obj) {
  const raw = JSON.stringify(obj);
  res.writeHead(status, { "Content-Type": "application/json", "Content-Length": Buffer.byteLength(raw) });
  res.end(raw);
}

async function pipeWebResponse(res, webResp, extraHeaders = {}) {
  const headers = { ...extraHeaders };
  webResp.headers.forEach((v, k) => {
    const kl = k.toLowerCase();
    if (kl !== "transfer-encoding" && kl !== "content-length" && kl !== "content-encoding") {
      headers[k] = v;
    }
  });
  res.writeHead(webResp.status, headers);
  if (webResp.body) {
    for await (const chunk of webResp.body) {
      res.write(chunk);
    }
  }
  res.end();
}

const server = http.createServer(async (req, res) => {
  if (TOKEN && req.headers["x-plugin-host-token"] !== TOKEN) {
    return sendJSON(res, 401, { error: "unauthorized plugin-host call" });
  }

  if (req.method === "GET" && req.url === "/health") {
    const installed = await listInstalledMagpiePackages();
    return sendJSON(res, 200, {
      status: "ok",
      runtime: "owlay-magpie-plugin-host/2.1",
      node_version: process.version,
      dev_mode: DEV_MODE,
      dev_plugins: [...loaded.entries()].map(([id, p]) => ({ id, sha256: p.sha256, trust: p.trust })),
      installed_magpie_count: installed.length,
    });
  }

  if (req.method === "GET" && req.url === "/magpie/installed") {
    const installed = await listInstalledMagpiePackages();
    return sendJSON(res, 200, { plugins: installed });
  }

  if (req.method === "POST" && req.url === "/plugins/load") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      if (!DEV_MODE && payload.trust === "dev_unsigned") {
        return sendJSON(res, 403, { error: "unsigned local plugins require developer debug mode" });
      }
      const info = await loadPluginFile(payload.plugin_id, payload.file_path, payload.trust || "cloud_signed");
      return sendJSON(res, 200, info);
    } catch (err) {
      return sendJSON(res, 400, { error: err.message });
    }
  }

  if (req.method === "POST" && req.url === "/plugins/unload") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      loaded.delete(payload.plugin_id);
      return sendJSON(res, 200, { unloaded: payload.plugin_id });
    } catch (err) {
      return sendJSON(res, 400, { error: err.message });
    }
  }

  // Real Magpie Community Middleware execution OR local dev hook
  if (req.method === "POST" && (req.url === "/invoke/hook" || req.url === "/magpie/middleware")) {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      const pkgName = payload.package || payload.plugin_package || "";
      if (pkgName && !pkgName.startsWith("magpie-builtin/")) {
        const out = await runMagpieMiddleware({
          pkgName,
          phase: payload.phase || "onRequest",
          body: payload.body,
          headers: payload.headers || {},
          options: payload.options || {},
          state: payload.state || {},
        });
        return sendJSON(res, 200, out);
      }
      const entry = loaded.get(payload.plugin_id);
      if (!entry) return sendJSON(res, 200, { modified: false, body: payload.body, state: payload.state || {} });
      const ctx = { state: payload.state || {}, phase: payload.phase };
      const fn = payload.phase === "onResponse" ? entry.mod.onResponse : entry.mod.onRequest;
      if (typeof fn !== "function") {
        return sendJSON(res, 200, { modified: false, body: payload.body, state: ctx.state });
      }
      const nextBody = await fn(payload.body, ctx);
      return sendJSON(res, 200, { modified: true, body: nextBody ?? payload.body, state: ctx.state });
    } catch (err) {
      return sendJSON(res, 500, { error: err.message });
    }
  }

  // Real Magpie Community Provider Inference (auth.loader + chat.headers + chat.params + loader.fetch + SSE)
  if (req.method === "POST" && (req.url === "/invoke/provider" || req.url === "/magpie/invoke")) {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      const meta = payload.metadata || {};
      const pkgName = String(payload.package || payload.plugin_package || meta.plugin_package || "").trim();

      if (pkgName && !pkgName.startsWith("magpie-builtin/")) {
        const rawCred =
          (payload.credentials && (payload.credentials.raw || payload.credentials.api_key)) ||
          payload.raw_credential ||
          "";
        const result = await invokeMagpieProvider({
          pkgName,
          providerId: String(payload.provider_id || meta.sub_provider || "").trim(),
          model: String(payload.model || "").trim(),
          wire: String(payload.wire || "openai_chat"),
          pathSuffix: String(payload.path || ""),
          baseURLOverride: String(payload.base_url || ""),
          rawCredential: rawCred,
          headers: payload.headers || {},
          body: payload.body,
          requestId: String(payload.request_id || ""),
          pluginOptions: payload.plugin_options || {},
        });
        const extraHeaders = {
          "X-Owlay-Magpie-Provider": result.providerId || "",
          "X-Owlay-Magpie-Resolved-URL": result.resolvedURL || "",
          "X-Owlay-Magpie-Dialect": result.targetWire || "",
          "X-Owlay-Magpie-Translated": result.translated ? "1" : "0",
        };
        if (result.refreshedAuth) {
          extraHeaders["X-Owlay-Refreshed-Auth"] = Buffer.from(
            JSON.stringify(result.refreshedAuth),
            "utf8"
          ).toString("base64");
        }
        return await pipeWebResponse(res, result.response, extraHeaders);
      }

      // Fallback for local Tier-2 developer plugins in ./examples/*.mjs
      const entry = loaded.get(payload.plugin_id);
      if (!entry || typeof entry.mod.invokeProvider !== "function") {
        return sendJSON(res, 404, {
          error: `provider plugin ${payload.plugin_id || pkgName || "unknown"} not available (missing plugin_package)`,
        });
      }
      const result = await entry.mod.invokeProvider(payload, {
        credentials: payload.credentials || {},
        fetch,
      });
      if (result && result.response instanceof Response) {
        return await pipeWebResponse(res, result.response);
      }
      return sendJSON(res, result?.status || 200, result?.body ?? result);
    } catch (err) {
      return sendJSON(res, 502, { error: err?.message || String(err) });
    }
  }

  if (req.method === "POST" && req.url === "/magpie/inspect") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      if (!payload.package) return sendJSON(res, 400, { error: "package is required" });
      const info = await inspectMagpiePackage(payload.package, Boolean(payload.force));
      return sendJSON(res, 200, info);
    } catch (err) {
      return sendJSON(res, 502, { error: err?.message || String(err) });
    }
  }

  if (req.method === "POST" && req.url === "/magpie/auth/start") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      if (!payload.package) return sendJSON(res, 400, { error: "package is required" });
      const result = await startMagpieAuth({
        pkgName: payload.package,
        providerId: payload.provider_id || "",
        methodIndex: Number(payload.method_index ?? 0),
        inputs: payload.inputs || {},
      });
      return sendJSON(res, 200, result);
    } catch (err) {
      return sendJSON(res, 502, { error: err?.message || String(err) });
    }
  }

  if (req.method === "GET" && req.url?.startsWith("/magpie/auth/poll")) {
    const u = new URL(req.url, `http://${HOST}:${PORT}`);
    const sid = u.searchParams.get("session_id") || "";
    return sendJSON(res, 200, pollMagpieAuth(sid));
  }

  if (req.method === "POST" && req.url === "/magpie/auth/submit-code") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      const result = await submitMagpieAuthCode(payload.session_id, payload.code);
      return sendJSON(res, 200, result);
    } catch (err) {
      return sendJSON(res, 400, { error: err?.message || String(err) });
    }
  }

  if (req.method === "POST" && req.url === "/magpie/usage") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      const out = await queryMagpieUsage({
        pkgName: payload.package,
        providerId: payload.provider_id || "",
        rawCredential: payload.raw_credential || "",
        pluginOptions: payload.plugin_options || {},
      });
      return sendJSON(res, 200, out);
    } catch (err) {
      return sendJSON(res, 502, { error: err?.message || String(err) });
    }
  }

  if (req.method === "POST" && req.url === "/magpie/checkin") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      const out = await runMagpieCheckin({
        pkgName: payload.package,
        providerId: payload.provider_id || "",
        rawCredential: payload.raw_credential || "",
        pluginOptions: payload.plugin_options || {},
      });
      return sendJSON(res, 200, out);
    } catch (err) {
      return sendJSON(res, 502, { error: err?.message || String(err) });
    }
  }

  if (req.method === "POST" && req.url === "/magpie/models") {
    try {
      const payload = JSON.parse((await readBody(req)).toString("utf8"));
      const out = await discoverMagpieModels({
        pkgName: payload.package,
        providerId: payload.provider_id || "",
        rawCredential: payload.raw_credential || "",
        pluginOptions: payload.plugin_options || {},
      });
      return sendJSON(res, 200, out);
    } catch (err) {
      return sendJSON(res, 502, { error: err?.message || String(err) });
    }
  }

  return sendJSON(res, 404, { error: "not found" });
});

await preloadDirectory(STORAGE_DIR);
server.listen(PORT, HOST, () => {
  console.log(`[owlay-magpie-plugin-host/2.1] listening on http://${HOST}:${PORT} (dev_mode=${DEV_MODE}, dev_loaded=${loaded.size})`);
});
