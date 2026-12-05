import { realpathSync } from "node:fs";
import { open, realpath, stat } from "node:fs/promises";
import http from "node:http";
import path from "node:path";
import { pipeline } from "node:stream";
import { fileURLToPath } from "node:url";

import { greet } from "./lib/greeting.js";

const defaultPublicDir = fileURLToPath(new URL("../public", import.meta.url));

const contentTypes = {
  ".html": "text/html; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".map": "application/json; charset=utf-8",
  ".webmanifest": "application/manifest+json",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".gif": "image/gif",
  ".webp": "image/webp",
  ".ico": "image/x-icon",
  ".txt": "text/plain; charset=utf-8",
  ".woff": "font/woff",
  ".woff2": "font/woff2",
  ".wasm": "application/wasm",
};

let shuttingDown = false;

function headers(type, extra = {}) {
  return {
    "Content-Type": type,
    "X-Content-Type-Options": "nosniff",
    ...(shuttingDown ? { Connection: "close" } : {}),
    ...extra,
  };
}

function send(res, status, body, type = "text/plain; charset=utf-8", extra = {}) {
  res.writeHead(status, headers(type, extra));
  res.end(res.req.method === "HEAD" ? undefined : body);
}

function sendJSON(res, status, data) {
  send(res, status, JSON.stringify(data), "application/json; charset=utf-8");
}

/** API routes: return true if the request was handled. */
function handleAPI(req, res, url) {
  if (url.pathname === "/healthz") {
    sendJSON(res, 200, { status: "ok" });
    return true;
  }
  if (url.pathname === "/api/greeting") {
    sendJSON(res, 200, { message: greet(url.searchParams.get("name") ?? "") });
    return true;
  }
  if (url.pathname === "/api" || url.pathname.startsWith("/api/")) {
    sendJSON(res, 404, { error: "not found" });
    return true;
  }
  return false;
}

/**
 * Resolve a URL path inside publicDir. Returns { file }, { redirect } for a directory asked for
 * without its trailing slash, or null. Paths that leave publicDir, also through a symlink, give null.
 */
async function resolveStatic(publicDir, urlPath) {
  let rel = decodeURIComponent(urlPath); // throws URIError on bad encoding: the caller answers 400
  if (rel.includes("\0")) {
    return null;
  }
  const wantsDir = rel.endsWith("/");
  if (wantsDir) {
    rel += "index.html";
  }
  const root = await realpath(publicDir);
  const candidate = path.resolve(root, "." + path.posix.normalize("/" + rel));
  if (candidate !== root && !candidate.startsWith(root + path.sep)) {
    return null;
  }
  try {
    const real = await realpath(candidate);
    if (real !== root && !real.startsWith(root + path.sep)) {
      return null;
    }
    const info = await stat(real);
    if (info.isDirectory() && !wantsDir) {
      // Build the Location from the checked path, never from the raw URL ("//evil.example" must stay local).
      const parts = path.relative(root, candidate).split(path.sep).filter(Boolean);
      return { redirect: "/" + parts.map(encodeURIComponent).join("/") + (parts.length ? "/" : "") };
    }
    return info.isFile() ? { file: real } : null;
  } catch {
    return null;
  }
}

async function serveStatic(req, res, publicDir, url) {
  const found = await resolveStatic(publicDir, url.pathname);
  if (!found) {
    send(res, 404, "Not Found\n");
    return;
  }
  if (found.redirect) {
    send(res, 301, "Moved Permanently\n", undefined, { Location: found.redirect + url.search });
    return;
  }
  // Open before sending headers, so an unreadable file still gets a proper error response, and take the
  // size from the opened file, so it matches the bytes sent even if the file was just replaced.
  const file = await open(found.file, "r");
  let size;
  try {
    size = (await file.stat()).size;
  } catch (err) {
    await file.close();
    throw err;
  }
  const type = contentTypes[path.extname(found.file).toLowerCase()] ?? "application/octet-stream";
  res.writeHead(200, headers(type, { "Content-Length": size }));
  if (req.method === "HEAD") {
    await file.close();
    res.end();
    return;
  }
  // pipeline closes the file if the client goes away mid-download.
  pipeline(file.createReadStream(), res, () => {});
}

/**
 * Create the HTTP server: the JSON API under /api, a health check at /healthz, and the files in
 * publicDir for everything else. It does not listen; call server.listen().
 * @param {{ publicDir?: string }} [options]
 * @returns {http.Server}
 */
export function createServer({ publicDir = defaultPublicDir } = {}) {
  return http.createServer((req, res) => {
    handle(req, res, publicDir).catch((err) => {
      console.error(err);
      if (!res.headersSent) {
        send(res, 500, "Internal Server Error\n");
      } else {
        res.destroy();
      }
    });
  });
}

async function handle(req, res, publicDir) {
  if (req.method !== "GET" && req.method !== "HEAD") {
    send(res, 405, "Method Not Allowed\n", undefined, { Allow: "GET, HEAD" });
    return;
  }
  let url;
  try {
    url = new URL(req.url ?? "/", "http://localhost");
  } catch {
    send(res, 400, "Bad Request\n"); // e.g. a request target of "//"
    return;
  }
  if (handleAPI(req, res, url)) {
    return;
  }
  try {
    await serveStatic(req, res, publicDir, url);
  } catch (err) {
    if (err instanceof URIError) {
      send(res, 400, "Bad Request\n");
      return;
    }
    throw err;
  }
}

/** Whether this file is the program being run (node src/server.js), also through symlinked paths. */
function isMain() {
  if (!process.argv[1]) {
    return false;
  }
  try {
    return realpathSync(process.argv[1]) === realpathSync(fileURLToPath(import.meta.url));
  } catch {
    return false;
  }
}

// Start listening only when run directly, not when imported by the tests.
if (isMain()) {
  const port = Number(process.env.PORT || 3000);
  const server = createServer();
  server.listen(port, () => console.log(`listening on http://localhost:${port}`));

  const shutdown = (signal) => {
    console.log(`${signal} received, shutting down`);
    shuttingDown = true;
    server.close(() => process.exit(0));
    server.closeIdleConnections();
    // Give open requests a few seconds, then cut them off; exit before Docker's 10 s stop timeout.
    setTimeout(() => server.closeAllConnections(), 5_000).unref();
    setTimeout(() => process.exit(1), 8_000).unref();
  };
  process.on("SIGTERM", shutdown);
  process.on("SIGINT", shutdown);
}
