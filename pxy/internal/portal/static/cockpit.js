// Cockpit Client Orchestrator - Surf Browser Farm
window.cockpit = (function () {
  let activeProfile = null;
  let activeHeadless = false;
  let activeMode = "cdp"; // 'cdp' or 'vnc'
  let rfb = null;
  let cdpClient = null;
  let connToken = 0;
  let vncConnTimer = null;
  let toastTimer = null;
  let attachSeq = 0;
  const pollMetaByXhr = new WeakMap();

  function showToast(message) {
    const toast = document.getElementById("toast");
    if (!toast) return;
    if (toastTimer) {
      clearTimeout(toastTimer);
      toastTimer = null;
    }
    toast.textContent = message;
    toast.classList.add("show");
    toastTimer = setTimeout(() => {
      toast.classList.remove("show");
      toastTimer = null;
    }, 2800);
  }

  function getWsBaseUrl(profileId, method) {
    const host = window.location.host;
    const wsProto = window.location.protocol === "https:" ? "wss:" : "ws:";
    return `${wsProto}//${host}/v1/browsers/${profileId}:${method}`;
  }

  function getNavElements() {
    return {
      bar: document.getElementById("cdp-nav-bar"),
      back: document.getElementById("cdp-back"),
      forward: document.getElementById("cdp-forward"),
      reload: document.getElementById("cdp-reload"),
      form: document.getElementById("cdp-url-form"),
      input: document.getElementById("cdp-url-input"),
      go: document.getElementById("cdp-go")
    };
  }

  function resetNavBar() {
    const nav = getNavElements();
    if (nav.back) nav.back.disabled = true;
    if (nav.forward) nav.forward.disabled = true;
    if (nav.reload) nav.reload.disabled = true;
    if (nav.input) {
      nav.input.value = "";
      nav.input.disabled = true;
    }
    if (nav.go) nav.go.disabled = true;
  }

  function setNavReady() {
    const nav = getNavElements();
    if (nav.reload) nav.reload.disabled = false;
    if (nav.input) nav.input.disabled = false;
    if (nav.go) nav.go.disabled = false;
  }

  function setNavBarVisible(visible) {
    const nav = getNavElements();
    if (nav.bar) {
      nav.bar.style.display = visible ? "flex" : "none";
    }
  }

  function findSessionItem(sessionId) {
    const container = document.getElementById("sessions-container");
    if (!container || !sessionId) return null;
    const items = container.querySelectorAll(".session-item");
    for (const el of items) {
      if (el.getAttribute("data-id") === sessionId) {
        return el;
      }
    }
    return null;
  }

  function cleanupStreams() {
    connToken++;

    if (vncConnTimer) {
      clearTimeout(vncConnTimer);
      vncConnTimer = null;
    }

    if (rfb) {
      const currentRfb = rfb;
      rfb = null;
      try {
        currentRfb.disconnect();
      } catch (e) {
        console.warn("Error disconnecting VNC:", e);
      }
    }

    if (cdpClient) {
      const currentClient = cdpClient;
      cdpClient = null;
      try {
        currentClient.close();
      } catch (e) {
        console.warn("Error closing CDP client:", e);
      }
    }

    resetNavBar();

    const vncDisplay = document.getElementById("vnc-display");
    if (vncDisplay) vncDisplay.innerHTML = "";

    const cdpImg = document.getElementById("cdp-img");
    if (cdpImg) {
      cdpImg.src = "";
      cdpImg.onmousedown = null;
      cdpImg.onmouseup = null;
      cdpImg.onmousemove = null;
      cdpImg.onkeydown = null;
      cdpImg.onkeyup = null;
    }
  }

  function showVncUnavailable(reason, detail) {
    const vncWrapper = document.getElementById("vnc-display");
    if (!vncWrapper) return;
    vncWrapper.innerHTML = "";

    const box = document.createElement("div");
    box.style.cssText = "color: #9ca3af; font-size: 13px; text-align: center; padding: 48px 20px; line-height: 1.6; max-width: 440px; margin: 0 auto;";

    const heading = document.createElement("div");
    heading.style.cssText = "color: #f3f4f6; font-size: 15px; font-weight: 600; margin-bottom: 8px;";
    heading.textContent = "Desktop View Unavailable";

    const msg = document.createElement("div");
    msg.textContent = reason || "The desktop server (wayvnc) is not running on port 5900.";

    const sub = document.createElement("div");
    sub.style.cssText = "color: var(--text-muted); font-size: 12px; margin-top: 6px;";
    sub.textContent = detail || "Desktop view requires the full container environment. Use Page View for direct browser control.";

    const btn = document.createElement("button");
    btn.className = "btn-primary";
    btn.style.cssText = "margin-top: 18px; width: auto; padding: 8px 20px;";
    btn.textContent = "Switch to Page View";
    btn.onclick = () => switchMode("cdp");

    box.appendChild(heading);
    box.appendChild(msg);
    box.appendChild(sub);
    box.appendChild(btn);
    vncWrapper.appendChild(box);
  }

  function connectVNC() {
    const token = connToken;
    const targetSession = activeProfile;
    const vncWrapper = document.getElementById("vnc-display");
    const cdpWrapper = document.getElementById("cdp-canvas-wrapper");
    if (!vncWrapper || !cdpWrapper || !targetSession) return;

    setNavBarVisible(false);
    vncWrapper.style.display = "flex";
    cdpWrapper.style.display = "none";

    if (activeHeadless) {
      showVncUnavailable(
        "This session is running in headless mode (409 Conflict).",
        "Desktop View requires a headful session. Start a session with Headless mode unchecked, or use Page View for direct browser control."
      );
      return;
    }

    vncWrapper.innerHTML = '<div style="color: #9ca3af; font-size: 13px;">Connecting desktop stream...</div>';

    const loadRfb = window.RFB
      ? Promise.resolve(window.RFB)
      : import("/portal/static/novnc/core/rfb.js").then((mod) => {
          window.RFB = mod.default || mod;
          return window.RFB;
        });

    loadRfb.then((RFB) => {
      if (token !== connToken || activeProfile !== targetSession || activeMode !== "vnc") {
        return;
      }
      if (!RFB) {
        showVncUnavailable("Desktop client module could not be loaded.");
        return;
      }

      const wsUrl = getWsBaseUrl(targetSession, "vnc");
      vncWrapper.innerHTML = "";

      try {
        const instance = new RFB(vncWrapper, wsUrl, {
          credentials: { password: "" }
        });
        rfb = instance;
        instance.scaleViewport = true;
        instance.resizeSession = true;

        let connected = false;
        vncConnTimer = setTimeout(() => {
          vncConnTimer = null;
          if (token === connToken && !connected && activeProfile === targetSession && activeMode === "vnc") {
            showVncUnavailable("Desktop view connection timed out. The wayvnc server is not active on this host.");
          }
        }, 2500);

        instance.addEventListener("connect", () => {
          if (token !== connToken) return;
          connected = true;
          if (vncConnTimer) {
            clearTimeout(vncConnTimer);
            vncConnTimer = null;
          }
          showToast(`Connected to ${targetSession} (Desktop)`);
        });

        instance.addEventListener("disconnect", (e) => {
          if (token !== connToken) return;
          if (vncConnTimer) {
            clearTimeout(vncConnTimer);
            vncConnTimer = null;
          }
          if (activeProfile === targetSession && activeMode === "vnc") {
            showVncUnavailable(e && e.detail && e.detail.clean ? "Desktop session disconnected." : "Desktop view connection closed (wayvnc server not reachable).");
          }
        });
      } catch (err) {
        console.error("VNC connection error:", err);
        showVncUnavailable(`Failed to initialize desktop view: ${err.message}`);
      }
    }).catch((err) => {
      if (token !== connToken || activeProfile !== targetSession || activeMode !== "vnc") {
        return;
      }
      console.error("Failed to load noVNC module:", err);
      showVncUnavailable("Desktop client module could not be loaded.");
    });
  }

  function setupCdpInputHandlers(imgEl, client, token) {
    imgEl.tabIndex = 0;

    imgEl.onmousedown = (e) => {
      if (token !== connToken || !client.getSessionId() || !imgEl.naturalWidth || !imgEl.naturalHeight) return;
      const rect = imgEl.getBoundingClientRect();
      const x = Math.round((e.clientX - rect.left) * (imgEl.naturalWidth / rect.width));
      const y = Math.round((e.clientY - rect.top) * (imgEl.naturalHeight / rect.height));

      let button = "left";
      if (e.button === 1) button = "middle";
      if (e.button === 2) button = "right";

      client.sendCommand("Input.dispatchMouseEvent", {
        type: "mousePressed",
        x: x,
        y: y,
        button: button,
        clickCount: 1
      }, { sessionScoped: true });
    };

    imgEl.onmouseup = (e) => {
      if (token !== connToken || !client.getSessionId() || !imgEl.naturalWidth || !imgEl.naturalHeight) return;
      const rect = imgEl.getBoundingClientRect();
      const x = Math.round((e.clientX - rect.left) * (imgEl.naturalWidth / rect.width));
      const y = Math.round((e.clientY - rect.top) * (imgEl.naturalHeight / rect.height));

      let button = "left";
      if (e.button === 1) button = "middle";
      if (e.button === 2) button = "right";

      client.sendCommand("Input.dispatchMouseEvent", {
        type: "mouseReleased",
        x: x,
        y: y,
        button: button
      }, { sessionScoped: true });
    };

    imgEl.onmousemove = (e) => {
      if (token !== connToken || !client.getSessionId() || !imgEl.naturalWidth || !imgEl.naturalHeight) return;
      const rect = imgEl.getBoundingClientRect();
      const x = Math.round((e.clientX - rect.left) * (imgEl.naturalWidth / rect.width));
      const y = Math.round((e.clientY - rect.top) * (imgEl.naturalHeight / rect.height));

      client.sendCommand("Input.dispatchMouseEvent", {
        type: "mouseMoved",
        x: x,
        y: y
      }, { sessionScoped: true });
    };

    imgEl.onkeydown = (e) => {
      if (token !== connToken || !client.getSessionId()) return;
      client.sendCommand("Input.dispatchKeyEvent", {
        type: "keyDown",
        key: e.key,
        code: e.code,
        windowsVirtualKeyCode: e.keyCode
      }, { sessionScoped: true });
      if (e.key.length === 1) {
        client.sendCommand("Input.dispatchKeyEvent", {
          type: "char",
          text: e.key
        }, { sessionScoped: true });
      }
      e.preventDefault();
    };

    imgEl.onkeyup = (e) => {
      if (token !== connToken || !client.getSessionId()) return;
      client.sendCommand("Input.dispatchKeyEvent", {
        type: "keyUp",
        key: e.key,
        code: e.code,
        windowsVirtualKeyCode: e.keyCode
      }, { sessionScoped: true });
      e.preventDefault();
    };
  }

  function connectCDP() {
    const token = connToken;
    const targetSession = activeProfile;
    const vncWrapper = document.getElementById("vnc-display");
    const cdpWrapper = document.getElementById("cdp-canvas-wrapper");
    const cdpImg = document.getElementById("cdp-img");
    if (!vncWrapper || !cdpWrapper || !cdpImg || !targetSession) return;

    setNavBarVisible(true);
    resetNavBar();
    vncWrapper.style.display = "none";
    cdpWrapper.style.display = "flex";

    if (!window.SurfCdpClient) {
      showToast("CDP client module failed to load");
      return;
    }

    const wsUrl = getWsBaseUrl(targetSession, "connect");
    const nav = getNavElements();

    const client = window.SurfCdpClient.createCdpClient({
      wsUrl: wsUrl,
      quality: 80,
      onAttached: () => {
        if (token !== connToken) return;
        setNavReady();
        showToast(`Connected to ${targetSession}`);
        cdpImg.focus();
      },
      onHistoryUpdate: (info) => {
        if (token !== connToken) return;
        if (nav.back) nav.back.disabled = !info.canGoBack;
        if (nav.forward) nav.forward.disabled = !info.canGoForward;
        if (nav.input && document.activeElement !== nav.input) {
          nav.input.value = info.url || "";
        }
      },
      onFrame: (data) => {
        if (token !== connToken) return;
        cdpImg.src = "data:image/jpeg;base64," + data;
      },
      onDetached: () => {
        if (token !== connToken) return;
        resetNavBar();
        showToast(`Page target detached for ${targetSession}`);
      },
      onClose: () => {
        if (token !== connToken) return;
        resetNavBar();
        if (activeProfile === targetSession && activeMode === "cdp") {
          showToast(`Session ${targetSession} disconnected`);
        }
      },
      onError: (msg) => {
        if (token !== connToken) return;
        showToast(msg);
      }
    });

    cdpClient = client;

    if (nav.back) {
      nav.back.onclick = () => {
        if (token === connToken) client.goHistory(-1);
      };
    }
    if (nav.forward) {
      nav.forward.onclick = () => {
        if (token === connToken) client.goHistory(1);
      };
    }
    if (nav.reload) {
      nav.reload.onclick = () => {
        if (token === connToken) client.reload();
      };
    }
    if (nav.form) {
      nav.form.onsubmit = (e) => {
        e.preventDefault();
        if (token !== connToken || !nav.input) return;
        const normalized = window.SurfCdpClient.normalizeUrl(nav.input.value);
        if (!normalized) return;
        nav.input.blur();
        if (cdpImg) cdpImg.focus();
        client.navigate(nav.input.value);
      };
    }

    setupCdpInputHandlers(cdpImg, client, token);
  }

  function attach(profileId, mode, headless) {
    if (!profileId) return;

    attachSeq++;
    activeProfile = profileId;
    activeMode = mode || "cdp";

    if (typeof headless === "boolean") {
      activeHeadless = headless;
    } else {
      const item = findSessionItem(profileId);
      activeHeadless = item ? item.getAttribute("data-headless") === "true" : false;
    }

    cleanupStreams();

    const emptyState = document.getElementById("empty-state");
    const activeView = document.getElementById("active-viewport");
    if (emptyState) emptyState.style.display = "none";
    if (activeView) activeView.style.display = "flex";

    const profileLabel = document.getElementById("active-profile-label");
    if (profileLabel) profileLabel.textContent = activeProfile;

    const endpointUrlEl = document.getElementById("endpoint-url-text");
    if (endpointUrlEl) {
      endpointUrlEl.textContent = getWsBaseUrl(activeProfile, "connect");
    }

    updateTabButtons();

    if (activeMode === "vnc") {
      connectVNC();
    } else {
      connectCDP();
    }

    highlightActiveSession(profileId);
  }

  function switchMode(newMode) {
    if (newMode === activeMode || !activeProfile) return;
    activeMode = newMode;
    cleanupStreams();
    updateTabButtons();

    if (activeMode === "vnc") {
      connectVNC();
    } else {
      connectCDP();
    }
  }

  function updateTabButtons() {
    const tabVnc = document.getElementById("tab-vnc");
    const tabCdp = document.getElementById("tab-cdp");
    if (tabVnc && tabCdp) {
      if (activeMode === "vnc") {
        tabVnc.classList.add("active");
        tabCdp.classList.remove("active");
      } else {
        tabVnc.classList.remove("active");
        tabCdp.classList.add("active");
      }
    }
  }

  function highlightActiveSession(profileId) {
    document.querySelectorAll(".session-item").forEach((el) => {
      if (profileId && el.getAttribute("data-id") === profileId) {
        el.classList.add("active");
      } else {
        el.classList.remove("active");
      }
    });
  }

  function detach() {
    cleanupStreams();
    activeProfile = null;
    activeHeadless = false;

    const profileLabel = document.getElementById("active-profile-label");
    if (profileLabel) profileLabel.textContent = "";

    const endpointUrlEl = document.getElementById("endpoint-url-text");
    if (endpointUrlEl) endpointUrlEl.textContent = "";

    const emptyState = document.getElementById("empty-state");
    const activeView = document.getElementById("active-viewport");
    if (emptyState) emptyState.style.display = "flex";
    if (activeView) activeView.style.display = "none";

    highlightActiveSession(null);
  }

  function toggleFullscreen() {
    const screen = document.getElementById("screen-container");
    if (!screen) return;
    if (!document.fullscreenElement) {
      screen.requestFullscreen().catch((err) => {
        console.warn("Fullscreen error:", err);
      });
    } else {
      document.exitFullscreen();
    }
  }

  function copyEndpoint() {
    if (!activeProfile) {
      showToast("No active session selected");
      return;
    }
    const url = getWsBaseUrl(activeProfile, "connect");
    navigator.clipboard.writeText(url).then(() => {
      showToast("Copied CDP URL to clipboard");
    }).catch(() => {
      prompt("Copy CDP URL:", url);
    });
  }

  function onProfileSelectChange(selectEl) {
    const newGroup = document.getElementById("new-profile-group");
    const profileInput = document.getElementById("profileId");
    const newProfileInput = document.getElementById("newProfileInput");
    if (!newGroup || !profileInput) return;

    if (selectEl.value === "__new__") {
      newGroup.style.display = "block";
      profileInput.value = newProfileInput ? newProfileInput.value.trim() : "";
      if (newProfileInput) newProfileInput.focus();
    } else {
      newGroup.style.display = "none";
      profileInput.value = selectEl.value;
    }
  }

  function onNewProfileInput(inputEl) {
    const profileInput = document.getElementById("profileId");
    if (profileInput) {
      profileInput.value = inputEl.value.trim();
    }
  }

  function onLaunch(event) {
    if (event && event.detail && event.detail.xhr && event.detail.xhr.status >= 400) {
      showToast("Failed to start session: " + event.detail.xhr.responseText);
      return;
    }
    const sessionInput = document.getElementById("sessionId");
    const profileInput = document.getElementById("profileId");
    const profileSelect = document.getElementById("profileSelect");
    const newGroup = document.getElementById("new-profile-group");
    const newProfileInput = document.getElementById("newProfileInput");

    let sessionId = sessionInput ? sessionInput.value.trim() : "";
    if (!sessionId && event && event.detail && event.detail.xhr) {
      sessionId = event.detail.xhr.getResponseHeader("X-Session-ID");
    }
    if (sessionId) {
      if (sessionInput) sessionInput.value = "";
      if (profileInput) profileInput.value = "";
      if (newProfileInput) newProfileInput.value = "";
      if (profileSelect) profileSelect.value = "";
      if (newGroup) newGroup.style.display = "none";
      attach(sessionId, "cdp");
    }
  }

  document.addEventListener("htmx:beforeRequest", (event) => {
    const detail = event && event.detail;
    if (!detail || !detail.target || detail.target.id !== "sessions-container" || !detail.xhr) {
      return;
    }
    const path = (detail.pathInfo && detail.pathInfo.requestPath) || (detail.requestConfig && detail.requestConfig.path) || "";
    pollMetaByXhr.set(detail.xhr, {
      seq: attachSeq,
      isTerminate: path.startsWith("/portal/terminate")
    });
  });

  document.addEventListener("htmx:afterSwap", (event) => {
    const detail = event && event.detail;
    if (!detail || !detail.target || detail.target.id !== "sessions-container" || !activeProfile) {
      return;
    }
    const meta = detail.xhr ? pollMetaByXhr.get(detail.xhr) : null;
    if (meta && !meta.isTerminate && meta.seq < attachSeq) {
      highlightActiveSession(activeProfile);
      return;
    }
    const matched = findSessionItem(activeProfile);
    if (!matched) {
      detach();
      return;
    }
    activeHeadless = matched.getAttribute("data-headless") === "true";
    highlightActiveSession(activeProfile);
  });

  return {
    attach,
    switchMode,
    detach,
    toggleFullscreen,
    copyEndpoint,
    onLaunch,
    onProfileSelectChange,
    onNewProfileInput,
    getActiveProfile: () => activeProfile
  };
})();
