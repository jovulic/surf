import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const cdpClientSource = fs.readFileSync(path.join(__dirname, "../../internal/portal/static/cdp_client.js"), "utf8");
const cockpitSource = fs.readFileSync(path.join(__dirname, "../../internal/portal/static/cockpit.js"), "utf8");
const cdpViewerSource = fs.readFileSync(path.join(__dirname, "../../internal/portal/static/cdp_viewer.js"), "utf8");

function makeClassList() {
  const set = new Set();
  return {
    add: (name) => set.add(name),
    remove: (name) => set.delete(name),
    contains: (name) => set.has(name),
  };
}

function makeFakeDOM(docRef) {
  const byId = new Map();
  const docListeners = new Map();

  class FakeElement {
    constructor(tagName, id = "") {
      this.tagName = tagName.toUpperCase();
      this.id = id;
      this.className = "";
      this.classList = makeClassList();
      this.style = { cssText: "", display: "" };
      this.attributes = new Map();
      this.listeners = new Map();
      this.children = [];
      this._textContent = "";
      this.innerHTML = "";
      this.value = "";
      this.src = "";
      this.disabled = false;
      this.tabIndex = -1;
      this.naturalWidth = 1280;
      this.naturalHeight = 720;
      this.onclick = null;
      this.onsubmit = null;
      this.onmousedown = null;
      this.onmouseup = null;
      this.onmousemove = null;
      this.onkeydown = null;
      this.onkeyup = null;
      if (id) byId.set(id, this);
    }

    get textContent() {
      if (this.children.length > 0) {
        return this._textContent + this.children.map((c) => c.textContent).join(" ");
      }
      return this._textContent;
    }

    set textContent(v) {
      this.children = [];
      this._textContent = String(v ?? "");
    }

    appendChild(child) {
      this.children.push(child);
      return child;
    }

    getAttribute(name) {
      return this.attributes.has(name) ? this.attributes.get(name) : null;
    }

    setAttribute(name, val) {
      this.attributes.set(name, String(val));
    }

    focus() {
      docRef.activeElement = this;
    }

    blur() {
      if (docRef.activeElement === this) {
        docRef.activeElement = docRef.body;
      }
    }

    getBoundingClientRect() {
      return { left: 0, top: 0, width: 1280, height: 720 };
    }

    addEventListener(type, fn) {
      if (!this.listeners.has(type)) this.listeners.set(type, []);
      this.listeners.get(type).push(fn);
    }

    dispatchEvent(event) {
      const handler = this["on" + event.type];
      if (typeof handler === "function") handler(event);
      for (const fn of this.listeners.get(event.type) || []) {
        fn(event);
      }
    }

    querySelectorAll(selector) {
      if (selector === ".session-item") {
        return this.children.filter((c) => c.classList.contains("session-item"));
      }
      return [];
    }
  }

  const document = {
    body: null,
    activeElement: null,
    fullscreenElement: null,
    getElementById: (id) => byId.get(id) || null,
    createElement: (tag) => new FakeElement(tag),
    querySelectorAll: (selector) => {
      if (selector === ".session-item") {
        const container = byId.get("sessions-container");
        return container ? container.querySelectorAll(".session-item") : [];
      }
      return [];
    },
    addEventListener: (type, fn) => {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    dispatchEvent: (event) => {
      for (const fn of docListeners.get(event.type) || []) {
        fn(event);
      }
    },
  };
  docRef.body = new FakeElement("body");
  docRef.activeElement = docRef.body;
  document.body = docRef.body;
  Object.defineProperty(document, "activeElement", {
    get: () => docRef.activeElement,
    set: (v) => { docRef.activeElement = v; },
  });

  function register(tag, id, opts = {}) {
    const el = new FakeElement(tag, id);
    if (opts.disabled) el.disabled = true;
    if (opts.display) el.style.display = opts.display;
    return el;
  }

  function makeSessionItem(id, headless) {
    const item = new FakeElement("div");
    item.classList.add("session-item");
    item.setAttribute("data-id", id);
    item.setAttribute("data-headless", String(Boolean(headless)));
    return item;
  }

  return { document, register, makeSessionItem };
}

function makeFakeWebSocketClass(sockets) {
  return class FakeWebSocket {
    static OPEN = 1;
    static CLOSED = 3;

    constructor(url) {
      this.url = url;
      this.readyState = 0;
      this.sent = [];
      this.closed = false;
      this.onopen = null;
      this.onmessage = null;
      this.onclose = null;
      this.onerror = null;
      sockets.push(this);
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
  };
}

function makeFakeTimers() {
  let nextId = 1;
  const scheduled = new Map();
  const cleared = [];
  return {
    scheduled,
    cleared,
    setTimeout: (fn, delay) => {
      const id = nextId++;
      scheduled.set(id, { fn, delay });
      return id;
    },
    clearTimeout: (id) => {
      cleared.push(id);
      scheduled.delete(id);
    },
  };
}

function attachSocket(ws, sessionId = "s-1", targetId = "page-1") {
  ws.open();
  const getTargets = ws.sent.at(-1);
  ws.receive({ id: getTargets.id, result: { targetInfos: [{ targetId, type: "page" }] } });
  const attach = ws.sent.at(-1);
  ws.receive({ id: attach.id, result: { sessionId } });
  return ws.sent.find((m) => m.method === "Page.getNavigationHistory");
}

function setupCockpit() {
  const docRef = {};
  const dom = makeFakeDOM(docRef);
  const sockets = [];
  const timers = makeFakeTimers();
  const FakeWS = makeFakeWebSocketClass(sockets);

  const els = {
    toast: dom.register("div", "toast"),
    sessions: dom.register("div", "sessions-container"),
    empty: dom.register("div", "empty-state", { display: "flex" }),
    activeViewport: dom.register("div", "active-viewport", { display: "none" }),
    profileLabel: dom.register("span", "active-profile-label"),
    endpointUrl: dom.register("span", "endpoint-url-text"),
    tabCdp: dom.register("button", "tab-cdp"),
    tabVnc: dom.register("button", "tab-vnc"),
    navBar: dom.register("div", "cdp-nav-bar", { display: "flex" }),
    back: dom.register("button", "cdp-back", { disabled: true }),
    forward: dom.register("button", "cdp-forward", { disabled: true }),
    reload: dom.register("button", "cdp-reload", { disabled: true }),
    form: dom.register("form", "cdp-url-form"),
    input: dom.register("input", "cdp-url-input", { disabled: true }),
    go: dom.register("button", "cdp-go", { disabled: true }),
    cdpWrapper: dom.register("div", "cdp-canvas-wrapper", { display: "flex" }),
    cdpImg: dom.register("img", "cdp-img"),
    vncDisplay: dom.register("div", "vnc-display", { display: "none" }),
  };

  const windowObj = {
    location: { host: "localhost:8080", protocol: "http:", search: "" },
    WebSocket: FakeWS,
  };
  const ctx = vm.createContext({
    window: windowObj,
    document: dom.document,
    WebSocket: FakeWS,
    URLSearchParams,
    console,
    setTimeout: timers.setTimeout,
    clearTimeout: timers.clearTimeout,
  });

  vm.runInContext(cdpClientSource, ctx);
  vm.runInContext(cockpitSource, ctx);

  return { cockpit: windowObj.cockpit, els, dom, sockets, timers, doc: dom.document, docRef };
}

function setupViewer(search = "?id=job-42") {
  const docRef = {};
  const dom = makeFakeDOM(docRef);
  const sockets = [];
  const timers = makeFakeTimers();
  const FakeWS = makeFakeWebSocketClass(sockets);

  const els = {
    title: dom.register("h1", "title"),
    log: dom.register("div", "log"),
    cdpImg: dom.register("img", "cdp-img"),
    back: dom.register("button", "cdp-back", { disabled: true }),
    forward: dom.register("button", "cdp-forward", { disabled: true }),
    reload: dom.register("button", "cdp-reload", { disabled: true }),
    form: dom.register("form", "cdp-url-form"),
    input: dom.register("input", "cdp-url-input", { disabled: true }),
    go: dom.register("button", "cdp-go", { disabled: true }),
  };

  const windowObj = {
    location: { host: "localhost:8080", protocol: "http:", search },
    WebSocket: FakeWS,
  };
  const ctx = vm.createContext({
    window: windowObj,
    document: dom.document,
    WebSocket: FakeWS,
    URLSearchParams,
    console,
    setTimeout: timers.setTimeout,
    clearTimeout: timers.clearTimeout,
  });

  vm.runInContext(cdpClientSource, ctx);
  vm.runInContext(cdpViewerSource, ctx);

  return { els, dom, sockets, timers, doc: dom.document, docRef };
}

test("cockpit headless Desktop View hides nav bar and explains 409 without dialing VNC", () => {
  const { cockpit, els, sockets } = setupCockpit();
  cockpit.attach("job-42", "cdp", true);
  assert.equal(sockets.length, 1);

  cockpit.switchMode("vnc");
  assert.equal(sockets[0].closed, true);
  assert.equal(sockets.length, 1);
  assert.equal(els.navBar.style.display, "none");
  assert.equal(els.vncDisplay.style.display, "flex");
  assert.match(els.vncDisplay.textContent, /409 Conflict/);
  assert.doesNotMatch(els.vncDisplay.textContent, /wayvnc/i);
});

test("cockpit nav wiring, focus protection, submit blur/focus, keyboard scoping and detach reset", () => {
  const { cockpit, els, sockets, doc } = setupCockpit();
  cockpit.attach("job-42", "cdp", false);

  // Pre-attach controls remain disabled.
  assert.equal(els.back.disabled, true);
  assert.equal(els.forward.disabled, true);
  assert.equal(els.reload.disabled, true);
  assert.equal(els.input.disabled, true);
  assert.equal(els.go.disabled, true);

  const ws = sockets[0];
  const histCmd = attachSocket(ws, "s-1");
  assert.equal(els.reload.disabled, false);
  assert.equal(els.input.disabled, false);
  assert.equal(els.go.disabled, false);
  assert.equal(els.back.disabled, true);
  assert.equal(els.forward.disabled, true);

  // Unfocused input syncs from history update.
  ws.receive({
    id: histCmd.id,
    result: {
      currentIndex: 1,
      entries: [
        { id: 1, url: "https://one.test" },
        { id: 2, url: "https://two.test" },
      ],
    },
  });
  assert.equal(els.input.value, "https://two.test");
  assert.equal(els.back.disabled, false);
  assert.equal(els.forward.disabled, true);

  // Typing in #cdp-url-input skips history overwrite and does not dispatch CDP keys.
  els.input.focus();
  els.input.value = "  example.com  ";
  const keySentBefore = ws.sent.length;
  els.input.dispatchEvent({ type: "keydown", key: "a", code: "KeyA", keyCode: 65, preventDefault() {} });
  assert.equal(ws.sent.length, keySentBefore);
  ws.receive({ method: "Page.frameNavigated", sessionId: "s-1", params: { frame: { url: "https://other.test" } } });
  const histCmd2 = ws.sent.at(-1);
  ws.receive({ id: histCmd2.id, result: { currentIndex: 0, entries: [{ id: 1, url: "https://other.test" }] } });
  assert.equal(els.input.value, "  example.com  ");

  // Empty submission sends no Page.navigate.
  els.input.value = "   ";
  let prevented = false;
  els.form.onsubmit({ preventDefault() { prevented = true; } });
  assert.equal(prevented, true);
  assert.equal(ws.sent.filter((m) => m.method === "Page.navigate").length, 0);

  // Valid submission blurs input, focuses #cdp-img, and normalizes URL.
  els.input.value = "  example.com  ";
  prevented = false;
  els.form.onsubmit({ preventDefault() { prevented = true; } });
  assert.equal(prevented, true);
  assert.equal(doc.activeElement, els.cdpImg);
  const nav = ws.sent.at(-1);
  assert.equal(nav.method, "Page.navigate");
  assert.deepEqual(nav.params, { url: "https://example.com" });

  // #cdp-img keydown dispatches Input.dispatchKeyEvent.
  let imgKeyPrevented = false;
  els.cdpImg.onkeydown({ key: "x", code: "KeyX", keyCode: 88, preventDefault() { imgKeyPrevented = true; } });
  assert.equal(imgKeyPrevented, true);
  assert.equal(ws.sent.some((m) => m.method === "Input.dispatchKeyEvent" && m.params.type === "keyDown"), true);

  // Target.detachedFromTarget clears and disables all 5 controls.
  ws.receive({ method: "Target.detachedFromTarget", params: { sessionId: "s-1" } });
  assert.equal(els.input.value, "");
  assert.equal(els.input.disabled, true);
  assert.equal(els.back.disabled, true);
  assert.equal(els.forward.disabled, true);
  assert.equal(els.reload.disabled, true);
  assert.equal(els.go.disabled, true);
});

test("cockpit stale HTMX poll guard, terminate auto-detach and toast timer replacement", () => {
  const { cockpit, els, dom, sockets, timers, doc } = setupCockpit();
  cockpit.attach("job-old", "cdp", false);
  const oldWs = sockets[0];
  attachSocket(oldWs, "s-old");

  // Begin a /portal/sessions poll before attaching job-new.
  const stalePollXhr = {};
  doc.dispatchEvent({
    type: "htmx:beforeRequest",
    detail: { target: els.sessions, xhr: stalePollXhr, pathInfo: { requestPath: "/portal/sessions" } },
  });

  // Switch to job-new; stale messages from oldWs must be ignored via connToken.
  cockpit.attach("job-new", "cdp", false);
  const newWs = sockets[1];
  assert.equal(oldWs.closed, true);
  attachSocket(newWs, "s-new");
  if (oldWs.onmessage) {
    oldWs.onmessage({ data: JSON.stringify({ method: "Page.screencastFrame", sessionId: "s-old", params: { data: "STALE", sessionId: 1 } }) });
  }
  assert.equal(els.cdpImg.src, "");

  // Back-to-back toasts cancel the prior hide timer.
  newWs.receive({ method: "Page.screencastFrame", sessionId: "s-new", params: { data: "NEW", sessionId: 1 } });
  assert.equal(els.cdpImg.src, "data:image/jpeg;base64,NEW");
  const clearedBeforeSecondToast = timers.cleared.length;
  const firstToastTimerId = Array.from(timers.scheduled.keys()).at(-1);
  newWs.receive({ method: "Target.detachedFromTarget", params: { sessionId: "s-new" } });
  assert.ok(timers.cleared.includes(firstToastTimerId), "second toast must cancel prior toast timer");
  assert.ok(timers.cleared.length > clearedBeforeSecondToast);

  // Start another stale poll before attaching job-final.
  const stalePoll2 = {};
  doc.dispatchEvent({
    type: "htmx:beforeRequest",
    detail: { target: els.sessions, xhr: stalePoll2, pathInfo: { requestPath: "/portal/sessions" } },
  });
  cockpit.attach("job-final", "cdp", false);
  const finalWs = sockets[2];
  attachSocket(finalWs, "s-final");

  // Stale poll swap omits job-final -> must NOT detach.
  els.sessions.children = [dom.makeSessionItem("job-old", false)];
  doc.dispatchEvent({
    type: "htmx:afterSwap",
    detail: { target: els.sessions, xhr: stalePoll2 },
  });
  assert.equal(cockpit.getActiveProfile(), "job-final");
  assert.equal(els.activeViewport.style.display, "flex");

  // POST /portal/terminate swap omitting job-final -> MUST detach and reset everything.
  const termXhr = {};
  doc.dispatchEvent({
    type: "htmx:beforeRequest",
    detail: { target: els.sessions, xhr: termXhr, pathInfo: { requestPath: "/portal/terminate?id=job-final" } },
  });
  els.sessions.children = [];
  doc.dispatchEvent({
    type: "htmx:afterSwap",
    detail: { target: els.sessions, xhr: termXhr },
  });
  assert.equal(cockpit.getActiveProfile(), null);
  assert.equal(finalWs.closed, true);
  assert.equal(els.activeViewport.style.display, "none");
  assert.equal(els.empty.style.display, "flex");
  assert.equal(els.profileLabel.textContent, "");
  assert.equal(els.endpointUrl.textContent, "");
  assert.equal(els.cdpImg.src, "");
  assert.equal(els.vncDisplay.innerHTML, "");
  assert.equal(els.input.value, "");
  assert.equal(els.input.disabled, true);
  assert.equal(els.back.disabled, true);
  assert.equal(els.forward.disabled, true);
  assert.equal(els.reload.disabled, true);
  assert.equal(els.go.disabled, true);
});

test("cdp_viewer wires nav controls, focus transfer, history updates and detach reset", () => {
  const { els, sockets, doc } = setupViewer("?id=job-42");
  assert.equal(sockets.length, 1);
  assert.equal(sockets[0].url, "ws://localhost:8080/v1/browsers/job-42:connect");

  const ws = sockets[0];
  const histCmd = attachSocket(ws, "s-v1");
  assert.equal(els.reload.disabled, false);
  assert.equal(els.input.disabled, false);
  assert.equal(els.go.disabled, false);

  ws.receive({
    id: histCmd.id,
    result: {
      currentIndex: 1,
      entries: [
        { id: 1, url: "https://a.test" },
        { id: 2, url: "https://b.test" },
      ],
    },
  });
  assert.equal(els.input.value, "https://b.test");
  assert.equal(els.back.disabled, false);
  assert.equal(els.forward.disabled, true);

  els.input.focus();
  els.input.value = "  example.org ";
  ws.receive({ method: "Page.navigatedWithinDocument", sessionId: "s-v1", params: {} });
  const h2 = ws.sent.at(-1);
  ws.receive({ id: h2.id, result: { currentIndex: 0, entries: [{ id: 1, url: "https://overwrite.test" }] } });
  assert.equal(els.input.value, "  example.org ");

  els.form.onsubmit({ preventDefault() {} });
  assert.equal(doc.activeElement, els.cdpImg);
  assert.equal(ws.sent.at(-1).method, "Page.navigate");
  assert.deepEqual(ws.sent.at(-1).params, { url: "https://example.org" });

  els.back.onclick();
  assert.equal(ws.sent.at(-1).method, "Page.getNavigationHistory");
  els.forward.onclick();
  assert.equal(ws.sent.at(-1).method, "Page.getNavigationHistory");
  els.reload.onclick();
  assert.equal(ws.sent.at(-1).method, "Page.reload");

  ws.receive({ method: "Target.detachedFromTarget", params: { sessionId: "s-v1" } });
  assert.equal(els.input.value, "");
  assert.equal(els.input.disabled, true);
  assert.equal(els.back.disabled, true);
  assert.equal(els.forward.disabled, true);
  assert.equal(els.reload.disabled, true);
  assert.equal(els.go.disabled, true);
});
