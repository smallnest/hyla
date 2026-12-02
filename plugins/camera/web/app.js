(() => {
  const copy = {
    en: {
      title: "Camera",
      start: "Start",
      stopCam: "Stop",
      emptyHint: "Click to start camera",
      mic: "Mic",
      micLabel: "Microphone",
      micN: "Microphone {n}",
      noMic: "No microphone",
      mirror: "Mirror",
      mirrorTip: "Mirrors preview only; saved recordings are not flipped.",
      fitContain: "Fit",
      fitCover: "Fill",
      record: "Record",
      stopRec: "Stop recording",
      pauseRec: "Pause",
      resumeRec: "Resume",
      recLive: "REC",
      recPaused: "PAUSED",
      float: "Float",
      camera: "Camera",
      cameraN: "Camera {n}",
      saving: "Saving recording…",
      saved: "Saved to Downloads",
      savedFile: "Saved to Downloads: {name}",
      saveFailed: "Could not save recording.",
      insecure: "This page cannot use the camera.",
      denied: "Camera or microphone permission was denied.",
      missing: "No camera was found.",
      camEnded: "Camera disconnected.",
      noRecorder: "This page cannot record.",
      failed: "Could not use the camera.",
    },
    "zh-Hans": {
      title: "摄像头",
      start: "开始",
      stopCam: "停止",
      emptyHint: "点击开启摄像头",
      mic: "麦克风",
      micLabel: "麦克风设备",
      micN: "麦克风 {n}",
      noMic: "无麦克风",
      mirror: "镜像",
      mirrorTip: "仅镜像预览画面，不会翻转保存的录像。",
      fitContain: "完整",
      fitCover: "铺满",
      record: "录制",
      stopRec: "停止录制",
      pauseRec: "暂停",
      resumeRec: "继续",
      recLive: "录制中",
      recPaused: "已暂停",
      float: "浮窗",
      camera: "摄像头",
      cameraN: "摄像头 {n}",
      saving: "正在保存录像…",
      saved: "已保存到“下载”",
      savedFile: "已保存到“下载”：{name}",
      saveFailed: "保存录像失败。",
      insecure: "此页面无法使用摄像头。",
      denied: "摄像头或麦克风权限被拒绝。",
      missing: "没有找到摄像头。",
      camEnded: "摄像头已断开连接。",
      noRecorder: "此页面无法录制。",
      failed: "无法使用摄像头。",
    },
    ja: {
      title: "カメラ",
      start: "開始",
      stopCam: "停止",
      emptyHint: "クリックしてカメラを開始",
      mic: "マイク",
      micLabel: "マイク入力",
      micN: "マイク {n}",
      noMic: "マイクなし",
      mirror: "ミラー",
      mirrorTip: "プレビューのみ反転します。録画ファイルは反転しません。",
      fitContain: "全体",
      fitCover: "全画面",
      record: "録画",
      stopRec: "録画を停止",
      pauseRec: "一時停止",
      resumeRec: "再開",
      recLive: "録画中",
      recPaused: "一時停止",
      float: "フロート",
      camera: "カメラ",
      cameraN: "カメラ {n}",
      saving: "録画を保存しています…",
      saved: "ダウンロードに保存しました",
      savedFile: "ダウンロードに保存しました: {name}",
      saveFailed: "録画を保存できませんでした。",
      insecure: "このページではカメラを使えません。",
      denied: "カメラまたはマイクの使用が拒否されました。",
      missing: "カメラが見つかりません。",
      camEnded: "カメラが切断されました。",
      noRecorder: "このページでは録画できません。",
      failed: "カメラを使えませんでした。",
    },
  };

  const PREF_KEY = "hyla.camera.prefs.v1";

  const preview = document.getElementById("preview");
  const empty = document.getElementById("empty");
  const emptyHint = document.getElementById("emptyHint");
  const recBadge = document.getElementById("recBadge");
  const recBadgeText = document.getElementById("recBadgeText");
  const status = document.getElementById("status");
  const startBtn = document.getElementById("start");
  const camera = document.getElementById("camera");
  const micSelect = document.getElementById("micSelect");
  const micBtn = document.getElementById("mic");
  const micLabel = document.getElementById("micLabel");
  const meterFill = document.getElementById("meterFill");
  const mirrorBtn = document.getElementById("mirror");
  const fitBtn = document.getElementById("fit");
  const recordBtn = document.getElementById("record");
  const pauseBtn = document.getElementById("pause");
  const timer = document.getElementById("timer");
  const pipBtn = document.getElementById("pip");

  let stream = null;
  let recorder = null;
  let chunks = [];
  let activeSince = 0;
  let elapsedBeforePause = 0;
  let tick = 0;
  let busy = false;
  let audioCtx = null;
  let analyser = null;
  let audioSource = null;
  let meterRAF = 0;
  let meterBuf = null;
  let curLocale = normalizeLocale(new URLSearchParams(location.search).get("locale") || "en");
  const pendingDownloads = new Map();

  function normalizeLocale(raw) {
    const l = String(raw || "en").toLowerCase().replaceAll("_", "-");
    if (l === "zh-hans" || l === "zh-cn" || l === "zh-sg" || l === "zh" || l.startsWith("zh-hans")) {
      return "zh-Hans";
    }
    if (l === "ja" || l.startsWith("ja-")) return "ja";
    return "en";
  }

  function t(key) {
    return (copy[curLocale] || copy.en)[key];
  }

  function loadPrefs() {
    try {
      const raw = localStorage.getItem(PREF_KEY);
      return raw ? JSON.parse(raw) : {};
    } catch {
      return {};
    }
  }

  function savePrefs(patch) {
    try {
      const next = { ...loadPrefs(), ...patch };
      localStorage.setItem(PREF_KEY, JSON.stringify(next));
    } catch {}
  }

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

  function isRecording() {
    return !!(recorder && (recorder.state === "recording" || recorder.state === "paused"));
  }

  function isPaused() {
    return !!(recorder && recorder.state === "paused");
  }

  function hasAudioTrack() {
    return !!(stream && stream.getAudioTracks().length > 0);
  }

  function supportsStandardPiP() {
    return !!(document.pictureInPictureEnabled && typeof preview.requestPictureInPicture === "function");
  }

  function supportsWebKitPiP() {
    return typeof preview.webkitSupportsPresentationMode === "function" &&
      preview.webkitSupportsPresentationMode("picture-in-picture") &&
      typeof preview.webkitSetPresentationMode === "function";
  }

  function labelButtons() {
    const rec = isRecording();
    const paused = isPaused();
    const fitContain = preview.classList.contains("contain");

    document.documentElement.lang = curLocale;
    document.title = t("title");
    startBtn.textContent = stream ? t("stopCam") : t("start");
    emptyHint.textContent = t("emptyHint");
    empty.hidden = !!stream;
    micLabel.textContent = t("mic");
    mirrorBtn.textContent = t("mirror");
    mirrorBtn.title = t("mirrorTip");
    fitBtn.textContent = fitContain ? t("fitContain") : t("fitCover");
    fitBtn.setAttribute("aria-pressed", fitContain ? "true" : "false");
    recordBtn.textContent = rec ? t("stopRec") : t("record");
    pauseBtn.textContent = paused ? t("resumeRec") : t("pauseRec");
    pauseBtn.hidden = !rec;
    recBadge.hidden = !rec;
    recBadge.classList.toggle("paused", paused);
    recBadgeText.textContent = paused ? t("recPaused") : t("recLive");
    pipBtn.textContent = t("float");
    camera.setAttribute("aria-label", t("camera"));
    micSelect.setAttribute("aria-label", t("micLabel"));

    camera.disabled = rec || busy;
    micSelect.disabled = rec || busy;
    micBtn.disabled = busy || (rec && !hasAudioTrack());
    recordBtn.disabled = !stream || busy;
    recordBtn.classList.toggle("live", rec);
    pipBtn.disabled = !stream;
  }

  function stopMeter() {
    if (meterRAF) {
      cancelAnimationFrame(meterRAF);
      meterRAF = 0;
    }
    if (audioSource) {
      try { audioSource.disconnect(); } catch {}
      audioSource = null;
    }
    if (audioCtx) {
      try { void audioCtx.close(); } catch {}
      audioCtx = null;
    }
    analyser = null;
    meterBuf = null;
    meterFill.style.width = "0%";
  }

  function startMeter() {
    stopMeter();
    const micOn = micBtn.getAttribute("aria-pressed") === "true";
    if (!stream || !micOn || !hasAudioTrack()) return;
    const AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) return;
    try {
      audioCtx = new AC();
      audioSource = audioCtx.createMediaStreamSource(stream);
      analyser = audioCtx.createAnalyser();
      analyser.fftSize = 256;
      audioSource.connect(analyser);
      meterBuf = new Uint8Array(analyser.fftSize);
      const draw = () => {
        if (!analyser || !meterBuf) return;
        analyser.getByteTimeDomainData(meterBuf);
        let peak = 0;
        for (let i = 0; i < meterBuf.length; i++) {
          const v = Math.abs(meterBuf[i] - 128) / 128;
          if (v > peak) peak = v;
        }
        const pct = Math.min(100, Math.round(peak * 220));
        meterFill.style.width = pct + "%";
        meterRAF = requestAnimationFrame(draw);
      };
      meterRAF = requestAnimationFrame(draw);
    } catch {
      stopMeter();
    }
  }

  function syncAudioTracks(on) {
    if (!stream) return;
    for (const track of stream.getAudioTracks()) {
      track.enabled = on;
    }
    if (on) startMeter();
    else stopMeter();
  }

  function stopTracks() {
    stopMeter();
    if (!stream) return;
    for (const track of stream.getTracks()) {
      track.onended = null;
      track.stop();
    }
    stream = null;
    preview.srcObject = null;
  }

  function endStream(saveIfRecording = false) {
    const rec = isRecording() ? recorder : null;
    if (!rec) {
      stopTracks();
      return Promise.resolve();
    }
    return new Promise((resolve) => {
      const done = () => {
        stopTracks();
        resolve();
      };
      if (!saveIfRecording) {
        rec.onstop = () => {
          showTimer(false);
          chunks = [];
          recorder = null;
          done();
        };
      } else {
        rec.addEventListener("stop", done, { once: true });
      }
      try {
        rec.stop();
      } catch {
        done();
      }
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

  function currentElapsed() {
    if (!activeSince) return elapsedBeforePause;
    return elapsedBeforePause + (Date.now() - activeSince);
  }

  function startTick() {
    clearInterval(tick);
    tick = setInterval(() => {
      timer.textContent = clock(currentElapsed());
    }, 250);
  }

  function stopTick() {
    clearInterval(tick);
    tick = 0;
  }

  function showTimer(on) {
    timer.hidden = !on;
    if (!on) {
      stopTick();
      activeSince = 0;
      elapsedBeforePause = 0;
      timer.textContent = "00:00";
    }
  }

  async function refreshDevices(activeCamId, activeMicId) {
    if (!navigator.mediaDevices || !navigator.mediaDevices.enumerateDevices) return;
    const all = await navigator.mediaDevices.enumerateDevices();
    const prefs = loadPrefs();

    const cams = all.filter((d) => d.kind === "videoinput");
    const prevCam = activeCamId || camera.value || prefs.cameraId || "";
    camera.replaceChildren();
    cams.forEach((d, i) => {
      const opt = document.createElement("option");
      opt.value = d.deviceId;
      opt.textContent = d.label || t("cameraN").replace("{n}", String(i + 1));
      camera.appendChild(opt);
    });
    if (prevCam && [...camera.options].some((o) => o.value === prevCam)) {
      camera.value = prevCam;
    }

    const mics = all.filter((d) => d.kind === "audioinput");
    const prevMic = activeMicId || micSelect.value || prefs.micId || "";
    micSelect.replaceChildren();
    if (mics.length === 0) {
      const opt = document.createElement("option");
      opt.value = "";
      opt.textContent = t("noMic");
      micSelect.appendChild(opt);
    } else {
      mics.forEach((d, i) => {
        const opt = document.createElement("option");
        opt.value = d.deviceId;
        opt.textContent = d.label || t("micN").replace("{n}", String(i + 1));
        micSelect.appendChild(opt);
      });
      if (prevMic && [...micSelect.options].some((o) => o.value === prevMic)) {
        micSelect.value = prevMic;
      }
    }
  }

  function activeVideoId() {
    const track = stream && stream.getVideoTracks()[0];
    const settings = track && track.getSettings ? track.getSettings() : null;
    return (settings && settings.deviceId) || "";
  }

  function activeAudioId() {
    const track = stream && stream.getAudioTracks()[0];
    const settings = track && track.getSettings ? track.getSettings() : null;
    return (settings && settings.deviceId) || "";
  }

  async function acquireStream(camId, micId, wantAudio) {
    const hdVideo = camId
      ? { deviceId: { exact: camId }, width: { ideal: 1920 }, height: { ideal: 1080 } }
      : { width: { ideal: 1920 }, height: { ideal: 1080 } };
    const audioConstraint = wantAudio
      ? (micId ? { deviceId: { exact: micId } } : true)
      : false;
    try {
      return await navigator.mediaDevices.getUserMedia({ video: hdVideo, audio: audioConstraint });
    } catch (err) {
      if (err && (err.name === "OverconstrainedError" || err.name === "NotReadableError")) {
        const basicVideo = camId ? { deviceId: { exact: camId } } : true;
        return await navigator.mediaDevices.getUserMedia({ video: basicVideo, audio: audioConstraint });
      }
      throw err;
    }
  }

  async function openCamera() {
    if (busy) return;
    if (!window.isSecureContext || !navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      setStatus(t("insecure"));
      return;
    }
    const camId = camera.value;
    const micId = micSelect.value;
    const wantAudio = micBtn.getAttribute("aria-pressed") === "true";
    busy = true;
    labelButtons();
    try {
      await endStream(true);
      stream = await acquireStream(camId, micId, wantAudio);
      const vTrack = stream.getVideoTracks()[0];
      if (vTrack) {
        vTrack.onended = () => {
          if (isRecording()) {
            try { recorder.stop(); } catch {}
          }
          stopTracks();
          setStatus(t("camEnded"));
          labelButtons();
        };
      }
      preview.srcObject = stream;
      await preview.play();
      syncAudioTracks(wantAudio);
      const actualCam = activeVideoId();
      const actualMic = activeAudioId();
      await refreshDevices(actualCam, actualMic);
      savePrefs({ cameraId: actualCam || camera.value, micId: actualMic || micSelect.value });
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

  function finishPendingDownload(url, info) {
    const entry = pendingDownloads.get(url);
    if (entry) {
      clearTimeout(entry.fallbackTimer);
      pendingDownloads.delete(url);
    }
    URL.revokeObjectURL(url);
    if (!info) return;
    if (info.ok) {
      setStatus(info.name ? t("savedFile").replace("{name}", info.name) : t("saved"));
    } else {
      setStatus(info.error ? t("saveFailed") + " " + info.error : t("saveFailed"));
    }
  }

  function save(blob, mime) {
    const ext = mime.indexOf("mp4") >= 0 ? "mp4" : "webm";
    const name = "hyla-camera-" + stamp(new Date()) + "." + ext;
    const url = URL.createObjectURL(blob);
    const fallbackTimer = setTimeout(() => {
      if (pendingDownloads.has(url)) {
        pendingDownloads.delete(url);
        URL.revokeObjectURL(url);
      }
    }, 60000);
    pendingDownloads.set(url, { fallbackTimer });

    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setStatus(t("saving"));
  }

  function toggleRecord() {
    if (!stream || busy) return;
    if (isRecording()) {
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
    recorder.onerror = (ev) => {
      showTimer(false);
      chunks = [];
      recorder = null;
      setStatus(explain(ev && ev.error));
      labelButtons();
    };
    recorder.onstop = () => {
      showTimer(false);
      const blob = new Blob(chunks, { type: mime });
      chunks = [];
      recorder = null;
      if (blob.size > 0) save(blob, mime);
      labelButtons();
    };
    recorder.start(1000);
    elapsedBeforePause = 0;
    activeSince = Date.now();
    showTimer(true);
    timer.textContent = "00:00";
    startTick();
    setStatus("");
    labelButtons();
  }

  function togglePause() {
    if (!recorder) return;
    if (recorder.state === "recording") {
      elapsedBeforePause = currentElapsed();
      activeSince = 0;
      stopTick();
      recorder.pause();
      timer.textContent = clock(elapsedBeforePause);
    } else if (recorder.state === "paused") {
      activeSince = Date.now();
      recorder.resume();
      startTick();
    }
    labelButtons();
  }

  function toggleCameraPower() {
    if (busy) return;
    if (stream) {
      busy = true;
      labelButtons();
      endStream(true).finally(() => {
        busy = false;
        labelButtons();
      });
      return;
    }
    openCamera();
  }

  startBtn.addEventListener("click", toggleCameraPower);
  empty.addEventListener("click", () => {
    if (!stream) openCamera();
  });

  camera.addEventListener("change", () => {
    savePrefs({ cameraId: camera.value });
    if (stream && !isRecording()) openCamera();
  });

  micSelect.addEventListener("change", () => {
    savePrefs({ micId: micSelect.value });
    if (stream && !isRecording() && micBtn.getAttribute("aria-pressed") === "true") {
      openCamera();
    }
  });

  micBtn.addEventListener("click", () => {
    if (busy) return;
    const on = micBtn.getAttribute("aria-pressed") !== "true";
    micBtn.setAttribute("aria-pressed", on ? "true" : "false");
    if (!stream) return;
    if (hasAudioTrack()) {
      syncAudioTracks(on);
      labelButtons();
      return;
    }
    if (on && !isRecording()) {
      openCamera();
    }
  });

  mirrorBtn.addEventListener("click", () => {
    const on = mirrorBtn.getAttribute("aria-pressed") !== "true";
    mirrorBtn.setAttribute("aria-pressed", on ? "true" : "false");
    preview.classList.toggle("mirror", on);
    savePrefs({ mirror: on });
  });

  fitBtn.addEventListener("click", () => {
    const contain = preview.classList.toggle("contain");
    savePrefs({ fit: contain ? "contain" : "cover" });
    labelButtons();
  });

  recordBtn.addEventListener("click", toggleRecord);
  pauseBtn.addEventListener("click", togglePause);

  function updatePiPVisibility() {
    pipBtn.hidden = !(supportsStandardPiP() || supportsWebKitPiP());
    pipBtn.disabled = !stream;
  }

  if (supportsStandardPiP() || typeof preview.webkitSetPresentationMode === "function") {
    updatePiPVisibility();
    preview.addEventListener("loadedmetadata", updatePiPVisibility);
    pipBtn.addEventListener("click", () => {
      if (!stream) return;
      if (supportsStandardPiP()) {
        const run = document.pictureInPictureElement
          ? document.exitPictureInPicture()
          : preview.requestPictureInPicture();
        Promise.resolve(run).catch((err) => setStatus(explain(err)));
        return;
      }
      if (supportsWebKitPiP()) {
        const next = preview.webkitPresentationMode === "picture-in-picture" ? "inline" : "picture-in-picture";
        try {
          preview.webkitSetPresentationMode(next);
        } catch (err) {
          setStatus(explain(err));
        }
      }
    });
  }

  if (navigator.mediaDevices && typeof navigator.mediaDevices.addEventListener === "function") {
    navigator.mediaDevices.addEventListener("devicechange", () => {
      void refreshDevices(activeVideoId(), activeAudioId());
    });
  }

  if (window.hyla && typeof window.hyla.on === "function") {
    window.hyla.on("locale.changed", (d) => {
      if (d && d.locale) {
        const next = normalizeLocale(d.locale);
        if (next !== curLocale) {
          curLocale = next;
          labelButtons();
          void refreshDevices(activeVideoId(), activeAudioId());
        }
      }
    });
    window.hyla.on("download.done", (d) => {
      if (d && d.url && pendingDownloads.has(d.url)) {
        finishPendingDownload(d.url, d);
      }
    });
  }

  window.addEventListener("pagehide", () => {
    if (isRecording()) {
      try { recorder.stop(); } catch {}
      setTimeout(stopTracks, 500);
      return;
    }
    stopTracks();
  });

  // Restore persisted mirror and fit preferences.
  const initPrefs = loadPrefs();
  if (initPrefs.mirror === false) {
    mirrorBtn.setAttribute("aria-pressed", "false");
    preview.classList.remove("mirror");
  }
  if (initPrefs.fit === "contain") {
    preview.classList.add("contain");
  }

  labelButtons();
  void refreshDevices();
})();
