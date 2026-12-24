import fs from "node:fs/promises";
import path from "node:path";
import zlib from "node:zlib";
import { randomUUID } from "node:crypto";
import { pathToFileURL } from "node:url";

const INSTALLED_ROOT = path.resolve(process.env.MAGPIE_PLUGIN_CACHE_DIR || "./plugin-host/installed");

/** @type {Map<string, { pkgName: string, version: string, dir: string, pkgJson: any, providers: Map<string, any>, middlewareMod: any }>} */
const packageCache = new Map();

/** @type {Map<string, any>} */
const authSessions = new Map();

/** @type {Map<string, { models: Record<string, any>, updatedAt: number }>} */
const dynamicModelMetaCache = new Map();

function sanitizePkgDir(pkgName) {
  return String(pkgName || "")
    .trim()
    .replace(/^@/, "at_")
    .replace(/[^a-zA-Z0-9._-]/g, "_");
}

function record(v) {
  return v && typeof v === "object" && !Array.isArray(v) ? v : {};
}

function safeJSON(v) {
  try {
    return JSON.parse(JSON.stringify(v ?? null));
  } catch {
    return null;
  }
}

/** Extract all OpenCode 1.x / Magpie plugin functions from an ESM module. */
function pluginsOf(mod) {
  const d = mod?.default;
  if (d && typeof d === "object" && ("server" in d || "id" in d || "tui" in d)) {
    return typeof d.server === "function" ? [d.server] : [];
  }
  const out = [];
  for (const value of Object.values(mod ?? {})) {
    const fn =
      typeof value === "function"
        ? value
        : value && typeof value === "object" && typeof value.server === "function"
          ? value.server
          : null;
    if (fn && !out.includes(fn)) out.push(fn);
  }
  return out;
}

/** Pure-JS POSIX tar extractor (handles standard & PAX headers, strips leading `package/`). */
async function extractTarGz(tgzBuffer, destDir) {
  const tarBuf = zlib.gunzipSync(tgzBuffer);
  await fs.mkdir(destDir, { recursive: true });

  let offset = 0;
  let paxPath = null;
  let longName = null;

  while (offset + 512 <= tarBuf.length) {
    const header = tarBuf.subarray(offset, offset + 512);
    offset += 512;

    let allZero = true;
    for (let i = 0; i < 512; i++) {
      if (header[i] !== 0) {
        allZero = false;
        break;
      }
    }
    if (allZero) break;

    const readStr = (start, len) => {
      const slice = header.subarray(start, start + len);
      const zeroIdx = slice.indexOf(0);
      return (zeroIdx >= 0 ? slice.subarray(0, zeroIdx) : slice).toString("utf8");
    };

    const nameRaw = readStr(0, 100);
    const prefix = readStr(345, 155);
    const sizeStr = readStr(124, 12).trim();
    const size = parseInt(sizeStr || "0", 8) || 0;
    const typeFlag = String.fromCharCode(header[156] || 48);

    const dataStart = offset;
    const dataEnd = dataStart + size;
    const paddedBlocks = Math.ceil(size / 512) * 512;
    offset += paddedBlocks;

    if (typeFlag === "x" || typeFlag === "g") {
      const paxText = tarBuf.subarray(dataStart, dataEnd).toString("utf8");
      const m = paxText.match(/\d+\s+path=([^\n]+)\n/);
      if (m && typeFlag === "x") paxPath = m[1];
      continue;
    }
    if (typeFlag === "L") {
      longName = tarBuf.subarray(dataStart, dataEnd).toString("utf8").replace(/\0+$/, "");
      continue;
    }

    let fullName = paxPath || longName || (prefix ? `${prefix}/${nameRaw}` : nameRaw);
    paxPath = null;
    longName = null;

    fullName = fullName.replace(/^\.\//, "").replace(/^package\//, "");
    if (!fullName || fullName.includes("..")) continue;

    const targetPath = path.resolve(destDir, fullName);
    if (!targetPath.startsWith(path.resolve(destDir))) continue;

    if (typeFlag === "5" || fullName.endsWith("/")) {
      await fs.mkdir(targetPath, { recursive: true });
    } else if (typeFlag === "0" || typeFlag === "\0") {
      await fs.mkdir(path.dirname(targetPath), { recursive: true });
      await fs.writeFile(targetPath, tarBuf.subarray(dataStart, dataEnd));
    }
  }
}

async function fetchNpmPackageMeta(pkgName) {
  const encoded = pkgName.startsWith("@")
    ? "@" + encodeURIComponent(pkgName.slice(1)).replace(/%2F/gi, "/")
    : encodeURIComponent(pkgName);
  const registries = [
    `https://registry.npmmirror.com/${encoded}/latest`,
    `https://registry.npmjs.org/${encoded}/latest`,
  ];
  let lastErr;
  for (const url of registries) {
    try {
      const ctrl = new AbortController();
      const timer = setTimeout(() => ctrl.abort(), 14_000);
      const resp = await fetch(url, {
        headers: { "User-Agent": "owlayai-magpie-host/2.1" },
        signal: ctrl.signal,
      });
      clearTimeout(timer);
      if (!resp.ok) {
        lastErr = new Error(`${url} returned HTTP ${resp.status}`);
        continue;
      }
      const meta = await resp.json();
      if (meta?.dist?.tarball) return meta;
    } catch (err) {
      lastErr = err;
    }
  }
  throw lastErr || new Error(`failed to fetch npm metadata for ${pkgName}`);
}

async function ensureInstalled(pkgName, forceRefresh = false) {
  const safeName = sanitizePkgDir(pkgName);
  const pkgDir = path.join(INSTALLED_ROOT, safeName);
  const pkgJsonPath = path.join(pkgDir, "package.json");

  let needInstall = forceRefresh;
  if (!needInstall) {
    try {
      await fs.access(pkgJsonPath);
    } catch {
      needInstall = true;
    }
  }

  if (needInstall) {
    const meta = await fetchNpmPackageMeta(pkgName);
    const tarballURL = meta.dist.tarball;
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 30_000);
    const resp = await fetch(tarballURL, {
      headers: { "User-Agent": "owlayai-magpie-host/2.1" },
      signal: ctrl.signal,
    });
    clearTimeout(timer);
    if (!resp.ok) throw new Error(`tarball download failed: HTTP ${resp.status}`);
    const tgzBuf = Buffer.from(await resp.arrayBuffer());
    await fs.rm(pkgDir, { recursive: true, force: true }).catch(() => {});
    await extractTarGz(tgzBuf, pkgDir);
    packageCache.delete(pkgName);
  }

  const pkgJson = JSON.parse(await fs.readFile(pkgJsonPath, "utf8"));
  return { pkgDir, pkgJson };
}

function resolveV1Entry(pkgDir, pkgJson) {
  const candidates = [];
  if (typeof pkgJson.main === "string" && pkgJson.main) candidates.push(pkgJson.main);
  candidates.push("./opencode.mjs", "./index.mjs", "./dist/index.mjs", "./index.js");
  return candidates.map((rel) => path.resolve(pkgDir, rel));
}

function serializePrompts(prompts) {
  const out = [];
  for (const p of prompts ?? []) {
    if (!p?.key) continue;
    const item = {
      key: String(p.key),
      type: p.type === "select" ? "select" : p.type === "password" ? "password" : "text",
      message: String(p.message ?? p.key),
      placeholder: p.placeholder ? String(p.placeholder) : "",
      required: !p.condition && p.required !== false,
    };
    if (p.type === "select" && Array.isArray(p.options)) {
      item.options = p.options.map((o) => ({
        value: String(o.value),
        label: String(o.label ?? o.value),
        hint: o.hint ? String(o.hint) : "",
      }));
    }
    out.push(item);
  }
  return out;
}

function serializePluginOptions(options) {
  const out = [];
  for (const opt of options ?? []) {
    if (!opt?.key) continue;
    out.push({
      key: String(opt.key),
      label: String(opt.labels?.zh || opt.label || opt.key),
      label_en: String(opt.label || opt.key),
      description: String(opt.descriptions?.zh || opt.description || ""),
      description_en: String(opt.description || ""),
      default: Boolean(opt.default),
      filters_models: Boolean(opt.filtersModels),
    });
  }
  return out;
}

/**
 * Normalizes a decrypted credential string from Go Vault into the exact OpenCode v1 auth object
 * expected by `hooks.auth.loader`, `hooks.auth.usage`, `hooks.auth.checkin`, and `hooks.auth.refresh`.
 */
export function parseCredentialPayload(rawSecret) {
  const str = String(rawSecret || "").trim();
  if (!str) return { type: "api", key: "" };
  if (str.startsWith("{")) {
    try {
      const parsed = JSON.parse(str);
      if (parsed && typeof parsed === "object") {
        if (parsed.type === "success") {
          const { type: _t, provider: _p, ...rest } = parsed;
          if ("key" in rest && !("access" in rest)) return { type: "api", ...rest };
          return { type: "oauth", ...rest };
        }
        if (!parsed.type) {
          if ("access" in parsed || "refresh" in parsed || "source" in parsed) return { type: "oauth", ...parsed };
          if ("key" in parsed) return { type: "api", ...parsed };
        }
        return parsed;
      }
    } catch {
      // fall through as plain API key
    }
  }
  return { type: "api", key: str };
}

/**
 * Dual-compatible auth argument for hooks like `usage` and `checkin`:
 * - Official Magpie plugins (WorkBuddy, Qoder, ZCode) declare `async usage(getAuth)` and invoke `await getAuth()`.
 * - Some older OpenCode plugins declare `async usage(auth)` and inspect `auth.access` / `auth.type` directly.
 * Attaching auth fields directly onto the async getter satisfies BOTH conventions simultaneously!
 */
function makeDualAuthArg(authObj) {
  const fn = async () => authObj;
  return Object.assign(fn, authObj);
}

/** Build an OpenCode 1.x compliant `provider` object passed to auth.loader / provider.models / usage. */
function buildProviderObject(provEntry, extraModels = {}) {
  const conf = record(provEntry.provConf);
  const rawModels = { ...record(conf.models), ...record(extraModels) };
  const normalizedModels = {};
  for (const [k, m0] of Object.entries(rawModels)) {
    const m = record(m0);
    const existingApi = record(m.api);
    normalizedModels[k] = {
      ...m,
      id: m.id ?? k,
      providerID: provEntry.id,
      name: m.name ?? k,
      api: {
        id: existingApi.id ?? m.id ?? k,
        url: existingApi.url ?? m.provider?.api ?? conf.api ?? conf.options?.baseURL ?? provEntry.base_url ?? "",
        npm: existingApi.npm ?? m.provider?.npm ?? conf.npm ?? "@ai-sdk/openai-compatible",
      },
      headers: record(m.headers),
      options: record(m.options),
    };
  }
  return {
    id: provEntry.id,
    name: provEntry.name || provEntry.id,
    source: "config",
    env: [],
    options: record(conf.options),
    models: normalizedModels,
  };
}

/** Instantiate a per-request plugin hook bundle with isolated auth setter + Magpie option reader. */
async function instantiateProviderForRequest(pkgEntry, providerId, pluginOptions = {}) {
  let refreshedAuth = null;
  const optsMap = record(pluginOptions);

  const reqClient = {
    auth: {
      async set(arg) {
        const body = safeJSON(arg?.body);
        if (body && typeof body === "object") {
          refreshedAuth = body;
        }
        return { data: true };
      },
      async get() {
        return { data: undefined };
      },
    },
    app: {
      async log() {
        return { data: true };
      },
    },
  };

  const baseProv =
    (providerId && pkgEntry.providers.get(providerId)) || pkgEntry.providers.values().next().value;
  if (!baseProv) {
    throw new Error(`plugin ${pkgEntry.pkgName} exposes no provider hooks`);
  }

  // Magpie-native context shim so plugins calling `input.magpie?.option(key)` work identically to Magpie!
  const magpieCtx = {
    option(key, fallback) {
      if (Object.hasOwn(optsMap, key)) return optsMap[key];
      const decl = (baseProv.options || []).find((o) => o.key === key);
      if (decl && decl.default !== undefined) return decl.default;
      return fallback;
    },
    options: optsMap,
  };

  let hooks = baseProv.hooks;
  if (typeof baseProv.factory === "function") {
    try {
      hooks =
        (await baseProv.factory(
          {
            client: reqClient,
            directory: pkgEntry.dir,
            worktree: pkgEntry.dir,
            project: {},
            serverUrl: undefined,
            magpie: magpieCtx,
            $: undefined,
          },
          optsMap
        )) ?? baseProv.hooks;
    } catch {
      hooks = baseProv.hooks;
    }
  }
  return {
    prov: baseProv,
    hooks,
    getRefreshedAuth: () => refreshedAuth,
  };
}

export async function loadMagpiePackage(pkgName, forceRefresh = false) {
  if (!forceRefresh && packageCache.has(pkgName)) {
    return packageCache.get(pkgName);
  }
  const { pkgDir, pkgJson } = await ensureInstalled(pkgName, forceRefresh);

  let middlewareMod = null;
  const mwRel = pkgJson?.magpie?.middleware || pkgJson?.magpie?.hooks;
  if (typeof mwRel === "string" && mwRel) {
    const mwPath = path.resolve(pkgDir, mwRel);
    try {
      await fs.access(mwPath);
      middlewareMod = await import(`${pathToFileURL(mwPath).href}?v=${Date.now()}`);
    } catch (err) {
      console.error(`[magpie-runtime] middleware load error in ${pkgName}:`, err?.message || err);
    }
  }

  let entryPath = null;
  for (const cand of resolveV1Entry(pkgDir, pkgJson)) {
    try {
      await fs.access(cand);
      entryPath = cand;
      break;
    } catch {
      // try next
    }
  }

  const providers = new Map();
  if (entryPath) {
    const mod = await import(`${pathToFileURL(entryPath).href}?v=${Date.now()}`);
    const fns = pluginsOf(mod);
    const noopClient = {
      auth: {
        async set() {
          return { data: true };
        },
        async get() {
          return { data: undefined };
        },
      },
      app: {
        async log() {
          return { data: true };
        },
      },
    };
    const defaultMagpieCtx = {
      option(_k, fb) {
        return fb;
      },
      options: {},
    };

    for (const fn of fns) {
      try {
        const hooks =
          (await fn(
            {
              client: noopClient,
              directory: pkgDir,
              worktree: pkgDir,
              project: {},
              serverUrl: undefined,
              magpie: defaultMagpieCtx,
              $: undefined,
            },
            {}
          )) ?? {};
        const cfg = { provider: {} };
        try {
          await hooks.config?.(cfg);
        } catch {
          // some plugins populate models lazily
        }
        const auth = hooks.auth;
        const authID = auth?.provider ? String(auth.provider) : Object.keys(record(cfg.provider))[0];
        if (!authID) continue;

        const provConf = record(record(cfg.provider)[authID]);
        const baseURL = String(provConf.options?.baseURL ?? provConf.api ?? "");
        const modelKeys = Object.keys(record(provConf.models));
        const methods = Array.isArray(auth?.methods)
          ? auth.methods.filter(Boolean).map((m, idx) => ({
              index: idx,
              type: String(m.type || "oauth"),
              label: String(m.label || `${authID} 登录`),
              prompts: serializePrompts(m.prompts),
              hasAuthorize: typeof m.authorize === "function",
              placeholder: m.placeholder ? String(m.placeholder) : "",
              raw: m,
            }))
          : [];
        const options = serializePluginOptions(auth?.options);

        providers.set(authID, {
          id: authID,
          name: String(provConf.name || authID),
          base_url: baseURL,
          models: modelKeys,
          factory: fn,
          hooks,
          provConf,
          methods,
          options,
          capabilities: {
            loader: typeof auth?.loader === "function",
            usage: typeof auth?.usage === "function" || typeof hooks.usage === "function",
            checkin: typeof auth?.checkin === "function" || typeof hooks.checkin === "function",
            refresh: typeof auth?.refresh === "function",
            chat_headers: typeof hooks["chat.headers"] === "function",
            chat_params: typeof hooks["chat.params"] === "function",
            dynamic_models: typeof hooks.provider?.models === "function",
            local_import: typeof auth?.import === "function",
          },
        });
      } catch (err) {
        console.error(`[magpie-runtime] plugin init error in ${pkgName}:`, err?.message || err);
      }
    }
  }

  if (providers.size === 0 && !middlewareMod) {
    throw new Error(`no Magpie provider or middleware exports found in ${pkgName}`);
  }

  const loadedEntry = {
    pkgName,
    version: String(pkgJson.version || "latest"),
    dir: pkgDir,
    pkgJson,
    providers,
    middlewareMod,
  };
  packageCache.set(pkgName, loadedEntry);
  return loadedEntry;
}

export async function inspectMagpiePackage(pkgName, forceRefresh = false) {
  const loaded = await loadMagpiePackage(pkgName, forceRefresh);
  const providersList = [];
  for (const p of loaded.providers.values()) {
    providersList.push({
      id: p.id,
      name: p.name,
      base_url: p.base_url,
      models: p.models,
      capabilities: p.capabilities,
      options: p.options || [],
      methods: p.methods.map((m) => ({
        index: m.index,
        type: m.type,
        label: m.label,
        placeholder: m.placeholder || "",
        prompts: m.prompts,
        has_authorize: m.hasAuthorize,
      })),
    });
  }
  return {
    package: loaded.pkgName,
    version: loaded.version,
    has_middleware: Boolean(loaded.middlewareMod),
    providers: providersList,
  };
}

/** List every real Magpie npm package currently installed in plugin-host/installed. */
export async function listInstalledMagpiePackages() {
  const results = [];
  try {
    const entries = await fs.readdir(INSTALLED_ROOT, { withFileTypes: true });
    for (const ent of entries) {
      if (!ent.isDirectory()) continue;
      const pkgJsonPath = path.join(INSTALLED_ROOT, ent.name, "package.json");
      try {
        const pj = JSON.parse(await fs.readFile(pkgJsonPath, "utf8"));
        const pkgName = String(pj.name || ent.name);
        const cached = packageCache.get(pkgName);
        const provSummaries = [];
        if (cached) {
          for (const p of cached.providers.values()) {
            provSummaries.push({
              id: p.id,
              name: p.name,
              models_count: p.models.length,
              capabilities: p.capabilities,
            });
          }
        }
        results.push({
          package: pkgName,
          version: String(pj.version || "unknown"),
          dir: path.join(INSTALLED_ROOT, ent.name),
          kind: pj.magpie?.middleware || pj.magpie?.hooks ? "middleware" : pj.magpie?.privacyRules ? "privacy" : "provider",
          loaded: Boolean(cached),
          has_middleware: Boolean(pj.magpie?.middleware || pj.magpie?.hooks),
          providers: provSummaries,
        });
      } catch {
        // skip incomplete dirs
      }
    }
  } catch {
    // installed root not yet created
  }
  return results;
}

function normalizeCredential(res) {
  if (!res || res.type !== "success") {
    throw new Error(res?.error || res?.message || "插件授权失败或被取消");
  }
  const clean = safeJSON(res) || {};
  const token = String(clean.access || clean.key || clean.refresh || "");
  const refresh = String(clean.refresh || "");
  const expires = Number(clean.expires || 0);
  const identity = String(
    clean.email ||
      clean.name ||
      clean.user ||
      clean.nickname ||
      clean.phone ||
      clean.account ||
      clean.metadata?.email ||
      clean.metadata?.name ||
      clean.metadata?.userName ||
      clean.metadata?.uid ||
      ""
  );
  return {
    type: "key" in clean && !("access" in clean) ? "api" : "oauth",
    access: token,
    refresh,
    expires,
    identity,
    raw: clean,
  };
}

async function discoverModelsAfterAuth(pkgName, providerEntry, cred) {
  const baseModels = Array.isArray(providerEntry.models) ? [...providerEntry.models] : [];
  try {
    if (typeof providerEntry.hooks?.provider?.models === "function") {
      const authObj =
        cred.type === "api"
          ? { type: "api", key: cred.access, ...cred.raw }
          : { type: "oauth", access: cred.access, refresh: cred.refresh, expires: cred.expires, ...cred.raw };
      const providerArg = buildProviderObject(providerEntry);
      const got = await providerEntry.hooks.provider.models(providerArg, { auth: authObj });
      if (got && typeof got === "object") {
        const keys = Object.keys(got);
        if (keys.length > 0) {
          dynamicModelMetaCache.set(`${pkgName}::${providerEntry.id}`, {
            models: safeJSON(got) || {},
            updatedAt: Date.now(),
          });
          return keys;
        }
      }
    }
  } catch {
    // Fallback to static config models
  }
  return baseModels;
}

export async function startMagpieAuth({ pkgName, providerId, methodIndex = 0, inputs = {} }) {
  const loaded = await loadMagpiePackage(pkgName, false);
  let prov = providerId ? loaded.providers.get(providerId) : null;
  if (!prov) {
    prov = loaded.providers.values().next().value;
  }
  if (!prov) {
    throw new Error(`plugin ${pkgName} exposes no auth providers`);
  }
  const method = prov.methods[Number(methodIndex)] || prov.methods[0];
  if (!method) {
    throw new Error(`provider ${prov.id} has no login methods`);
  }

  const sessionId = `mp_${randomUUID().replace(/-/g, "").slice(0, 14)}`;
  const strInputs = Object.fromEntries(
    Object.entries(record(inputs)).map(([k, v]) => [k, v == null ? "" : String(v)])
  );

  if (method.type === "api" && !method.hasAuthorize) {
    const keyVal = strInputs.api_key || strInputs.key || Object.values(strInputs)[0] || "";
    if (!keyVal) {
      throw new Error("请填写 API Key 后提交");
    }
    const cred = normalizeCredential({ type: "success", key: keyVal });
    const models = await discoverModelsAfterAuth(pkgName, prov, cred);
    return {
      session_id: sessionId,
      package: pkgName,
      provider_id: prov.id,
      provider_name: prov.name,
      base_url: prov.base_url,
      mode: "instant",
      status: "success",
      url: "",
      instructions: "",
      credential: cred,
      models,
    };
  }

  const authResult = await method.raw.authorize(strInputs);

  if (method.type === "api" || authResult?.type === "success") {
    const cred = normalizeCredential(authResult);
    const models = await discoverModelsAfterAuth(pkgName, prov, cred);
    return {
      session_id: sessionId,
      package: pkgName,
      provider_id: prov.id,
      provider_name: prov.name,
      base_url: prov.base_url,
      mode: "instant",
      status: "success",
      url: "",
      instructions: "",
      credential: cred,
      models,
    };
  }

  const mode = authResult?.method === "code" ? "code" : "auto";
  const url = String(authResult?.url || "");
  const instructions = String(authResult?.instructions || "");

  const session = {
    session_id: sessionId,
    package: pkgName,
    provider_id: prov.id,
    provider_name: prov.name,
    base_url: prov.base_url,
    mode,
    status: "pending",
    url,
    instructions,
    error: "",
    credential: null,
    models: prov.models,
    callbackFn: typeof authResult?.callback === "function" ? authResult.callback : null,
    prov,
    created_at: Date.now(),
  };
  authSessions.set(sessionId, session);

  const pruneTimer = setTimeout(() => authSessions.delete(sessionId), 15 * 60 * 1000);
  pruneTimer.unref?.();

  if (mode === "auto" && session.callbackFn) {
    void (async () => {
      try {
        const res = await session.callbackFn();
        const cred = normalizeCredential(res);
        const models = await discoverModelsAfterAuth(pkgName, prov, cred);
        session.credential = cred;
        session.models = models;
        session.status = "success";
      } catch (err) {
        session.error = err?.message || String(err);
        session.status = "failed";
      }
    })();
  }

  return {
    session_id: session.session_id,
    package: session.package,
    provider_id: session.provider_id,
    provider_name: session.provider_name,
    base_url: session.base_url,
    mode: session.mode,
    status: session.status,
    url: session.url,
    instructions: session.instructions,
  };
}

export function pollMagpieAuth(sessionId) {
  const sess = authSessions.get(sessionId);
  if (!sess) {
    return { found: false, status: "expired", error: "授权会话不存在或已超时" };
  }
  return {
    found: true,
    session_id: sess.session_id,
    package: sess.package,
    provider_id: sess.provider_id,
    provider_name: sess.provider_name,
    base_url: sess.base_url,
    mode: sess.mode,
    status: sess.status,
    url: sess.url,
    instructions: sess.instructions,
    error: sess.error,
    credential: sess.credential,
    models: sess.models,
  };
}

export async function submitMagpieAuthCode(sessionId, code) {
  const sess = authSessions.get(sessionId);
  if (!sess) {
    throw new Error("授权会话不存在或已过期，请重新发起登录");
  }
  if (sess.status === "success" && sess.credential) {
    return pollMagpieAuth(sessionId);
  }
  if (!sess.callbackFn) {
    throw new Error("当前授权会话不支持手动提交回调码");
  }
  try {
    const res = await sess.callbackFn(String(code || "").trim());
    const cred = normalizeCredential(res);
    const models = await discoverModelsAfterAuth(sess.package, sess.prov, cred);
    sess.credential = cred;
    sess.models = models;
    sess.status = "success";
    return pollMagpieAuth(sessionId);
  } catch (err) {
    sess.error = err?.message || String(err);
    sess.status = "failed";
    throw err;
  }
}

// ============================================================================
// Universal Protocol Dialect Resolver, Request Translator & SSE Aggregator
// Makes EVERY real Magpie community plugin (WorkBuddy, Qoder, ZCode, Trae,
// OpenCode Zen Free, Codex, etc.) seamlessly handle:
//  1) Stream-only upstreams (WorkBuddy code 11101, Qoder, Trae) -> ALWAYS sends
//     `stream: true` upstream and transparently aggregates SSE to JSON when the
//     caller requested `stream: false`!
//  2) Per-model native dialects (e.g. WorkBuddy Claude on `/v1/messages` vs
//     DeepSeek/GLM on `/v2/chat/completions`, or Zen Free on `/responses` vs
//     `/chat/completions` vs `/messages`) -> auto-translates OpenAI <-> Anthropic
//     <-> Responses requests AND streaming/non-streaming responses!
// ============================================================================

function normalizeWire(w) {
  const s = String(w || "openai_chat").toLowerCase();
  if (s === "anthropic" || s === "anthropic_messages") return "anthropic_messages";
  if (s === "responses" || s === "openai_responses") return "openai_responses";
  return "openai_chat";
}

function detectModelTargetDialect(modelMeta, prov, model, fallbackWire) {
  const npm = String(modelMeta?.api?.npm || "").toLowerCase();
  if (npm.includes("anthropic")) return "anthropic_messages";
  if (npm === "@ai-sdk/openai") return "openai_responses";
  if (npm.includes("openai-compatible") || npm.includes("chat")) return "openai_chat";
  // WorkBuddy China serves Claude models natively on Anthropic `/v1/messages`
  if (prov?.id === "workbuddy" && /^claude-/i.test(String(model || ""))) {
    return "anthropic_messages";
  }
  return normalizeWire(fallbackWire);
}

function extractTextFromContent(content) {
  if (typeof content === "string") return content;
  if (Array.isArray(content)) {
    return content
      .map((part) => {
        if (typeof part === "string") return part;
        if (part?.type === "text" || part?.type === "input_text" || part?.type === "output_text") {
          return String(part.text || "");
        }
        return "";
      })
      .filter(Boolean)
      .join("\n");
  }
  return "";
}

function translateRequestBody(parsed, fromWire, toWire, model) {
  const src = record(parsed);
  if (fromWire === toWire) {
    return { ...src, model: src.model || model };
  }

  // OpenAI Chat -> Anthropic Messages
  if (fromWire === "openai_chat" && toWire === "anthropic_messages") {
    const msgs = Array.isArray(src.messages) ? src.messages : [];
    const sysParts = [];
    const outMsgs = [];
    for (const m of msgs) {
      if (!m || typeof m !== "object") continue;
      if (m.role === "system" || m.role === "developer") {
        const txt = extractTextFromContent(m.content);
        if (txt) sysParts.push(txt);
      } else {
        const role = m.role === "assistant" ? "assistant" : "user";
        const content =
          typeof m.content === "string"
            ? m.content
            : Array.isArray(m.content)
              ? m.content.map((p) => (p?.type === "text" ? { type: "text", text: String(p.text || "") } : p))
              : String(m.content ?? "");
        outMsgs.push({ role, content });
      }
    }
    if (outMsgs.length === 0) {
      outMsgs.push({ role: "user", content: "Hello" });
    }
    const anth = {
      model: src.model || model,
      max_tokens: Number(src.max_tokens || src.max_completion_tokens || 4096),
      messages: outMsgs,
      stream: true,
    };
    if (sysParts.length > 0) anth.system = sysParts.join("\n\n");
    if (src.temperature !== undefined) anth.temperature = src.temperature;
    if (src.top_p !== undefined) anth.top_p = src.top_p;
    if (Array.isArray(src.tools) && src.tools.length > 0) {
      anth.tools = src.tools
        .map((t) => {
          const fn = t?.function || t;
          if (!fn?.name) return null;
          return {
            name: fn.name,
            description: fn.description || "",
            input_schema: fn.parameters || { type: "object", properties: {} },
          };
        })
        .filter(Boolean);
    }
    return anth;
  }

  // OpenAI Chat -> OpenAI Responses
  if (fromWire === "openai_chat" && toWire === "openai_responses") {
    const msgs = Array.isArray(src.messages) ? src.messages : [];
    const sysParts = [];
    const input = [];
    for (const m of msgs) {
      if (!m || typeof m !== "object") continue;
      const txt = extractTextFromContent(m.content);
      if (m.role === "system" || m.role === "developer") {
        if (txt) sysParts.push(txt);
      } else {
        input.push({
          role: m.role === "assistant" ? "assistant" : "user",
          content: [{ type: m.role === "assistant" ? "output_text" : "input_text", text: txt }],
        });
      }
    }
    const respBody = {
      model: src.model || model,
      input: input.length ? input : [{ role: "user", content: [{ type: "input_text", text: "Hello" }] }],
      stream: true,
    };
    if (sysParts.length > 0) respBody.instructions = sysParts.join("\n\n");
    if (src.max_tokens || src.max_completion_tokens) {
      respBody.max_output_tokens = Number(src.max_tokens || src.max_completion_tokens);
    }
    if (src.temperature !== undefined) respBody.temperature = src.temperature;
    return respBody;
  }

  // Anthropic Messages -> OpenAI Chat
  if (fromWire === "anthropic_messages" && toWire === "openai_chat") {
    const messages = [];
    if (src.system) {
      const sysTxt = extractTextFromContent(src.system);
      if (sysTxt) messages.push({ role: "system", content: sysTxt });
    }
    for (const m of Array.isArray(src.messages) ? src.messages : []) {
      if (!m || typeof m !== "object") continue;
      messages.push({
        role: m.role === "assistant" ? "assistant" : "user",
        content: extractTextFromContent(m.content),
      });
    }
    const oai = {
      model: src.model || model,
      messages,
      stream: true,
    };
    if (src.max_tokens) oai.max_tokens = src.max_tokens;
    if (src.temperature !== undefined) oai.temperature = src.temperature;
    if (src.top_p !== undefined) oai.top_p = src.top_p;
    return oai;
  }

  return { ...src, model: src.model || model };
}

/** Parse any SSE text stream (OpenAI Chat, Anthropic Messages, or OpenAI Responses) into structured fields. */
async function readAndParseSSE(webResp, sourceWire, fallbackModel) {
  const rawText = await webResp.text();
  const trimmed = rawText.trim();

  // If upstream actually returned plain JSON instead of SSE despite stream:true, normalize it gracefully
  if (trimmed.startsWith("{") && !trimmed.startsWith("data:")) {
    try {
      const obj = JSON.parse(trimmed);
      return { alreadyJSON: obj, rawText };
    } catch {
      // fall through to line parser
    }
  }

  let id = `chatcmpl-${randomUUID().replace(/-/g, "").slice(0, 16)}`;
  let model = fallbackModel;
  let content = "";
  let reasoning = "";
  let finishReason = "stop";
  const toolCalls = new Map();
  let promptTokens = 0;
  let completionTokens = 0;
  let cacheReadTokens = 0;
  let lastError = null;

  const lines = rawText.split(/\r?\n/);
  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line || line.startsWith(":") || line.startsWith("event:")) continue;
    if (!line.startsWith("data:")) continue;
    const dataStr = line.slice(5).trim();
    if (!dataStr || dataStr === "[DONE]") continue;

    let ev;
    try {
      ev = JSON.parse(dataStr);
    } catch {
      continue;
    }

    if (ev.error) {
      lastError = ev.error;
      continue;
    }

    // 1. OpenAI Chat Completions chunk
    if (Array.isArray(ev.choices)) {
      if (ev.id) id = ev.id;
      if (ev.model) model = ev.model;
      const c0 = ev.choices[0];
      if (c0) {
        const delta = c0.delta || c0.message || {};
        if (typeof delta.content === "string") content += delta.content;
        if (typeof delta.reasoning_content === "string") reasoning += delta.reasoning_content;
        else if (typeof delta.reasoning === "string") reasoning += delta.reasoning;
        if (Array.isArray(delta.tool_calls)) {
          for (const tc of delta.tool_calls) {
            const idx = Number(tc.index ?? 0);
            const cur = toolCalls.get(idx) || {
              id: tc.id || `call_${idx}`,
              type: "function",
              function: { name: "", arguments: "" },
            };
            if (tc.id) cur.id = tc.id;
            if (tc.function?.name) cur.function.name += tc.function.name;
            if (tc.function?.arguments) cur.function.arguments += tc.function.arguments;
            toolCalls.set(idx, cur);
          }
        }
        if (c0.finish_reason) finishReason = c0.finish_reason;
      }
      if (ev.usage) {
        promptTokens = Number(ev.usage.prompt_tokens || promptTokens);
        completionTokens = Number(ev.usage.completion_tokens || completionTokens);
        cacheReadTokens = Number(ev.usage.prompt_tokens_details?.cached_tokens || cacheReadTokens);
      }
      continue;
    }

    // 2. Anthropic Messages SSE event
    if (ev.type === "message_start" && ev.message) {
      if (ev.message.id) id = ev.message.id;
      if (ev.message.model) model = ev.message.model;
      if (ev.message.usage) {
        promptTokens = Number(ev.message.usage.input_tokens || promptTokens);
        cacheReadTokens = Number(ev.message.usage.cache_read_input_tokens || cacheReadTokens);
      }
      continue;
    }
    if (ev.type === "content_block_start" && ev.content_block?.type === "tool_use") {
      const idx = Number(ev.index ?? toolCalls.size);
      toolCalls.set(idx, {
        id: ev.content_block.id || `call_${idx}`,
        type: "function",
        function: { name: ev.content_block.name || "", arguments: "" },
      });
      continue;
    }
    if (ev.type === "content_block_delta" && ev.delta) {
      if (ev.delta.type === "text_delta" && typeof ev.delta.text === "string") {
        content += ev.delta.text;
      } else if (ev.delta.type === "thinking_delta" && typeof ev.delta.thinking === "string") {
        reasoning += ev.delta.thinking;
      } else if (ev.delta.type === "input_json_delta" && typeof ev.delta.partial_json === "string") {
        const idx = Number(ev.index ?? 0);
        const cur = toolCalls.get(idx);
        if (cur) cur.function.arguments += ev.delta.partial_json;
      }
      continue;
    }
    if (ev.type === "message_delta") {
      if (ev.delta?.stop_reason) {
        finishReason = ev.delta.stop_reason === "end_turn" ? "stop" : ev.delta.stop_reason;
      }
      if (ev.usage?.output_tokens) {
        completionTokens = Number(ev.usage.output_tokens);
      }
      continue;
    }

    // 3. OpenAI Responses SSE event
    if (ev.type === "response.output_text.delta" && typeof ev.delta === "string") {
      content += ev.delta;
      continue;
    }
    if (ev.type === "response.reasoning_summary_text.delta" && typeof ev.delta === "string") {
      reasoning += ev.delta;
      continue;
    }
    if (ev.type === "response.completed" && ev.response) {
      if (ev.response.id) id = ev.response.id;
      if (ev.response.model) model = ev.response.model;
      if (ev.response.usage) {
        promptTokens = Number(ev.response.usage.input_tokens || promptTokens);
        completionTokens = Number(ev.response.usage.output_tokens || completionTokens);
      }
      if (!content && Array.isArray(ev.response.output)) {
        for (const item of ev.response.output) {
          for (const part of item?.content || []) {
            if (part?.type === "output_text" && part.text) content += part.text;
          }
        }
      }
    }
  }

  return {
    alreadyJSON: null,
    rawText,
    id,
    model,
    content,
    reasoning,
    finishReason,
    toolCalls: [...toolCalls.values()],
    usage: {
      prompt_tokens: promptTokens,
      completion_tokens: completionTokens,
      total_tokens: promptTokens + completionTokens,
      cache_read_tokens: cacheReadTokens,
    },
    lastError,
  };
}

function buildAggregatedJSONResponse(parsed, targetCallerWire, originalStatus = 200) {
  if (parsed.alreadyJSON) {
    return new Response(JSON.stringify(parsed.alreadyJSON), {
      status: originalStatus,
      headers: { "Content-Type": "application/json; charset=utf-8" },
    });
  }
  if (parsed.lastError && !parsed.content && !parsed.reasoning && parsed.toolCalls.length === 0) {
    return new Response(JSON.stringify({ error: parsed.lastError }), {
      status: originalStatus >= 400 ? originalStatus : 502,
      headers: { "Content-Type": "application/json; charset=utf-8" },
    });
  }

  if (targetCallerWire === "anthropic_messages") {
    const blocks = [];
    if (parsed.reasoning) blocks.push({ type: "thinking", thinking: parsed.reasoning });
    if (parsed.content) blocks.push({ type: "text", text: parsed.content });
    for (const tc of parsed.toolCalls) {
      let inputObj = {};
      try {
        inputObj = JSON.parse(tc.function.arguments || "{}");
      } catch {}
      blocks.push({ type: "tool_use", id: tc.id, name: tc.function.name, input: inputObj });
    }
    const anthBody = {
      id: parsed.id,
      type: "message",
      role: "assistant",
      model: parsed.model,
      content: blocks,
      stop_reason: parsed.finishReason === "stop" ? "end_turn" : parsed.finishReason,
      usage: {
        input_tokens: parsed.usage.prompt_tokens,
        output_tokens: parsed.usage.completion_tokens,
        cache_read_input_tokens: parsed.usage.cache_read_tokens,
      },
    };
    return new Response(JSON.stringify(anthBody), {
      status: 200,
      headers: { "Content-Type": "application/json; charset=utf-8" },
    });
  }

  // Standard OpenAI ChatCompletion JSON
  const message = { role: "assistant", content: parsed.content };
  if (parsed.reasoning) message.reasoning_content = parsed.reasoning;
  if (parsed.toolCalls.length > 0) message.tool_calls = parsed.toolCalls;
  const oaiBody = {
    id: parsed.id,
    object: "chat.completion",
    created: Math.floor(Date.now() / 1000),
    model: parsed.model,
    choices: [
      {
        index: 0,
        message,
        finish_reason: parsed.finishReason || "stop",
      },
    ],
    usage: {
      prompt_tokens: parsed.usage.prompt_tokens,
      completion_tokens: parsed.usage.completion_tokens,
      total_tokens: parsed.usage.total_tokens,
    },
  };
  return new Response(JSON.stringify(oaiBody), {
    status: 200,
    headers: { "Content-Type": "application/json; charset=utf-8" },
  });
}

/**
 * Live zero-buffering SSE translator: converts Anthropic Messages SSE or OpenAI Responses SSE
 * into standard OpenAI Chat Completions SSE chunks in real time!
 */
function transformSSEStreamToOpenAI(webResp, model) {
  const encoder = new TextEncoder();
  const decoder = new TextDecoder();
  const cmplId = `chatcmpl-${randomUUID().replace(/-/g, "").slice(0, 14)}`;
  const created = Math.floor(Date.now() / 1000);

  const stream = new ReadableStream({
    async start(controller) {
      let buffer = "";
      let sentDone = false;
      const emitChunk = (delta, finishReason = null, usage = undefined) => {
        const chunk = {
          id: cmplId,
          object: "chat.completion.chunk",
          created,
          model,
          choices: [{ index: 0, delta, finish_reason: finishReason }],
        };
        if (usage) chunk.usage = usage;
        controller.enqueue(encoder.encode(`data: ${JSON.stringify(chunk)}\n\n`));
      };

      const processLine = (rawLine) => {
        const line = rawLine.trim();
        if (!line.startsWith("data:")) return;
        const payload = line.slice(5).trim();
        if (!payload || payload === "[DONE]") {
          if (!sentDone) {
            sentDone = true;
            controller.enqueue(encoder.encode("data: [DONE]\n\n"));
          }
          return;
        }
        let ev;
        try {
          ev = JSON.parse(payload);
        } catch {
          return;
        }
        // Already OpenAI Chat chunk
        if (Array.isArray(ev.choices)) {
          controller.enqueue(encoder.encode(`data: ${JSON.stringify(ev)}\n\n`));
          return;
        }
        // Anthropic Messages SSE
        if (ev.type === "content_block_delta" && ev.delta) {
          if (ev.delta.type === "text_delta" && ev.delta.text) {
            emitChunk({ content: ev.delta.text });
          } else if (ev.delta.type === "thinking_delta" && ev.delta.thinking) {
            emitChunk({ reasoning_content: ev.delta.thinking });
          }
          return;
        }
        if (ev.type === "message_delta") {
          const fin = ev.delta?.stop_reason === "end_turn" ? "stop" : ev.delta?.stop_reason || "stop";
          const usage = ev.usage
            ? {
                prompt_tokens: Number(ev.usage.input_tokens || 0),
                completion_tokens: Number(ev.usage.output_tokens || 0),
                total_tokens: Number(ev.usage.input_tokens || 0) + Number(ev.usage.output_tokens || 0),
              }
            : undefined;
          emitChunk({}, fin, usage);
          return;
        }
        if (ev.type === "message_stop" && !sentDone) {
          sentDone = true;
          controller.enqueue(encoder.encode("data: [DONE]\n\n"));
          return;
        }
        // OpenAI Responses SSE
        if (ev.type === "response.output_text.delta" && typeof ev.delta === "string") {
          emitChunk({ content: ev.delta });
          return;
        }
        if (ev.type === "response.reasoning_summary_text.delta" && typeof ev.delta === "string") {
          emitChunk({ reasoning_content: ev.delta });
          return;
        }
        if (ev.type === "response.completed") {
          const u = ev.response?.usage
            ? {
                prompt_tokens: Number(ev.response.usage.input_tokens || 0),
                completion_tokens: Number(ev.response.usage.output_tokens || 0),
                total_tokens: Number(ev.response.usage.input_tokens || 0) + Number(ev.response.usage.output_tokens || 0),
              }
            : undefined;
          emitChunk({}, "stop", u);
          if (!sentDone) {
            sentDone = true;
            controller.enqueue(encoder.encode("data: [DONE]\n\n"));
          }
        }
      };

      try {
        if (webResp.body) {
          for await (const rawChunk of webResp.body) {
            buffer += decoder.decode(rawChunk, { stream: true });
            const parts = buffer.split(/\r?\n/);
            buffer = parts.pop() || "";
            for (const line of parts) processLine(line);
          }
        }
        if (buffer.trim()) processLine(buffer);
        if (!sentDone) {
          controller.enqueue(encoder.encode("data: [DONE]\n\n"));
        }
      } catch (err) {
        const errEv = { error: { message: err?.message || String(err) } };
        controller.enqueue(encoder.encode(`data: ${JSON.stringify(errEv)}\n\n`));
      } finally {
        controller.close();
      }
    },
  });

  return new Response(stream, {
    status: webResp.status,
    headers: {
      "Content-Type": "text/event-stream; charset=utf-8",
      "Cache-Control": "no-cache",
      Connection: "keep-alive",
    },
  });
}

/**
 * REAL MAGPIE PROVIDER INFERENCE EXECUTION v2.1!
 * - Runs `auth.refresh`, `auth.loader(getAuth, provider)`, `chat.headers`, `chat.params`, `loader.fetch()`
 * - ALWAYS sends `stream: true` upstream to satisfy stream-only plugins (WorkBuddy 11101, Qoder, Trae, Codex)
 * - Auto-resolves per-model `api.url` & `api.npm` (including dynamic models!) and translates wire dialects
 * - Streams SSE directly when caller asks for `stream: true`, or aggregates SSE -> JSON cleanly when `stream: false`
 */
export async function invokeMagpieProvider({
  pkgName,
  providerId,
  model,
  wire = "openai_chat",
  pathSuffix = "",
  baseURLOverride = "",
  rawCredential = "",
  headers: incomingHeaders = {},
  body,
  requestId = "",
  pluginOptions = {},
}) {
  const pkgEntry = await loadMagpiePackage(pkgName, false);

  let chosenSubId = providerId;
  if (!chosenSubId && model) {
    for (const [id, p] of pkgEntry.providers) {
      if (p.models.includes(model)) {
        chosenSubId = id;
        break;
      }
    }
  }
  const { prov, hooks, getRefreshedAuth } = await instantiateProviderForRequest(
    pkgEntry,
    chosenSubId,
    pluginOptions
  );

  let authObj = parseCredentialPayload(rawCredential);
  let refreshedAuth = null;

  // Proactive OAuth token refresh if near expiry and plugin provides `auth.refresh`
  const leadMs = Number(hooks?.auth?.refreshLead || 5 * 60 * 1000);
  const expMs =
    authObj.expires && Number(authObj.expires) > 0
      ? Number(authObj.expires) < 10_000_000_000
        ? Number(authObj.expires) * 1000
        : Number(authObj.expires)
      : 0;
  if (
    authObj.type === "oauth" &&
    expMs > 0 &&
    Date.now() + leadMs >= expMs &&
    typeof hooks?.auth?.refresh === "function"
  ) {
    try {
      const renewed = await hooks.auth.refresh(authObj);
      if (renewed && typeof renewed === "object") {
        authObj = { ...authObj, ...renewed };
        refreshedAuth = authObj;
      }
    } catch (err) {
      console.error(`[magpie-runtime] proactive refresh failed for ${pkgName}/${prov.id}:`, err?.message || err);
    }
  }

  // Merge any cached dynamic model metadata (or discover lazily if model isn't in static config!)
  const cacheKey = `${pkgName}::${prov.id}`;
  let cachedDyn = dynamicModelMetaCache.get(cacheKey);
  let providerObj = buildProviderObject(prov, cachedDyn?.models);
  if (
    model &&
    !providerObj.models[model] &&
    typeof hooks?.provider?.models === "function" &&
    (!cachedDyn || Date.now() - cachedDyn.updatedAt > 60_000)
  ) {
    try {
      const got = await hooks.provider.models(providerObj, { auth: authObj });
      if (got && typeof got === "object" && Object.keys(got).length > 0) {
        cachedDyn = { models: safeJSON(got) || {}, updatedAt: Date.now() };
        dynamicModelMetaCache.set(cacheKey, cachedDyn);
        providerObj = buildProviderObject(prov, cachedDyn.models);
      }
    } catch {
      // keep static catalog
    }
  }

  const getAuth = async () => authObj;

  // 1. Run real plugin `auth.loader(getAuth, provider)`
  let loaderOpts = {};
  if (typeof hooks?.auth?.loader === "function") {
    loaderOpts = record(await hooks.auth.loader(getAuth, providerObj));
  }

  // 2. Resolve model-specific endpoint URL & native SDK dialect
  const modelMeta = record(providerObj.models[model]);
  const callerWire = normalizeWire(wire);
  const targetWire = detectModelTargetDialect(modelMeta, prov, model, callerWire);

  let base = String(
    loaderOpts.baseURL || modelMeta.api?.url || baseURLOverride || prov.base_url || ""
  ).replace(/\/+$/, "");

  // WorkBuddy China special case: Claude models MUST hit `<endpoint>/v1/messages`, NOT `<endpoint>/v2/messages`!
  if (prov.id === "workbuddy" && targetWire === "anthropic_messages" && base.endsWith("/v2")) {
    base = base.slice(0, -3) + "/v1";
  }
  if (!base) {
    throw new Error(`plugin ${pkgName}/${prov.id} did not resolve a baseURL`);
  }

  let endpointSuffix = "";
  if (targetWire === "anthropic_messages") {
    endpointSuffix = base.endsWith("/v1") ? "/messages" : "/v1/messages";
  } else if (targetWire === "openai_responses") {
    endpointSuffix = "/responses";
  } else if (pathSuffix && callerWire === targetWire) {
    endpointSuffix = pathSuffix;
    if (/\/v\d+$/.test(base) && endpointSuffix.startsWith("/v1/")) {
      endpointSuffix = endpointSuffix.slice(3);
    }
  } else {
    endpointSuffix = "/chat/completions";
  }
  const targetURL = `${base}${endpointSuffix.startsWith("/") ? endpointSuffix : "/" + endpointSuffix}`;

  // 3. Parse caller body, translate dialect if needed, and ALWAYS enforce `stream: true` upstream!
  let parsedBody;
  try {
    parsedBody = typeof body === "string" ? JSON.parse(body) : safeJSON(body) || {};
  } catch {
    parsedBody = {};
  }
  const callerWantsStream = parsedBody?.stream === true;
  let upstreamBodyObj = translateRequestBody(parsedBody, callerWire, targetWire, model);
  // Universal Magpie invariant: upstream providers (WorkBuddy 11101, Qoder, Trae, Codex) are stream-only!
  upstreamBodyObj.stream = true;

  // 4. Build headers + run `chat.headers` hook if present
  const outHeaders = new Headers();
  outHeaders.set("Content-Type", "application/json");
  for (const [k, v] of Object.entries(record(incomingHeaders))) {
    const kl = k.toLowerCase();
    if (
      kl === "host" ||
      kl === "content-length" ||
      kl === "authorization" ||
      kl === "x-api-key" ||
      kl === "connection" ||
      kl === "transfer-encoding" ||
      kl === "accept-encoding"
    ) {
      continue;
    }
    if (typeof v === "string" && v) outHeaders.set(k, v);
  }

  const resolvedKey =
    (typeof loaderOpts.apiKey === "string" && loaderOpts.apiKey) ||
    (authObj.type === "oauth" ? authObj.access : authObj.key) ||
    "";

  if (resolvedKey) {
    if (targetWire === "anthropic_messages") {
      outHeaders.set("x-api-key", resolvedKey);
      if (!outHeaders.has("anthropic-version")) outHeaders.set("anthropic-version", "2023-06-01");
    } else {
      outHeaders.set("Authorization", `Bearer ${resolvedKey}`);
    }
  } else if (targetWire === "anthropic_messages" && !outHeaders.has("anthropic-version")) {
    outHeaders.set("anthropic-version", "2023-06-01");
  }

  for (const [k, v] of Object.entries(record(loaderOpts.headers))) {
    if (typeof v === "string" && v) outHeaders.set(k, v);
  }

  if (typeof hooks?.["chat.headers"] === "function") {
    try {
      const chOut = { headers: {} };
      await hooks["chat.headers"](
        {
          sessionID: requestId || "owlay-session",
          agent: "owlay-gateway",
          model: { id: model, providerID: prov.id, api: modelMeta.api || { id: model, url: base } },
          provider: { info: providerObj },
          message: {},
        },
        chOut
      );
      for (const [k, v] of Object.entries(record(chOut.headers))) {
        if (typeof v === "string" && v) outHeaders.set(k, v);
      }
    } catch (err) {
      console.error(`[magpie-runtime] chat.headers warning for ${pkgName}:`, err?.message || err);
    }
  }

  // 5. Optional `chat.params` mutation on JSON body
  if (typeof hooks?.["chat.params"] === "function") {
    try {
      const cpOut = {
        temperature: upstreamBodyObj.temperature,
        topP: upstreamBodyObj.top_p,
        topK: upstreamBodyObj.top_k,
        options: {},
      };
      await hooks["chat.params"](
        {
          sessionID: requestId || "owlay-session",
          agent: "owlay-gateway",
          model: { id: model, providerID: prov.id },
          provider: { info: providerObj },
          message: {},
        },
        cpOut
      );
      if (cpOut.temperature !== undefined) upstreamBodyObj.temperature = cpOut.temperature;
      if (cpOut.topP !== undefined) upstreamBodyObj.top_p = cpOut.topP;
      if (cpOut.options && typeof cpOut.options === "object") {
        Object.assign(upstreamBodyObj, cpOut.options);
      }
      // Keep upstream stream invariant intact
      upstreamBodyObj.stream = true;
    } catch {
      // keep original body safely
    }
  }

  // 6. Execute through the plugin's OWN wrapped `loader.fetch()`!
  const execFetch = typeof loaderOpts.fetch === "function" ? loaderOpts.fetch : fetch;
  let response = await execFetch(targetURL, {
    method: "POST",
    headers: outHeaders,
    body: JSON.stringify(upstreamBodyObj),
  });

  // 7. Adapt upstream response back to what the caller requested:
  //    - Upstream errors (>=400) pass through untouched for rich diagnostics.
  //    - If caller asked `stream: false`, collapse upstream SSE into standard JSON in callerWire format!
  //    - If caller asked `stream: true` AND dialects differed (e.g. OpenAI caller -> WorkBuddy Claude Anthropic SSE),
  //      live-translate the SSE stream chunk-by-chunk!
  if (response.ok) {
    if (!callerWantsStream) {
      const aggregated = await readAndParseSSE(response, targetWire, model);
      response = buildAggregatedJSONResponse(aggregated, callerWire, response.status);
    } else if (targetWire !== callerWire && callerWire === "openai_chat") {
      response = transformSSEStreamToOpenAI(response, model);
    }
  }

  const finalRefreshed = getRefreshedAuth() || refreshedAuth;
  return {
    response,
    resolvedURL: targetURL,
    providerId: prov.id,
    targetWire,
    translated: callerWire !== targetWire,
    refreshedAuth: finalRefreshed,
  };
}

/** Invoke the real Magpie plugin's `auth.usage` hook (dual-compatible `getAuth` + `auth` arg!). */
export async function queryMagpieUsage({ pkgName, providerId, rawCredential, pluginOptions = {} }) {
  const pkgEntry = await loadMagpiePackage(pkgName, false);
  const { prov, hooks, getRefreshedAuth } = await instantiateProviderForRequest(
    pkgEntry,
    providerId,
    pluginOptions
  );
  const authObj = parseCredentialPayload(rawCredential);
  const usageFn = hooks?.auth?.usage || hooks?.usage;
  if (typeof usageFn !== "function") {
    return {
      supported: false,
      provider_id: prov.id,
      message: "该插件未声明实时配额查询钩子（auth.usage）",
    };
  }
  const providerObj = buildProviderObject(prov);
  const raw = await usageFn(makeDualAuthArg(authObj), providerObj);
  return {
    supported: true,
    provider_id: prov.id,
    usage: safeJSON(raw),
    refreshed_auth: getRefreshedAuth(),
  };
}

/** Invoke the real Magpie plugin's `auth.checkin` hook (dual-compatible `getAuth` + `auth` arg!). */
export async function runMagpieCheckin({ pkgName, providerId, rawCredential, pluginOptions = {} }) {
  const pkgEntry = await loadMagpiePackage(pkgName, false);
  const { prov, hooks, getRefreshedAuth } = await instantiateProviderForRequest(
    pkgEntry,
    providerId,
    pluginOptions
  );
  const authObj = parseCredentialPayload(rawCredential);
  const checkinFn = hooks?.auth?.checkin || hooks?.checkin;
  if (typeof checkinFn !== "function") {
    return {
      supported: false,
      provider_id: prov.id,
      message: "该插件未声明每日签到钩子（auth.checkin）",
    };
  }
  const providerObj = buildProviderObject(prov);
  const raw = await checkinFn(makeDualAuthArg(authObj), providerObj);
  return {
    supported: true,
    provider_id: prov.id,
    result: safeJSON(raw),
    refreshed_auth: getRefreshedAuth(),
  };
}

/** Invoke the real Magpie plugin's `provider.models` hook with real account credentials and cache api.url/api.npm. */
export async function discoverMagpieModels({ pkgName, providerId, rawCredential, pluginOptions = {} }) {
  const pkgEntry = await loadMagpiePackage(pkgName, false);
  const { prov, hooks, getRefreshedAuth } = await instantiateProviderForRequest(
    pkgEntry,
    providerId,
    pluginOptions
  );
  const authObj = parseCredentialPayload(rawCredential);
  const providerObj = buildProviderObject(prov);
  let models = [...(prov.models || [])];
  let detailed = {};
  if (typeof hooks?.provider?.models === "function") {
    const got = await hooks.provider.models(providerObj, { auth: authObj });
    if (got && typeof got === "object") {
      detailed = safeJSON(got) || {};
      const keys = Object.keys(detailed);
      if (keys.length > 0) {
        models = keys;
        dynamicModelMetaCache.set(`${pkgName}::${prov.id}`, {
          models: detailed,
          updatedAt: Date.now(),
        });
      }
    }
  }
  return {
    provider_id: prov.id,
    base_url: prov.base_url,
    models,
    detailed,
    refreshed_auth: getRefreshedAuth(),
  };
}

/** Execute a real Magpie community middleware plugin (`package.json -> magpie.middleware` / `hooks`). */
export async function runMagpieMiddleware({ pkgName, phase = "onRequest", body, headers = {}, options = {}, state = {} }) {
  const pkgEntry = await loadMagpiePackage(pkgName, false);
  const mod = pkgEntry.middlewareMod;
  if (!mod) {
    return { modified: false, body, headers, state };
  }
  const defaultOpts = record(pkgEntry.pkgJson?.magpie?.options);
  const mergedOpts = { ...defaultOpts, ...record(options) };
  const target = mod.default && typeof mod.default === "object" ? mod.default : mod;
  const fn = typeof target?.[phase] === "function" ? target[phase] : typeof mod?.[phase] === "function" ? mod[phase] : null;
  if (!fn) {
    return { modified: false, body, headers, state };
  }
  const ctx = { options: mergedOpts, state: record(state), headers: record(headers), phase };
  const out = await fn({ body, headers: ctx.headers, options: mergedOpts, state: ctx.state }, ctx);
  if (out === undefined || out === null) {
    return { modified: false, body, headers: ctx.headers, state: ctx.state };
  }
  if (typeof out === "object" && "body" in out) {
    return {
      modified: true,
      body: out.body,
      headers: out.headers || ctx.headers,
      state: out.state || ctx.state,
    };
  }
  return { modified: true, body: out, headers: ctx.headers, state: ctx.state };
}
