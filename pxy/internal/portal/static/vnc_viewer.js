(function () {
  const urlParams = new URLSearchParams(window.location.search);
  const profileId = urlParams.get("id");
  const logEl = document.getElementById("log");
  const titleEl = document.getElementById("title");
  const target = document.getElementById("vnc-target");

  if (!profileId) {
    logEl.textContent = "Error: Missing ?id= query parameter in URL";
    return;
  }

  titleEl.textContent = `Desktop View (VNC) - ${profileId}`;

  const host = window.location.host;
  const wsProto = window.location.protocol === "https:" ? "wss:" : "ws:";
  const wsUrl = `${wsProto}//${host}/v1/browsers/${profileId}:vnc`;

  let rfb = null;

  function log(msg) {
    logEl.textContent = "Log: " + msg;
    console.log(msg);
  }

  function connectVNC() {
    if (!window.RFB) {
      log("Waiting for noVNC library to load...");
      setTimeout(connectVNC, 200);
      return;
    }

    target.innerHTML = "";
    log("Connecting VNC stream...");

    try {
      rfb = new window.RFB(target, wsUrl, {
        credentials: { password: "" }
      });

      rfb.scaleViewport = true;
      rfb.resizeSession = true;

      rfb.addEventListener("connect", () => {
        log("VNC desktop session connected successfully!");
      });

      rfb.addEventListener("disconnect", (e) => {
        log(`VNC session disconnected. Clean: ${e.detail.clean}`);
      });
    } catch (err) {
      log("VNC initialization error: " + err.message);
    }
  }

  connectVNC();
})();
