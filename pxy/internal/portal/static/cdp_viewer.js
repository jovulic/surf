(function () {
  const urlParams = new URLSearchParams(window.location.search);
  const profileId = urlParams.get("id");
  const logEl = document.getElementById("log");
  const cdpImg = document.getElementById("cdp-img");
  const titleEl = document.getElementById("title");

  if (!profileId) {
    logEl.textContent = "Error: Missing ?id= query parameter in URL";
    return;
  }

  titleEl.textContent = `Page View (CDP) - ${profileId}`;

  const host = window.location.host;
  const wsProto = window.location.protocol === "https:" ? "wss:" : "ws:";
  const wsUrl = `${wsProto}//${host}/v1/browsers/${profileId}:connect`;

  let ws = null;
  let msgId = 1;
  let cdpSessionId = null;
  let pending = new Map();
  let createTried = false;

  function log(msg) {
    logEl.textContent = "Log: " + msg;
    console.log(msg);
  }

  function sendCommand(method, params, opts) {
    const options = opts || {};
    if (options.sessionScoped && !cdpSessionId) return;
    if (!ws || ws.readyState !== WebSocket.OPEN) return;

    const id = msgId++;
    const payload = {
      id: id,
      method: method,
      params: params || {}
    };
    if (options.sessionScoped) {
      payload.sessionId = cdpSessionId;
    }
    if (options.onReply) {
      pending.set(id, options.onReply);
    }
    ws.send(JSON.stringify(payload));
  }

  function startScreencast() {
    sendCommand("Page.enable", {}, { sessionScoped: true });
    sendCommand("Page.startScreencast", {
      format: "jpeg",
      quality: 75,
      maxWidth: 1280,
      maxHeight: 720
    }, { sessionScoped: true });
    cdpImg.focus();
  }

  function attachTarget(targetId) {
    sendCommand("Target.attachToTarget", {
      targetId: targetId,
      flatten: true
    }, {
      onReply: (msg) => {
        if (msg.error || !msg.result || !msg.result.sessionId) {
          createAndAttachTarget();
          return;
        }
        cdpSessionId = msg.result.sessionId;
        log("Attached to page target. Starting CDP screencast...");
        startScreencast();
      }
    });
  }

  function createAndAttachTarget() {
    if (createTried) {
      log("Error: Failed to attach or create a page target.");
      return;
    }
    createTried = true;
    sendCommand("Target.createTarget", { url: "about:blank" }, {
      onReply: (msg) => {
        if (msg.error || !msg.result || !msg.result.targetId) {
          log("Error: Target.createTarget failed.");
          return;
        }
        attachTarget(msg.result.targetId);
      }
    });
  }

  try {
    ws = new WebSocket(wsUrl);

    ws.onopen = () => {
      cdpSessionId = null;
      pending.clear();
      createTried = false;
      log("WebSocket connected. Locating page target...");
      sendCommand("Target.getTargets", {}, {
        onReply: (msg) => {
          if (msg.error || !msg.result || !Array.isArray(msg.result.targetInfos)) {
            createAndAttachTarget();
            return;
          }
          const page = msg.result.targetInfos.find((t) => t.type === "page");
          if (page && page.targetId) {
            attachTarget(page.targetId);
          } else {
            createAndAttachTarget();
          }
        }
      });
    };

    ws.onmessage = (event) => {
      const msg = JSON.parse(event.data);
      if (msg.id && pending.has(msg.id)) {
        const cb = pending.get(msg.id);
        pending.delete(msg.id);
        cb(msg);
        return;
      }
      if (msg.method === "Target.detachedFromTarget" && msg.params && msg.params.sessionId === cdpSessionId) {
        cdpSessionId = null;
        log("Page target detached.");
        return;
      }
      if (msg.method === "Page.screencastFrame" && msg.sessionId === cdpSessionId) {
        const data = msg.params.data;
        const frameSessionId = msg.params.sessionId;

        cdpImg.src = "data:image/jpeg;base64," + data;
        sendCommand("Page.screencastFrameAck", { sessionId: frameSessionId }, { sessionScoped: true });
      }
    };

    ws.onclose = () => {
      cdpSessionId = null;
      pending.clear();
      log("WebSocket connection closed.");
    };

    ws.onerror = (err) => {
      log("WebSocket error: " + (err && err.message ? err.message : "unknown"));
    };
  } catch (e) {
    log("Failed to connect: " + e.message);
  }

  function handleMouse(type, e) {
    if (!cdpSessionId || !ws || ws.readyState !== WebSocket.OPEN) return;

    const rect = cdpImg.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;

    const scaleX = cdpImg.naturalWidth ? (cdpImg.naturalWidth / rect.width) : 1;
    const scaleY = cdpImg.naturalHeight ? (cdpImg.naturalHeight / rect.height) : 1;

    const scaledX = Math.round(x * scaleX);
    const scaledY = Math.round(y * scaleY);

    let button = "left";
    if (e.button === 1) button = "middle";
    if (e.button === 2) button = "right";

    sendCommand("Input.dispatchMouseEvent", {
      type: type,
      x: scaledX,
      y: scaledY,
      button: button,
      clickCount: (type === "mousePressed") ? 1 : 0
    }, { sessionScoped: true });

    e.preventDefault();
  }

  cdpImg.addEventListener("mousemove", (e) => handleMouse("mouseMoved", e));
  cdpImg.addEventListener("mousedown", (e) => handleMouse("mousePressed", e));
  cdpImg.addEventListener("mouseup", (e) => handleMouse("mouseReleased", e));
  cdpImg.addEventListener("contextmenu", (e) => e.preventDefault());

  cdpImg.addEventListener("keydown", (e) => {
    if (!cdpSessionId || !ws || ws.readyState !== WebSocket.OPEN) return;
    sendCommand("Input.dispatchKeyEvent", {
      type: "rawKeyDown",
      key: e.key,
      code: e.code,
      windowsVirtualKeyCode: e.keyCode,
      text: (e.key.length === 1) ? e.key : "",
      unmodifiedText: (e.key.length === 1) ? e.key : ""
    }, { sessionScoped: true });
    e.preventDefault();
  });

  cdpImg.addEventListener("keyup", (e) => {
    if (!cdpSessionId || !ws || ws.readyState !== WebSocket.OPEN) return;
    sendCommand("Input.dispatchKeyEvent", {
      type: "keyUp",
      key: e.key,
      code: e.code,
      windowsVirtualKeyCode: e.keyCode
    }, { sessionScoped: true });
    e.preventDefault();
  });
})();
