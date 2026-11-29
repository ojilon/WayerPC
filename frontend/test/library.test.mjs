import assert from "node:assert/strict";
import test from "node:test";
import { createServer } from "vite";

// Exercise the same browser-only model as vite dev, including its local
// image imports. No WebView, listening server, or phone is required.
test("organizing the preview moves a reference once, within the selected area", async () => {
  const vite = await createServer({ server: { middlewareMode: true, hmr: false, watch: null } });
  try {
    const { mockCall: call } = await vite.ssrLoadModule("/src/dev-mock.ts");
    const list = (area, rel = "") => call("ListFolder", area, rel);
    const sharedBefore = await list("shared");
    const received = await list("received");
    assert.ok(sharedBefore.length && sharedBefore.every(f => f.path.includes("/shared/")));
    const original = received.find(f => !f.isDir && f.name.endsWith(".jpg"));
    assert.ok(original && (await call("CatalogList")).some(e => e.path === original.path));

    assert.ok((await call("OrganizeReceived")).moved > 0);
    const images = await list("received", "images");
    const matches = images.filter(f => f.name === original.name);
    assert.equal(matches.length, 1);
    assert.equal((await list("received")).some(f => f.path === original.path), false);
    const catalog = await call("CatalogList");
    assert.equal(catalog.filter(e => e.path === matches[0].path).length, 1);
    assert.equal(catalog.some(e => e.path === original.path), false);
    assert.equal((await call("OrganizeReceived")).moved, 0);
    assert.deepEqual(await list("received", "images"), images);
    assert.deepEqual(await list("shared"), sharedBefore);
    assert.ok((await call("GetFilePreview", "received", `images/${original.name}`)).thumbnail);
  } finally {
    await vite.close();
  }
});
