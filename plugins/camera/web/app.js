(() => {
  const copy = {
    en: {
      title: "Camera",
      start: "Start",
      stopCam: "Stop",
      mic: "Mic",
      mirror: "Mirror",
      record: "Record",
      stopRec: "Stop recording",
      float: "Float",
      camera: "Camera",
      cameraN: "Camera {n}",
      saved: "Saved to Downloads",
      insecure: "This page cannot use the camera.",
      denied: "Camera or microphone permission was denied.",
      missing: "No camera was found.",
      noRecorder: "This page cannot record.",
      failed: "Could not use the camera.",
    },
    "zh-Hans": {
      title: "摄像头",
      start: "开始",
      stopCam: "停止",
      mic: "麦克风",
      mirror: "镜像",
      record: "录制",
      stopRec: "停止录制",
      float: "浮窗",
      camera: "摄像头",
      cameraN: "摄像头 {n}",
      saved: "已保存到“下载”",
      insecure: "此页面无法使用摄像头。",
      denied: "摄像头或麦克风权限被拒绝。",
      missing: "没有找到摄像头。",
      noRecorder: "此页面无法录制。",
      failed: "无法使用摄像头。",
    },
    ja: {
      title: "カメラ",
      start: "開始",
      stopCam: "停止",
      mic: "マイク",
      mirror: "ミラー",
      record: "録画",
      stopRec: "録画を停止",
      float: "フロート",
      camera: "カメラ",
      cameraN: "カメラ {n}",
      saved: "ダウンロードに保存しました",
      insecure: "このページではカメラを使えません。",
      denied: "カメラまたはマイクの使用が拒否されました。",
      missing: "カメラが見つかりません。",
      noRecorder: "このページでは録画できません。",
      failed: "カメラを使えませんでした。",
    },
  };

  const preview = document.getElementById("preview");
  const status = document.getElementById("status");
  const startBtn = document.getElementById("start");
  const camera = document.getElementById("camera");
  const micBtn = document.getElementById("mic");
  const mirrorBtn = document.getElementById("mirror");
  const recordBtn = document.getElementById("record");
  const timer = document.getElementById("timer");
  const pipBtn = document.getElementById("pip");

  let stream = null;
  let recorder = null;
  let chunks = [];
  let startedAt = 0;
  let tick = 0;
  let busy = false;

  function locale() {
    const raw = (new URLSearchParams(location.search).get("locale") || "en").toLowerCase();
    if (raw === "zh-hans" || raw === "zh-cn" || raw === "zh-sg" || raw === "zh" || raw.startsWith("zh-hans")) {
      return "zh-Hans";
    }
    if (raw === "ja" || raw.startsWith("ja-")) return "ja";
    return "en";
  }

  const strings = copy[locale()];
  const t = (key) => strings[key];

  function setStatus(text) {
    status.textContent = text || "";
  }

  function explain(err) {
    if (!window.isSecureContext || !navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      return t("insecure");
    }
    const name = err && err.name;
    if (name === "NotAllowedError" || name === "PermissionDeniedError") return t("denied");
    if (name === "NotFoundError" || name === "DevicesNotFoundError") return t("missing");
    const message = err && err.message ? err.message : t("failed");
    return name ? name + ": " + message : message;
  }

  function labelButtons() {
    document.title = t("title");
    startBtn.textContent = stream ? t("stopCam") : t("start");
    micBtn.textContent = t("mic");
    mirrorBtn.textContent = t("mirror");
    recordBtn.textContent = recorder && recorder.state === "recording" ? t("stopRec") : t("record");
    pipBtn.textContent = t("float");
    camera.setAttribute("aria-label", t("camera"));
    recordBtn.disabled = !stream;
    recordBtn.classList.toggle("live", !!(recorder && recorder.state === "recording"));
  }

  function stopTracks() {
    if (!stream) return;
    for (const track of stream.getTracks()) track.stop();
    stream = null;
    preview.srcObject = null;
  }

  function endStream() {
    const rec = recorder && recorder.state === "recording" ? recorder : null;
    if (!rec) {
      stopTracks();
      return Promise.resolve();
    }
    return new Promise((resolve) => {
      rec.addEventListener("stop", () => {
        stopTracks();
        resolve();
      }, { once: true });
      rec.stop();
    });
  }

  function clock(ms) {
    const total = Math.floor(ms / 1000);
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = total % 60;
    const p = (n) => String(n).padStart(2, "0");
    return h > 0 ? p(h) + ":" + p(m) + ":" + p(s) : p(m) + ":" + p(s);
  }

  function showTimer(on) {
    timer.hidden = !on;
    if (!on) {
      clearInterval(tick);
      tick = 0;
      timer.textContent = "00:00";
    }
  }

  async function refreshDevices(activeId) {
    if (!navigator.mediaDevices || !navigator.mediaDevices.enumerateDevices) return;
    const all = await navigator.mediaDevices.enumerateDevices();
    const cams = all.filter((d) => d.kind === "videoinput");
    const prev = activeId || camera.value;
    camera.replaceChildren();
    cams.forEach((d, i) => {
      const opt = document.createElement("option");
      opt.value = d.deviceId;
      opt.textContent = d.label || t("cameraN").replace("{n}", String(i + 1));
      camera.appendChild(opt);
    });
    if (prev && [...camera.options].some((o) => o.value === prev)) camera.value = prev;
  }

  function activeDeviceId() {
    const track = stream && stream.getVideoTracks()[0];
    const settings = track && track.getSettings ? track.getSettings() : null;
    return (settings && settings.deviceId) || "";
  }

  async function openCamera() {
    if (busy) return;
    if (!window.isSecureContext || !navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      setStatus(t("insecure"));
      return;
    }
    const deviceId = camera.value;
    const constraints = {
      video: deviceId ? { deviceId: { exact: deviceId } } : true,
      audio: micBtn.getAttribute("aria-pressed") === "true",
    };
    busy = true;
    try {
      await endStream();
      stream = await navigator.mediaDevices.getUserMedia(constraints);
      preview.srcObject = stream;
      await preview.play();
      await refreshDevices(activeDeviceId());
      setStatus("");
    } catch (err) {
      stopTracks();
      setStatus(explain(err));
    } finally {
      busy = false;
      labelButtons();
    }
  }

  function stamp(d) {
    const p = (n) => String(n).padStart(2, "0");
    return (
      d.getFullYear() +
      p(d.getMonth() + 1) +
      p(d.getDate()) +
      "-" +
      p(d.getHours()) +
      p(d.getMinutes()) +
      p(d.getSeconds())
    );
  }

  function pickMime() {
    if (typeof MediaRecorder === "undefined" || !MediaRecorder.isTypeSupported) return "";
    for (const mime of ["video/mp4", "video/webm;codecs=vp9,opus", "video/webm"]) {
      if (MediaRecorder.isTypeSupported(mime)) return mime;
    }
    return "";
  }

  function save(blob, mime) {
    const ext = mime.indexOf("mp4") >= 0 ? "mp4" : "webm";
    const name = "hyla-camera-" + stamp(new Date()) + "." + ext;
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 2000);
    setStatus(t("saved"));
  }

  function toggleRecord() {
    if (!stream) return;
    if (recorder && recorder.state === "recording") {
      recorder.stop();
      return;
    }
    const mime = pickMime();
    if (!mime) {
      setStatus(t("noRecorder"));
      return;
    }
    chunks = [];
    try {
      recorder = new MediaRecorder(stream, { mimeType: mime });
    } catch (err) {
      setStatus(explain(err));
      return;
    }
    recorder.ondataavailable = (ev) => {
      if (ev.data && ev.data.size) chunks.push(ev.data);
    };
    recorder.onstop = () => {
      showTimer(false);
      const blob = new Blob(chunks, { type: mime });
      chunks = [];
      recorder = null;
      if (blob.size > 0) save(blob, mime);
      labelButtons();
    };
    recorder.start();
    startedAt = Date.now();
    showTimer(true);
    timer.textContent = "00:00";
    tick = setInterval(() => {
      timer.textContent = clock(Date.now() - startedAt);
    }, 250);
    setStatus("");
    labelButtons();
  }

  startBtn.addEventListener("click", () => {
    if (busy) return;
    if (stream) {
      busy = true;
      endStream().finally(() => {
        busy = false;
        labelButtons();
      });
      return;
    }
    openCamera();
  });

  camera.addEventListener("change", () => {
    if (stream) openCamera();
  });

  micBtn.addEventListener("click", () => {
    const on = micBtn.getAttribute("aria-pressed") !== "true";
    micBtn.setAttribute("aria-pressed", on ? "true" : "false");
    if (stream) openCamera();
  });

  mirrorBtn.addEventListener("click", () => {
    const on = mirrorBtn.getAttribute("aria-pressed") !== "true";
    mirrorBtn.setAttribute("aria-pressed", on ? "true" : "false");
    preview.classList.toggle("mirror", on);
  });

  recordBtn.addEventListener("click", toggleRecord);

  if (typeof preview.requestPictureInPicture === "function") {
    pipBtn.hidden = false;
    pipBtn.addEventListener("click", () => {
      const run = document.pictureInPictureElement
        ? document.exitPictureInPicture()
        : preview.requestPictureInPicture();
      Promise.resolve(run).catch((err) => setStatus(explain(err)));
    });
  }

  window.addEventListener("pagehide", () => {
    if (recorder && recorder.state === "recording") recorder.stop();
    stopTracks();
  });

  labelButtons();
  refreshDevices();
})();
