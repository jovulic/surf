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

  function log(msg) {
    logEl.textContent = "Log: " + msg;
    console.log(msg);
  }

  function sendCommand(method, params) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({
        id: msgId++,
        method: method,
        params: params
      }));
    }
  }

  try {
    ws = new WebSocket(wsUrl);

    ws.onopen = () => {
      log("WebSocket connected. Starting CDP screencast...");
      sendCommand("Page.enable", {});
      sendCommand("Page.startScreencast", {
        format: "jpeg",
        quality: 75,
        maxWidth: 1280,
        maxHeight: 720
      });
      cdpImg.focus();
    };

    ws.onmessage = (event) => {
      const msg = JSON.parse(event.data);
      if (msg.method === "Page.screencastFrame") {
        const data = msg.params.data;
        const sessionId = msg.params.sessionId;

        cdpImg.src = "data:image/jpeg;base64," + data;
        sendCommand("Page.screencastFrameAck", { sessionId: sessionId });
      }
    };

    ws.onclose = () => {
      log("WebSocket connection closed.");
    };

    ws.onerror = (err) => {
      log("WebSocket error: " + err.message);
    };
  } catch (e) {
    log("Failed to connect: " + e.message);
  }

  // Inputs
  function handleMouse(type, e) {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;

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
    });

    e.preventDefault();
  }

  cdpImg.addEventListener("mousemove", (e) => handleMouse("mouseMoved", e));
  cdpImg.addEventListener("mousedown", (e) => handleMouse("mousePressed", e));
  cdpImg.addEventListener("mouseup", (e) => handleMouse("mouseReleased", e));
  cdpImg.addEventListener("contextmenu", (e) => e.preventDefault());

  cdpImg.addEventListener("keydown", (e) => {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    sendCommand("Input.dispatchKeyEvent", {
      type: "rawKeyDown",
      key: e.key,
      code: e.code,
      windowsVirtualKeyCode: e.keyCode,
      text: (e.key.length === 1) ? e.key : "",
      unmodifiedText: (e.key.length === 1) ? e.key : ""
    });
    e.preventDefault();
  });

  cdpImg.addEventListener("keyup", (e) => {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    sendCommand("Input.dispatchKeyEvent", {
      type: "keyUp",
      key: e.key,
      code: e.code,
      windowsVirtualKeyCode: e.keyCode
    });
    e.preventDefault();
  });

})();
