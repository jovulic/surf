(function () {
  const urlParams = new URLSearchParams(window.location.search);
  const profileId = urlParams.get("id");
  const logEl = document.getElementById("log");
  const cdpImg = document.getElementById("cdp-img");
  const titleEl = document.getElementById("title");
  const backBtn = document.getElementById("cdp-back");
  const forwardBtn = document.getElementById("cdp-forward");
  const reloadBtn = document.getElementById("cdp-reload");
  const urlForm = document.getElementById("cdp-url-form");
  const urlInput = document.getElementById("cdp-url-input");
  const goBtn = document.getElementById("cdp-go");

  function log(msg) {
    if (logEl) {
      logEl.textContent = "Log: " + msg;
    }
    console.log(msg);
  }

  function resetNavBar() {
    if (backBtn) backBtn.disabled = true;
    if (forwardBtn) forwardBtn.disabled = true;
    if (reloadBtn) reloadBtn.disabled = true;
    if (urlInput) {
      urlInput.value = "";
      urlInput.disabled = true;
    }
    if (goBtn) goBtn.disabled = true;
  }

  function setNavReady() {
    if (reloadBtn) reloadBtn.disabled = false;
    if (urlInput) urlInput.disabled = false;
    if (goBtn) goBtn.disabled = false;
  }

  resetNavBar();

  if (!profileId) {
    log("Error: Missing ?id= query parameter in URL");
    return;
  }

  if (!window.SurfCdpClient) {
    log("Error: CDP client module failed to load.");
    return;
  }

  titleEl.textContent = `Page View (CDP) - ${profileId}`;

  const host = window.location.host;
  const wsProto = window.location.protocol === "https:" ? "wss:" : "ws:";
  const wsUrl = `${wsProto}//${host}/v1/browsers/${profileId}:connect`;

  const client = window.SurfCdpClient.createCdpClient({
    wsUrl: wsUrl,
    quality: 75,
    onOpen: () => {
      log("WebSocket connected. Locating page target...");
    },
    onAttached: () => {
      setNavReady();
      log("Attached to page target. Starting CDP screencast...");
      cdpImg.focus();
    },
    onHistoryUpdate: (info) => {
      if (backBtn) backBtn.disabled = !info.canGoBack;
      if (forwardBtn) forwardBtn.disabled = !info.canGoForward;
      if (urlInput && document.activeElement !== urlInput) {
        urlInput.value = info.url || "";
      }
    },
    onFrame: (data) => {
      cdpImg.src = "data:image/jpeg;base64," + data;
    },
    onDetached: () => {
      resetNavBar();
      log("Page target detached.");
    },
    onClose: () => {
      resetNavBar();
      log("WebSocket connection closed.");
    },
    onError: (msg) => {
      log("Error: " + msg);
    }
  });

  if (backBtn) {
    backBtn.onclick = () => client.goHistory(-1);
  }
  if (forwardBtn) {
    forwardBtn.onclick = () => client.goHistory(1);
  }
  if (reloadBtn) {
    reloadBtn.onclick = () => client.reload();
  }
  if (urlForm) {
    urlForm.onsubmit = (e) => {
      e.preventDefault();
      if (!urlInput) return;
      const normalized = window.SurfCdpClient.normalizeUrl(urlInput.value);
      if (!normalized) return;
      urlInput.blur();
      if (cdpImg) cdpImg.focus();
      client.navigate(urlInput.value);
    };
  }

  function handleMouse(type, e) {
    if (!client.getSessionId() || !client.isOpen()) return;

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

    client.sendCommand("Input.dispatchMouseEvent", {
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
    if (!client.getSessionId() || !client.isOpen()) return;
    client.sendCommand("Input.dispatchKeyEvent", {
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
    if (!client.getSessionId() || !client.isOpen()) return;
    client.sendCommand("Input.dispatchKeyEvent", {
      type: "keyUp",
      key: e.key,
      code: e.code,
      windowsVirtualKeyCode: e.keyCode
    }, { sessionScoped: true });
    e.preventDefault();
  });
})();
