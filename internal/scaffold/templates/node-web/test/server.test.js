import assert from "node:assert/strict";
import { mkdtemp, mkdir, rm, symlink, writeFile } from "node:fs/promises";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { after, before, test } from "node:test";

import { createServer } from "../src/server.js";

let server;
let base;
let port;

before(async () => {
  server = createServer();
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  port = server.address().port;
  base = `http://127.0.0.1:${port}`;
});

after(() => new Promise((resolve) => server.close(resolve)));

// fetch() normalises "..", so path-traversal tests send the raw path with http.request.
function rawGet(rawPath, method = "GET", target = port) {
  return new Promise((resolve, reject) => {
    const req = http.request({ host: "127.0.0.1", port: target, path: rawPath, method }, (res) => {
      let body = "";
      res.setEncoding("utf8");
      res.on("data", (chunk) => (body += chunk));
      res.on("end", () => resolve({ status: res.statusCode, headers: res.headers, body }));
    });
    req.on("error", reject);
    req.end();
  });
}

test("health check", async () => {
  const res = await fetch(`${base}/healthz`);
  assert.equal(res.status, 200);
  assert.deepEqual(await res.json(), { status: "ok" });
});

test("greeting API", async () => {
  const res = await fetch(`${base}/api/greeting?name=Ada`);
  assert.equal(res.status, 200);
  assert.match(res.headers.get("content-type"), /^application\/json/);
  assert.deepEqual(await res.json(), { message: "Hello, Ada!" });

  const world = await fetch(`${base}/api/greeting`);
  assert.deepEqual(await world.json(), { message: "Hello, world!" });
});

test("unknown API route is a JSON 404", async () => {
  const res = await fetch(`${base}/api/nope`);
  assert.equal(res.status, 404);
  assert.deepEqual(await res.json(), { error: "not found" });
});

test("serves the frontend", async () => {
  const page = await fetch(`${base}/`);
  assert.equal(page.status, 200);
  assert.match(page.headers.get("content-type"), /^text\/html/);
  assert.match(await page.text(), /<form id="greet-form">/);

  const css = await fetch(`${base}/css/styles.css`);
  assert.match(css.headers.get("content-type"), /^text\/css/);
  const js = await fetch(`${base}/js/app.js`);
  assert.match(js.headers.get("content-type"), /^text\/javascript/);
  assert.equal(js.headers.get("x-content-type-options"), "nosniff");
});

test("missing file is a 404", async () => {
  const res = await fetch(`${base}/nope.html`);
  assert.equal(res.status, 404);
});

test("files outside public/ are never served", async () => {
  for (const p of ["/../package.json", "/..%2fpackage.json", "/%2e%2e/package.json", "/css/..%2f..%2fpackage.json", "/%00index.html"]) {
    const res = await rawGet(p);
    assert.ok(res.status === 404 || res.status === 400, `${p} gave ${res.status}`);
    assert.doesNotMatch(res.body, /"devDependencies"/, `${p} leaked package.json`);
  }
});

test("a malformed request target is a 400 and the server keeps running", async () => {
  const res = await rawGet("//");
  assert.equal(res.status, 400);
  const health = await fetch(`${base}/healthz`);
  assert.equal(health.status, 200);
});

test("a folder without its trailing slash redirects, staying on this site", async () => {
  const res = await rawGet("/css?v=1");
  assert.equal(res.status, 301);
  assert.equal(res.headers.location, "/css/?v=1");
  // A redirect must never point at another site ("//host/..." is a link to another host).
  for (const p of ["//css", "/%2fcss", "//evil.example/css"]) {
    const r = await rawGet(p);
    assert.ok(!String(r.headers.location ?? "").startsWith("//"), `${p} redirected to ${r.headers.location}`);
  }
});

test("bad URL encoding is a 400", async () => {
  const res = await rawGet("/%E0%A4%A");
  assert.equal(res.status, 400);
});

test("symlinks leading out of public/ are not followed", async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), "web-"));
  try {
    const pub = path.join(tmp, "public");
    await mkdir(pub);
    await writeFile(path.join(tmp, "secret.txt"), "top secret");
    await writeFile(path.join(pub, "index.html"), "<p>ok</p>");
    try {
      await symlink(path.join(tmp, "secret.txt"), path.join(pub, "leak.txt"));
    } catch {
      return; // symlinks need extra rights on Windows; nothing to check
    }
    const s = createServer({ publicDir: pub });
    await new Promise((resolve) => s.listen(0, "127.0.0.1", resolve));
    try {
      const res = await rawGet("/leak.txt", "GET", s.address().port);
      assert.equal(res.status, 404);
      assert.doesNotMatch(res.body, /top secret/);
    } finally {
      await new Promise((resolve) => s.close(resolve));
    }
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});

test("HEAD has headers but no body; other methods are 405", async () => {
  const head = await rawGet("/", "HEAD");
  assert.equal(head.status, 200);
  assert.equal(head.body, "");
  const post = await rawGet("/api/greeting", "POST");
  assert.equal(post.status, 405);
  assert.equal(post.headers.allow, "GET, HEAD");
});
