// Cockpit Client Orchestrator - Surf Browser Farm
window.cockpit = (function () {
  let activeProfile = null;
  let activeMode = "cdp"; // 'cdp' or 'vnc'
  let rfb = null;
  let cdpWs = null;
  let cdpMsgId = 1;
  let cdpSessionId = null;
  let cdpPending = new Map();
  let cdpCreateTried = false;

  function showToast(message) {
    const toast = document.getElementById("toast");
    if (!toast) return;
    toast.textContent = message;
    toast.classList.add("show");
    setTimeout(() => {
      toast.classList.remove("show");
    }, 2800);
  }

  function getWsBaseUrl(profileId, method) {
    const host = window.location.host;
    const wsProto = window.location.protocol === "https:" ? "wss:" : "ws:";
    return `${wsProto}//${host}/v1/browsers/${profileId}:${method}`;
  }

  function cleanupStreams() {
    cdpSessionId = null;
    cdpPending.clear();
    cdpCreateTried = false;

    if (rfb) {
      try {
        rfb.disconnect();
      } catch (e) {
        console.warn("Error disconnecting VNC:", e);
      }
      rfb = null;
    }

    if (cdpWs) {
      try {
        cdpWs.close();
      } catch (e) {
        console.warn("Error closing CDP socket:", e);
      }
      cdpWs = null;
    }

    const vncDisplay = document.getElementById("vnc-display");
    if (vncDisplay) vncDisplay.innerHTML = "";

    const cdpImg = document.getElementById("cdp-img");
    if (cdpImg) cdpImg.src = "";
  }

  function showVncUnavailable(reason) {
    const vncWrapper = document.getElementById("vnc-display");
    if (!vncWrapper) return;
    vncWrapper.innerHTML = `
      <div style="color: #9ca3af; font-size: 13px; text-align: center; padding: 48px 20px; line-height: 1.6; max-width: 420px; margin: 0 auto;">
        <div style="color: #f3f4f6; font-size: 15px; font-weight: 600; margin-bottom: 8px;">Desktop View Unavailable</div>
        <div>${reason || "The desktop server (wayvnc) is not running on port 5900."}</div>
        <div style="color: #6b7280; font-size: 12px; margin-top: 6px;">Desktop view requires the full container environment. Use Page View for direct browser control.</div>
        <button class="btn-primary" style="margin-top: 18px; width: auto; padding: 8px 20px;" onclick="cockpit.switchMode('cdp')">
          Switch to Page View
        </button>
      </div>`;
  }

  function connectVNC(retryCount = 0) {
    const vncWrapper = document.getElementById("vnc-display");
    const cdpWrapper = document.getElementById("cdp-canvas-wrapper");
    if (!vncWrapper || !cdpWrapper) return;

    vncWrapper.style.display = "flex";
    cdpWrapper.style.display = "none";
    vncWrapper.innerHTML = '<div style="color: #9ca3af; font-size: 13px;">Connecting desktop stream...</div>';

    if (!window.RFB) {
      if (retryCount >= 8) {
        showVncUnavailable("Desktop client module could not be loaded.");
        return;
      }
      setTimeout(() => connectVNC(retryCount + 1), 100);
      return;
    }

    const wsUrl = getWsBaseUrl(activeProfile, "vnc");
    vncWrapper.innerHTML = "";

    try {
      rfb = new window.RFB(vncWrapper, wsUrl, {
        credentials: { password: "" }
      });

      rfb.scaleViewport = true;
      rfb.resizeSession = true;

      let connected = false;
      const connTimer = setTimeout(() => {
        if (!connected && activeProfile && activeMode === "vnc") {
          showVncUnavailable("Desktop view connection timed out. The wayvnc server is not active on this host.");
        }
      }, 2500);

      rfb.addEventListener("connect", () => {
        connected = true;
        clearTimeout(connTimer);
        showToast(`Connected to ${activeProfile} (Desktop)`);
      });

      rfb.addEventListener("disconnect", (e) => {
        clearTimeout(connTimer);
        if (activeProfile && activeMode === "vnc") {
          showVncUnavailable(e && e.detail && e.detail.clean ? "Desktop session disconnected." : "Desktop view connection closed (wayvnc server not reachable).");
        }
      });
    } catch (err) {
      console.error("VNC connection error:", err);
      showVncUnavailable(`Failed to initialize desktop view: ${err.message}`);
    }
  }

  function sendCdpCommand(method, params, opts) {
    const options = opts || {};
    if (options.sessionScoped && !cdpSessionId) {
      return;
    }
    if (!cdpWs || cdpWs.readyState !== WebSocket.OPEN) {
      return;
    }
    const id = cdpMsgId++;
    const payload = {
      id: id,
      method: method,
      params: params || {}
    };
    if (options.sessionScoped) {
      payload.sessionId = cdpSessionId;
    }
    if (options.onReply) {
      cdpPending.set(id, options.onReply);
    }
    cdpWs.send(JSON.stringify(payload));
  }

  function startPageScreencast(cdpImg) {
    sendCdpCommand("Page.enable", {}, { sessionScoped: true });
    sendCdpCommand("Page.startScreencast", {
      format: "jpeg",
      quality: 80,
      maxWidth: 1280,
      maxHeight: 720
    }, { sessionScoped: true });
    cdpImg.focus();
  }

  function attachPageTarget(targetId, cdpImg) {
    sendCdpCommand("Target.attachToTarget", {
      targetId: targetId,
      flatten: true
    }, {
      onReply: (msg) => {
        if (msg.error || !msg.result || !msg.result.sessionId) {
          createAndAttachTarget(cdpImg);
          return;
        }
        cdpSessionId = msg.result.sessionId;
        showToast(`Connected to ${activeProfile}`);
        startPageScreencast(cdpImg);
      }
    });
  }

  function createAndAttachTarget(cdpImg) {
    if (cdpCreateTried) {
      showToast(`Failed to attach page target for ${activeProfile}`);
      return;
    }
    cdpCreateTried = true;
    sendCdpCommand("Target.createTarget", { url: "about:blank" }, {
      onReply: (msg) => {
        if (msg.error || !msg.result || !msg.result.targetId) {
          showToast(`Failed to create page target for ${activeProfile}`);
          return;
        }
        attachPageTarget(msg.result.targetId, cdpImg);
      }
    });
  }

  function connectCDP() {
    const vncWrapper = document.getElementById("vnc-display");
    const cdpWrapper = document.getElementById("cdp-canvas-wrapper");
    const cdpImg = document.getElementById("cdp-img");
    if (!vncWrapper || !cdpWrapper || !cdpImg) return;

    vncWrapper.style.display = "none";
    cdpWrapper.style.display = "flex";
    cdpSessionId = null;
    cdpPending.clear();
    cdpCreateTried = false;

    const wsUrl = getWsBaseUrl(activeProfile, "connect");

    try {
      cdpWs = new WebSocket(wsUrl);

      cdpWs.onopen = () => {
        sendCdpCommand("Target.getTargets", {}, {
          onReply: (msg) => {
            if (msg.error || !msg.result || !Array.isArray(msg.result.targetInfos)) {
              createAndAttachTarget(cdpImg);
              return;
            }
            const page = msg.result.targetInfos.find((t) => t.type === "page");
            if (page && page.targetId) {
              attachPageTarget(page.targetId, cdpImg);
            } else {
              createAndAttachTarget(cdpImg);
            }
          }
        });
      };

      cdpWs.onmessage = (event) => {
        try {
          const msg = JSON.parse(event.data);
          if (msg.id && cdpPending.has(msg.id)) {
            const cb = cdpPending.get(msg.id);
            cdpPending.delete(msg.id);
            cb(msg);
            return;
          }
          if (msg.method === "Target.detachedFromTarget" && msg.params && msg.params.sessionId === cdpSessionId) {
            cdpSessionId = null;
            showToast(`Page target detached for ${activeProfile}`);
            return;
          }
          if (msg.method === "Page.screencastFrame" && msg.sessionId === cdpSessionId) {
            cdpImg.src = "data:image/jpeg;base64," + msg.params.data;
            sendCdpCommand("Page.screencastFrameAck", {
              sessionId: msg.params.sessionId
            }, { sessionScoped: true });
          }
        } catch (e) {
          console.error("CDP frame error:", e);
        }
      };

      cdpWs.onclose = () => {
        cdpSessionId = null;
        cdpPending.clear();
        if (activeProfile && activeMode === "cdp") {
          showToast(`Session ${activeProfile} disconnected`);
        }
      };

      setupCdpInputHandlers(cdpImg);
    } catch (err) {
      console.error("CDP connection error:", err);
    }
  }

  function setupCdpInputHandlers(imgEl) {
    imgEl.tabIndex = 0;

    imgEl.onmousedown = (e) => {
      if (!cdpSessionId || !imgEl.naturalWidth || !imgEl.naturalHeight) return;
      const rect = imgEl.getBoundingClientRect();
      const x = Math.round((e.clientX - rect.left) * (imgEl.naturalWidth / rect.width));
      const y = Math.round((e.clientY - rect.top) * (imgEl.naturalHeight / rect.height));

      let button = "left";
      if (e.button === 1) button = "middle";
      if (e.button === 2) button = "right";

      sendCdpCommand("Input.dispatchMouseEvent", {
        type: "mousePressed",
        x: x,
        y: y,
        button: button,
        clickCount: 1
      }, { sessionScoped: true });
    };

    imgEl.onmouseup = (e) => {
      if (!cdpSessionId || !imgEl.naturalWidth || !imgEl.naturalHeight) return;
      const rect = imgEl.getBoundingClientRect();
      const x = Math.round((e.clientX - rect.left) * (imgEl.naturalWidth / rect.width));
      const y = Math.round((e.clientY - rect.top) * (imgEl.naturalHeight / rect.height));

      let button = "left";
      if (e.button === 1) button = "middle";
      if (e.button === 2) button = "right";

      sendCdpCommand("Input.dispatchMouseEvent", {
        type: "mouseReleased",
        x: x,
        y: y,
        button: button
      }, { sessionScoped: true });
    };

    imgEl.onmousemove = (e) => {
      if (!cdpSessionId || !imgEl.naturalWidth || !imgEl.naturalHeight) return;
      const rect = imgEl.getBoundingClientRect();
      const x = Math.round((e.clientX - rect.left) * (imgEl.naturalWidth / rect.width));
      const y = Math.round((e.clientY - rect.top) * (imgEl.naturalHeight / rect.height));

      sendCdpCommand("Input.dispatchMouseEvent", {
        type: "mouseMoved",
        x: x,
        y: y
      }, { sessionScoped: true });
    };

    imgEl.onkeydown = (e) => {
      if (!cdpSessionId) return;
      sendCdpCommand("Input.dispatchKeyEvent", {
        type: "keyDown",
        key: e.key,
        code: e.code,
        windowsVirtualKeyCode: e.keyCode
      }, { sessionScoped: true });
      if (e.key.length === 1) {
        sendCdpCommand("Input.dispatchKeyEvent", {
          type: "char",
          text: e.key
        }, { sessionScoped: true });
      }
      e.preventDefault();
    };

    imgEl.onkeyup = (e) => {
      if (!cdpSessionId) return;
      sendCdpCommand("Input.dispatchKeyEvent", {
        type: "keyUp",
        key: e.key,
        code: e.code,
        windowsVirtualKeyCode: e.keyCode
      }, { sessionScoped: true });
      e.preventDefault();
    };
  }

  function attach(profileId, mode) {
    if (!profileId) return;

    activeProfile = profileId;
    activeMode = mode || "cdp";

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
      if (el.getAttribute("data-id") === profileId) {
        el.classList.add("active");
      } else {
        el.classList.remove("active");
      }
    });
  }

  function detach() {
    cleanupStreams();
    activeProfile = null;

    const emptyState = document.getElementById("empty-state");
    const activeView = document.getElementById("active-viewport");
    if (emptyState) emptyState.style.display = "block";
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

  return {
    attach,
    switchMode,
    detach,
    toggleFullscreen,
    copyEndpoint,
    onLaunch,
    onProfileSelectChange,
    onNewProfileInput,
    getActiveProfile: () => activeProfile,
  };
})();
