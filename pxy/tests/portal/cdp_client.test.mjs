import assert from "node:assert/strict";
import { createRequire } from "node:module";
import test from "node:test";

const require = createRequire(import.meta.url);
const { normalizeUrl, createCdpClient } = require("../../internal/portal/static/cdp_client.js");

class FakeWebSocket {
  static OPEN = 1;
  static CLOSED = 3;

  constructor(url) {
    this.url = url;
    this.readyState = 0;
    this.sent = [];
    this.onopen = null;
    this.onmessage = null;
    this.onclose = null;
    this.onerror = null;
    this.closed = false;
  }

  open() {
    this.readyState = FakeWebSocket.OPEN;
    if (this.onopen) this.onopen();
  }

  send(raw) {
    this.sent.push(JSON.parse(raw));
  }

  receive(obj) {
    if (this.onmessage) this.onmessage({ data: JSON.stringify(obj) });
  }

  close() {
    this.closed = true;
    this.readyState = FakeWebSocket.CLOSED;
    if (this.onclose) this.onclose();
  }
}

function makeHarness(extraOpts = {}) {
  const sockets = [];
  class CapturedWS extends FakeWebSocket {
    constructor(url) {
      super(url);
      sockets.push(this);
    }
  }
  const events = {
    attached: [],
    detached: 0,
    closed: 0,
    errors: [],
    history: [],
    frames: [],
  };
  const client = createCdpClient({
    wsUrl: "ws://localhost:8080/v1/browsers/job-42:connect",
    WebSocket: CapturedWS,
    onAttached: (sid) => events.attached.push(sid),
    onDetached: () => { events.detached++; },
    onClose: () => { events.closed++; },
    onError: (msg) => events.errors.push(msg),
    onHistoryUpdate: (h) => events.history.push(h),
    onFrame: (data) => events.frames.push(data),
    ...extraOpts,
  });
  return { client, ws: sockets[0], events };
}

function completeAttach(ws, sessionId = "sess-1", targetId = "page-1") {
  ws.open();
  const getTargets = ws.sent.at(-1);
  assert.equal(getTargets.method, "Target.getTargets");
  ws.receive({
    id: getTargets.id,
    result: { targetInfos: [{ targetId, type: "page" }] },
  });
  const attach = ws.sent.at(-1);
  assert.equal(attach.method, "Target.attachToTarget");
  assert.deepEqual(attach.params, { targetId, flatten: true });
  ws.receive({
    id: attach.id,
    result: { sessionId },
  });
  return ws.sent.find((m) => m.method === "Page.getNavigationHistory");
}

test("normalizeUrl handles schemes, whitespace and empty inputs", () => {
  assert.equal(normalizeUrl(""), "");
  assert.equal(normalizeUrl("   "), "");
  assert.equal(normalizeUrl("example.com"), "https://example.com");
  assert.equal(normalizeUrl("  example.com/path "), "https://example.com/path");
  assert.equal(normalizeUrl("http://example.com"), "http://example.com");
  assert.equal(normalizeUrl("HTTPS://example.com"), "HTTPS://example.com");
  assert.equal(normalizeUrl("about:blank"), "about:blank");
  assert.equal(normalizeUrl("DATA:text/html,<h1>Hi</h1>"), "DATA:text/html,<h1>Hi</h1>");
});

test("gates session-scoped commands before attach and attaches with flatten: true", () => {
  const { client, ws, events } = makeHarness();
  ws.open();

  assert.equal(client.navigate("example.com"), false);
  assert.equal(client.reload(), false);
  assert.equal(client.goHistory(-1), false);
  assert.equal(client.sendCommand("Input.dispatchKeyEvent", { type: "keyDown" }, { sessionScoped: true }), false);
  assert.equal(ws.sent.length, 1);
  assert.equal(ws.sent[0].method, "Target.getTargets");

  ws.receive({ id: ws.sent[0].id, result: { targetInfos: [{ targetId: "t-1", type: "page" }] } });
  const attachCmd = ws.sent[1];
  assert.equal(attachCmd.method, "Target.attachToTarget");
  assert.deepEqual(attachCmd.params, { targetId: "t-1", flatten: true });

  ws.receive({ id: attachCmd.id, result: { sessionId: "s-1" } });
  assert.deepEqual(events.attached, ["s-1"]);
  assert.equal(client.getSessionId(), "s-1");

  const postAttach = ws.sent.slice(2);
  assert.deepEqual(
    postAttach.map((m) => m.method),
    ["Page.enable", "Page.startScreencast", "Page.getNavigationHistory"],
  );
  for (const cmd of postAttach) {
    assert.equal(cmd.sessionId, "s-1");
  }
});

test("falls back to Target.createTarget when empty or attach fails, capped at one attempt", () => {
  {
    const { ws, events } = makeHarness();
    ws.open();
    ws.receive({ id: ws.sent[0].id, result: { targetInfos: [] } });
    const createCmd = ws.sent[1];
    assert.equal(createCmd.method, "Target.createTarget");
    ws.receive({ id: createCmd.id, result: { targetId: "new-1" } });
    const attachCmd = ws.sent[2];
    assert.deepEqual(attachCmd.params, { targetId: "new-1", flatten: true });
    ws.receive({ id: attachCmd.id, result: { sessionId: "s-new" } });
    assert.deepEqual(events.attached, ["s-new"]);
  }

  {
    const { ws, events } = makeHarness();
    ws.open();
    ws.receive({ id: ws.sent[0].id, result: { targetInfos: [{ targetId: "bad-1", type: "page" }] } });
    ws.receive({ id: ws.sent[1].id, error: { message: "gone" } });
    const createCmd = ws.sent[2];
    assert.equal(createCmd.method, "Target.createTarget");
    ws.receive({ id: createCmd.id, result: { targetId: "new-2" } });
    ws.receive({ id: ws.sent[3].id, error: { message: "still failed" } });
    assert.equal(ws.sent.filter((m) => m.method === "Target.createTarget").length, 1);
    assert.match(events.errors[0], /Failed to attach or create/);
  }
});

test("filters foreign session events, sub-frame navigations and out-of-order history replies", () => {
  const { ws, events } = makeHarness();
  const initialHistoryCmd = completeAttach(ws, "s-1");

  // Foreign session screencast and navigation events are ignored.
  ws.receive({ method: "Page.screencastFrame", sessionId: "other", params: { data: "bad", sessionId: 9 } });
  ws.receive({ method: "Page.frameNavigated", sessionId: "other", params: { frame: { url: "https://evil.test" } } });
  ws.receive({ method: "Page.navigatedWithinDocument", sessionId: "other", params: {} });
  assert.equal(events.frames.length, 0);

  // Sub-frame navigation is ignored.
  const countBeforeSubframe = ws.sent.length;
  ws.receive({
    method: "Page.frameNavigated",
    sessionId: "s-1",
    params: { frame: { parentId: "root", url: "https://iframe.test" } },
  });
  assert.equal(ws.sent.length, countBeforeSubframe);

  // Valid screencast frame triggers callback + ack tagged with sessionId.
  ws.receive({ method: "Page.screencastFrame", sessionId: "s-1", params: { data: "abc", sessionId: 42 } });
  assert.deepEqual(events.frames, ["abc"]);
  const ack = ws.sent.at(-1);
  assert.equal(ack.method, "Page.screencastFrameAck");
  assert.equal(ack.sessionId, "s-1");
  assert.deepEqual(ack.params, { sessionId: 42 });

  // Trigger newer history requests on top-level frameNavigated and navigatedWithinDocument.
  ws.receive({ method: "Page.frameNavigated", sessionId: "s-1", params: { frame: { url: "https://one.test" } } });
  const req2 = ws.sent.at(-1);
  assert.equal(req2.method, "Page.getNavigationHistory");

  ws.receive({ method: "Page.navigatedWithinDocument", sessionId: "s-1", params: {} });
  const req3 = ws.sent.at(-1);
  assert.equal(req3.method, "Page.getNavigationHistory");

  // Latest reply arrives first, stale replies arrive after and must be ignored.
  ws.receive({
    id: req3.id,
    result: {
      currentIndex: 1,
      entries: [
        { id: 1, url: "https://zero.test" },
        { id: 2, url: "https://two.test#hash" },
      ],
    },
  });
  ws.receive({
    id: req2.id,
    result: { currentIndex: 0, entries: [{ id: 1, url: "https://stale.test" }] },
  });
  ws.receive({
    id: initialHistoryCmd.id,
    result: { currentIndex: 0, entries: [{ id: 0, url: "about:blank" }] },
  });

  assert.equal(events.history.length, 1);
  assert.equal(events.history[0].url, "https://two.test#hash");
  assert.equal(events.history[0].canGoBack, true);
  assert.equal(events.history[0].canGoForward, false);
});

test("navigate handles empty URL, RPC error and result.errorText", () => {
  const { client, ws, events } = makeHarness();
  completeAttach(ws, "s-1");

  const countBefore = ws.sent.length;
  assert.equal(client.navigate("   "), false);
  assert.equal(ws.sent.length, countBefore);

  assert.equal(client.navigate("example.com"), true);
  const nav1 = ws.sent.at(-1);
  assert.equal(nav1.method, "Page.navigate");
  assert.equal(nav1.sessionId, "s-1");
  assert.deepEqual(nav1.params, { url: "https://example.com" });
  ws.receive({ id: nav1.id, error: { message: "bad url" } });
  assert.match(events.errors.at(-1), /bad url/);

  assert.equal(client.navigate("https://nope.invalid"), true);
  const nav2 = ws.sent.at(-1);
  ws.receive({ id: nav2.id, result: { errorText: "net::ERR_NAME_NOT_RESOLVED" } });
  assert.match(events.errors.at(-1), /ERR_NAME_NOT_RESOLVED/);
});

test("goHistory checks bounds and sends Page.navigateToHistoryEntry", () => {
  const { client, ws } = makeHarness();
  completeAttach(ws, "s-1");

  assert.equal(client.goHistory(-1), true);
  const hist1 = ws.sent.at(-1);
  ws.receive({
    id: hist1.id,
    result: {
      currentIndex: 0,
      entries: [
        { id: 10, url: "https://a.test" },
        { id: 20, url: "https://b.test" },
      ],
    },
  });
  // Out-of-bounds back sends nothing.
  assert.equal(ws.sent.filter((m) => m.method === "Page.navigateToHistoryEntry").length, 0);

  assert.equal(client.goHistory(1), true);
  const hist2 = ws.sent.at(-1);
  ws.receive({
    id: hist2.id,
    result: {
      currentIndex: 0,
      entries: [
        { id: 10, url: "https://a.test" },
        { id: 20, url: "https://b.test" },
      ],
    },
  });
  const navEntry = ws.sent.at(-1);
  assert.equal(navEntry.method, "Page.navigateToHistoryEntry");
  assert.equal(navEntry.sessionId, "s-1");
  assert.deepEqual(navEntry.params, { entryId: 20 });
});

test("Target.detachedFromTarget clears session and invokes onDetached", () => {
  const { client, ws, events } = makeHarness();
  completeAttach(ws, "s-1");

  ws.receive({ method: "Target.detachedFromTarget", params: { sessionId: "other" } });
  assert.equal(client.getSessionId(), "s-1");
  assert.equal(events.detached, 0);

  ws.receive({ method: "Target.detachedFromTarget", params: { sessionId: "s-1" } });
  assert.equal(client.getSessionId(), null);
  assert.equal(events.detached, 1);
  assert.equal(client.navigate("example.com"), false);
});

test("close clears handlers and suppresses stale onmessage and onclose callbacks", () => {
  const { client, ws, events } = makeHarness();
  completeAttach(ws, "s-1");

  const staleOnMessage = ws.onmessage;
  const staleOnClose = ws.onclose;
  client.close();
  assert.equal(ws.closed, true);
  assert.equal(ws.onmessage, null);
  assert.equal(ws.onclose, null);

  // Even if called directly by a queued event, callbacks are ignored.
  if (staleOnMessage) staleOnMessage({ data: JSON.stringify({ method: "Page.screencastFrame", sessionId: "s-1", params: { data: "late", sessionId: 1 } }) });
  if (staleOnClose) staleOnClose();

  assert.equal(events.frames.length, 0);
  assert.equal(events.closed, 0);
});

test("refreshHistory retries transient 'Not attached to an active page' silently and cancels on close", async () => {
  // Transient error recovers on retry with zero onError calls.
  {
    const { ws, events } = makeHarness({ retryDelayMs: 5 });
    const first = completeAttach(ws, "s-1");
    ws.receive({ id: first.id, error: { code: -32000, message: "Not attached to an active page" } });
    assert.equal(events.errors.length, 0);

    await new Promise((r) => setTimeout(r, 20));
    const retry1 = ws.sent.at(-1);
    assert.equal(retry1.method, "Page.getNavigationHistory");
    assert.notEqual(retry1.id, first.id);
    ws.receive({
      id: retry1.id,
      result: { currentIndex: 0, entries: [{ id: 1, url: "https://ok.test" }] },
    });
    assert.equal(events.errors.length, 0);
    assert.equal(events.history.at(-1).url, "https://ok.test");
  }

  // Persistent error beyond 2 retries surfaces via onError.
  {
    const { ws, events } = makeHarness({ retryDelayMs: 5 });
    const first = completeAttach(ws, "s-1");
    ws.receive({ id: first.id, error: { code: -32000, message: "Not attached to an active page" } });
    await new Promise((r) => setTimeout(r, 20));
    const retry1 = ws.sent.at(-1);
    ws.receive({ id: retry1.id, error: { code: -32000, message: "Not attached to an active page" } });
    assert.equal(events.errors.length, 0);
    await new Promise((r) => setTimeout(r, 20));
    const retry2 = ws.sent.at(-1);
    ws.receive({ id: retry2.id, error: { code: -32000, message: "Not attached to an active page" } });
    assert.equal(events.errors.length, 1);
    assert.match(events.errors[0], /Not attached to an active page/);
  }

  // close() cancels a pending retry timer so no command is sent after close.
  {
    const { client, ws, events } = makeHarness({ retryDelayMs: 10 });
    const first = completeAttach(ws, "s-1");
    ws.receive({ id: first.id, error: { code: -32000, message: "Not attached to an active page" } });
    const countBeforeClose = ws.sent.length;
    client.close();
    await new Promise((r) => setTimeout(r, 30));
    assert.equal(ws.sent.length, countBeforeClose);
    assert.equal(events.errors.length, 0);
  }
});

test("post-attach reload sends Page.reload with sessionId and surfaces RPC error", () => {
  const { client, ws, events } = makeHarness();
  completeAttach(ws, "s-1");

  assert.equal(client.reload(), true);
  const r1 = ws.sent.at(-1);
  assert.equal(r1.method, "Page.reload");
  assert.equal(r1.sessionId, "s-1");
  ws.receive({ id: r1.id, result: {} });
  assert.equal(events.errors.length, 0);

  assert.equal(client.reload(), true);
  const r2 = ws.sent.at(-1);
  ws.receive({ id: r2.id, error: { message: "reload refused" } });
  assert.equal(events.errors.length, 1);
  assert.match(events.errors[0], /reload refused/);
});

test("goHistory ignores forward out-of-bounds and refreshHistory ignores stale detached reply", () => {
  const { client, ws, events } = makeHarness();
  const initialHistory = completeAttach(ws, "s-1");

  assert.equal(client.goHistory(1), true);
  const hist = ws.sent.at(-1);
  ws.receive({
    id: hist.id,
    result: {
      currentIndex: 1,
      entries: [
        { id: 10, url: "https://a.test" },
        { id: 20, url: "https://b.test" },
      ],
    },
  });
  assert.equal(ws.sent.filter((m) => m.method === "Page.navigateToHistoryEntry").length, 0);

  // Detach before the earlier history reply returns; reply must be discarded.
  ws.receive({ method: "Target.detachedFromTarget", params: { sessionId: "s-1" } });
  assert.equal(events.detached, 1);
  ws.receive({
    id: initialHistory.id,
    result: { currentIndex: 0, entries: [{ id: 10, url: "https://stale.test" }] },
  });
  assert.equal(events.history.length, 0);
});

test("Target.createTarget error and missing targetId surface onError without attaching", () => {
  {
    const { ws, events } = makeHarness();
    ws.open();
    ws.receive({ id: ws.sent[0].id, result: { targetInfos: [] } });
    const createCmd = ws.sent[1];
    assert.equal(createCmd.method, "Target.createTarget");
    ws.receive({ id: createCmd.id, error: { message: "quota" } });
    assert.equal(ws.sent.filter((m) => m.method === "Target.attachToTarget").length, 0);
    assert.equal(events.errors.length, 1);
    assert.match(events.errors[0], /quota/);
  }

  {
    const { ws, events } = makeHarness();
    ws.open();
    ws.receive({ id: ws.sent[0].id, result: { targetInfos: [] } });
    const createCmd = ws.sent[1];
    ws.receive({ id: createCmd.id, result: {} });
    assert.equal(ws.sent.filter((m) => m.method === "Target.attachToTarget").length, 0);
    assert.equal(events.errors.length, 1);
    assert.match(events.errors[0], /Target\.createTarget failed/);
  }
});

test("Target.detachedFromTarget with null or missing sessionId while unattached does not call onDetached", () => {
  const { client, ws, events } = makeHarness();
  ws.open();
  assert.equal(client.getSessionId(), null);

  ws.receive({ method: "Target.detachedFromTarget", params: { sessionId: null } });
  ws.receive({ method: "Target.detachedFromTarget", params: {} });
  assert.equal(events.detached, 0);
  assert.equal(client.getSessionId(), null);
});
