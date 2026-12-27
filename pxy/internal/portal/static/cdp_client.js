(function (root) {
  function normalizeUrl(raw) {
    const trimmed = String(raw || "").trim();
    if (!trimmed) {
      return "";
    }
    if (/^(https?:\/\/|about:|data:)/i.test(trimmed)) {
      return trimmed;
    }
    return `https://${trimmed}`;
  }

  function createCdpClient(opts) {
    const options = opts || {};
    const wsUrl = options.wsUrl;
    const WebSocketImpl = options.WebSocket || (typeof WebSocket !== "undefined" ? WebSocket : null);
    const OPEN_STATE = (WebSocketImpl && typeof WebSocketImpl.OPEN === "number") ? WebSocketImpl.OPEN : 1;
    const retryDelayMs = typeof options.retryDelayMs === "number" ? options.retryDelayMs : 150;

    let ws = null;
    let msgId = 1;
    let cdpSessionId = null;
    let pending = new Map();
    let createTried = false;
    let closed = false;
    let historySeq = 0;
    let historyRetryTimer = null;

    function clearHistoryRetry() {
      if (historyRetryTimer) {
        clearTimeout(historyRetryTimer);
        historyRetryTimer = null;
      }
    }

    function setSessionId(next) {
      cdpSessionId = next || null;
      if (typeof options.onSessionChange === "function") {
        options.onSessionChange(cdpSessionId);
      }
    }

    function reportError(message) {
      if (typeof options.onError === "function") {
        options.onError(message);
      }
    }

    function formatRpcError(msg) {
      if (!msg || !msg.error) {
        return "";
      }
      if (typeof msg.error === "string") {
        return msg.error;
      }
      return msg.error.message || JSON.stringify(msg.error);
    }

    function sendCommand(method, params, cmdOpts) {
      if (closed) {
        return false;
      }
      const co = cmdOpts || {};
      if (co.sessionScoped && !cdpSessionId) {
        return false;
      }
      if (!ws || ws.readyState !== OPEN_STATE) {
        return false;
      }
      const id = msgId++;
      const payload = {
        id: id,
        method: method,
        params: params || {}
      };
      if (co.sessionScoped) {
        payload.sessionId = cdpSessionId;
      }
      if (typeof co.onReply === "function") {
        pending.set(id, co.onReply);
      }
      ws.send(JSON.stringify(payload));
      return true;
    }

    function refreshHistory(retryCount = 0) {
      clearHistoryRetry();
      const expectedSessionId = cdpSessionId;
      if (!expectedSessionId) {
        return false;
      }
      const seq = ++historySeq;
      return sendCommand("Page.getNavigationHistory", {}, {
        sessionScoped: true,
        onReply: (msg) => {
          if (closed || seq !== historySeq || cdpSessionId !== expectedSessionId) {
            return;
          }
          if (msg.error) {
            const errText = formatRpcError(msg);
            if (/Not attached to an active page/i.test(errText) && retryCount < 2) {
              historyRetryTimer = setTimeout(() => {
                historyRetryTimer = null;
                if (!closed && seq === historySeq && cdpSessionId === expectedSessionId) {
                  refreshHistory(retryCount + 1);
                }
              }, retryDelayMs);
              return;
            }
            reportError(`Navigation history error: ${errText}`);
            return;
          }
          if (!msg.result || !Array.isArray(msg.result.entries)) {
            return;
          }
          const entries = msg.result.entries;
          const idx = typeof msg.result.currentIndex === "number" ? msg.result.currentIndex : -1;
          const currentEntry = (idx >= 0 && idx < entries.length) ? entries[idx] : null;
          if (typeof options.onHistoryUpdate === "function") {
            options.onHistoryUpdate({
              url: currentEntry && typeof currentEntry.url === "string" ? currentEntry.url : "",
              canGoBack: idx > 0,
              canGoForward: idx >= 0 && idx < entries.length - 1,
              currentIndex: idx,
              entries: entries
            });
          }
        }
      });
    }

    function startScreencast() {
      sendCommand("Page.enable", {}, { sessionScoped: true });
      sendCommand("Page.startScreencast", {
        format: "jpeg",
        quality: typeof options.quality === "number" ? options.quality : 80,
        maxWidth: typeof options.maxWidth === "number" ? options.maxWidth : 1280,
        maxHeight: typeof options.maxHeight === "number" ? options.maxHeight : 720
      }, { sessionScoped: true });
      refreshHistory();
    }

    function attachTarget(targetId) {
      sendCommand("Target.attachToTarget", {
        targetId: targetId,
        flatten: true
      }, {
        onReply: (msg) => {
          if (closed) {
            return;
          }
          if (msg.error || !msg.result || !msg.result.sessionId) {
            createAndAttachTarget();
            return;
          }
          setSessionId(msg.result.sessionId);
          if (typeof options.onAttached === "function") {
            options.onAttached(cdpSessionId);
          }
          startScreencast();
        }
      });
    }

    function createAndAttachTarget() {
      if (closed) {
        return;
      }
      if (createTried) {
        reportError("Failed to attach or create a page target.");
        return;
      }
      createTried = true;
      sendCommand("Target.createTarget", { url: "about:blank" }, {
        onReply: (msg) => {
          if (closed) {
            return;
          }
          if (msg.error || !msg.result || !msg.result.targetId) {
            reportError(msg.error ? `Target.createTarget failed: ${formatRpcError(msg)}` : "Target.createTarget failed.");
            return;
          }
          attachTarget(msg.result.targetId);
        }
      });
    }

    function handleMessage(raw) {
      if (closed) {
        return;
      }
      let msg;
      try {
        msg = JSON.parse(raw);
      } catch (err) {
        reportError(`CDP message parse error: ${err && err.message ? err.message : String(err)}`);
        return;
      }
      if (msg.id && pending.has(msg.id)) {
        const cb = pending.get(msg.id);
        pending.delete(msg.id);
        cb(msg);
        return;
      }
      if (msg.method === "Target.detachedFromTarget" && cdpSessionId && msg.params && msg.params.sessionId === cdpSessionId) {
        clearHistoryRetry();
        setSessionId(null);
        pending.clear();
        historySeq++;
        if (typeof options.onDetached === "function") {
          options.onDetached();
        }
        return;
      }
      if (msg.sessionId !== cdpSessionId || !cdpSessionId) {
        return;
      }
      if (msg.method === "Page.screencastFrame" && msg.params) {
        if (typeof options.onFrame === "function") {
          options.onFrame(msg.params.data);
        }
        sendCommand("Page.screencastFrameAck", {
          sessionId: msg.params.sessionId
        }, { sessionScoped: true });
        return;
      }
      if (msg.method === "Page.frameNavigated" && msg.params && msg.params.frame && !msg.params.frame.parentId) {
        refreshHistory();
        return;
      }
      if (msg.method === "Page.navigatedWithinDocument") {
        refreshHistory();
      }
    }

    function connect() {
      if (closed || !WebSocketImpl) {
        return;
      }
      setSessionId(null);
      pending.clear();
      createTried = false;

      const sock = new WebSocketImpl(wsUrl);
      ws = sock;

      sock.onopen = () => {
        if (closed || ws !== sock) {
          return;
        }
        if (typeof options.onOpen === "function") {
          options.onOpen();
        }
        sendCommand("Target.getTargets", {}, {
          onReply: (msg) => {
            if (closed || ws !== sock) {
              return;
            }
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

      sock.onmessage = (event) => {
        if (closed || ws !== sock) {
          return;
        }
        handleMessage(event.data);
      };

      sock.onclose = () => {
        if (closed || ws !== sock) {
          return;
        }
        clearHistoryRetry();
        setSessionId(null);
        pending.clear();
        historySeq++;
        if (typeof options.onClose === "function") {
          options.onClose();
        }
      };

      sock.onerror = (err) => {
        if (closed || ws !== sock) {
          return;
        }
        const detail = err && err.message ? err.message : "unknown";
        reportError(`WebSocket error: ${detail}`);
      };
    }

    function navigate(rawUrl) {
      const url = normalizeUrl(rawUrl);
      if (!url) {
        return false;
      }
      const expectedSessionId = cdpSessionId;
      return sendCommand("Page.navigate", { url: url }, {
        sessionScoped: true,
        onReply: (msg) => {
          if (closed || cdpSessionId !== expectedSessionId) {
            return;
          }
          if (msg.error) {
            reportError(`Navigation failed: ${formatRpcError(msg)}`);
            return;
          }
          if (msg.result && msg.result.errorText) {
            reportError(`Navigation failed: ${msg.result.errorText}`);
            return;
          }
          refreshHistory();
        }
      });
    }

    function reload() {
      const expectedSessionId = cdpSessionId;
      return sendCommand("Page.reload", {}, {
        sessionScoped: true,
        onReply: (msg) => {
          if (closed || cdpSessionId !== expectedSessionId) {
            return;
          }
          if (msg.error) {
            reportError(`Reload failed: ${formatRpcError(msg)}`);
          }
        }
      });
    }

    function goHistory(delta) {
      const expectedSessionId = cdpSessionId;
      if (!expectedSessionId) {
        return false;
      }
      return sendCommand("Page.getNavigationHistory", {}, {
        sessionScoped: true,
        onReply: (msg) => {
          if (closed || cdpSessionId !== expectedSessionId) {
            return;
          }
          if (msg.error) {
            reportError(`History navigation failed: ${formatRpcError(msg)}`);
            return;
          }
          if (!msg.result || !Array.isArray(msg.result.entries)) {
            return;
          }
          const targetIdx = msg.result.currentIndex + delta;
          if (targetIdx < 0 || targetIdx >= msg.result.entries.length) {
            return;
          }
          const entry = msg.result.entries[targetIdx];
          if (!entry || typeof entry.id === "undefined") {
            return;
          }
          sendCommand("Page.navigateToHistoryEntry", { entryId: entry.id }, {
            sessionScoped: true,
            onReply: (navMsg) => {
              if (closed || cdpSessionId !== expectedSessionId) {
                return;
              }
              if (navMsg.error) {
                reportError(`History navigation failed: ${formatRpcError(navMsg)}`);
                return;
              }
              refreshHistory();
            }
          });
        }
      });
    }

    function close() {
      closed = true;
      clearHistoryRetry();
      historySeq++;
      setSessionId(null);
      pending.clear();
      if (ws) {
        const sock = ws;
        ws = null;
        sock.onopen = null;
        sock.onmessage = null;
        sock.onclose = null;
        sock.onerror = null;
        try {
          sock.close();
        } catch (_err) {
          // Ignore close failures on already-closed sockets.
        }
      }
    }

    connect();

    return {
      sendCommand,
      navigate,
      reload,
      goHistory,
      refreshHistory,
      close,
      getSessionId: () => cdpSessionId,
      isOpen: () => !closed && !!ws && ws.readyState === OPEN_STATE
    };
  }

  const api = {
    normalizeUrl,
    createCdpClient
  };

  if (typeof module !== "undefined" && module.exports) {
    module.exports = api;
  }
  if (root) {
    root.SurfCdpClient = api;
  }
})(typeof window !== "undefined" ? window : globalThis);
