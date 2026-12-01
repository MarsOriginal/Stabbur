"use strict";

const downloadUI = (() => {
  const storagePrefix = "stabbur.download.v1.";
  const limit = 512;
  const records = new Map();
  const active = new Map();
  const messages = new Map();
  const mobile = /Android|iPhone|iPad|iPod/i.test(navigator.userAgent) ||
    (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
  const translations = {
    "Downloaded": "已下载",
    "Download again": "再次下载",
    "Downloading…": "正在下载…",
    "Opening folder…": "正在打开文件夹…",
    "Show in Finder": "在访达中显示",
    "Show in File Explorer": "在文件资源管理器中显示",
    "Show in folder": "在文件夹中显示",
    "Find download": "查找下载文件",
    "Look in the folder you chose when saving.": "请在保存时选择的文件夹中查找。",
    "Mark as downloaded": "标为已下载",
    "Saved as": "另存为",
    "Look in your browser’s downloads to find the saved copy.": "请在浏览器的下载记录中查找文件。",
    "Open your browser’s downloads and use the magnifier or folder icon to show the file in Finder.": "打开浏览器的下载记录，点放大镜或文件夹图标，即可在访达中查看文件。",
    "In browser downloads, use the folder icon to show the file in File Explorer.": "在浏览器的下载记录中，点文件夹图标即可在文件资源管理器中查看文件。",
    "The download did not finish. Try again.": "下载未完成，请重试。",
    "The download was cancelled.": "已取消下载。",
    "Your browser could not save the file. Try again or choose another folder.": "浏览器未能保存文件，请重试或选择其他文件夹。",
    "The save picker is unavailable. Use browser download instead.": "无法打开保存窗口，可使用浏览器下载。",
    "Use browser download": "使用浏览器下载",
    "The file has changed. Refresh the list and try again.": "文件已有变化，请刷新列表后重新下载。",
    "Refresh the file list and try downloading again.": "请刷新文件列表后重新下载。",
    "The Downloads folder is unavailable.": "无法使用「下载」文件夹。",
    "The copy could not be saved to Downloads.": "无法将文件保存到「下载」文件夹。",
    "The saved copy was moved or changed. Download it again.": "下载的文件已移动或变更，请重新下载。",
    "The file manager could not show the saved copy.": "文件管理器未能显示下载的文件。"
  };
  const t = phrase => nowZH() ? (translations[phrase] || tr(phrase)) : phrase;

  function decodeRecord(value) {
    if (!value) return null;
    try {
      const r = JSON.parse(value);
      return r && Number.isFinite(r.at) && ["native", "confirmed", "picker", "host"].includes(r.kind) ? r : null;
    } catch { return null; }
  }

  function prune() {
    if (records.size <= limit) return;
    const oldest = [...records].sort((a, b) => a[1].at - b[1].at).slice(0, records.size - limit);
    for (const [key] of oldest) {
      records.delete(key);
      try { localStorage.removeItem(storagePrefix + key); } catch {}
    }
  }

  try {
    for (const name of Object.keys(localStorage)) {
      if (!name.startsWith(storagePrefix)) continue;
      const record = decodeRecord(localStorage.getItem(name));
      if (record) records.set(name.slice(storagePrefix.length), record);
    }
    prune();
  } catch {}

  function remember(key, fields) {
    const record = { ...fields, at: Date.now() };
    records.set(key, record);
    prune();
    try { localStorage.setItem(storagePrefix + key, JSON.stringify(record)); } catch {}
  }

  window.addEventListener("storage", event => {
    if (event.key === null) records.clear();
    else if (event.key.startsWith(storagePrefix)) {
      const key = event.key.slice(storagePrefix.length);
      const record = decodeRecord(event.newValue);
      if (record) records.set(key, record);
      else records.delete(key);
      prune();
    } else return;
    render(true);
  });

  function nativeHelp() {
    const ua = navigator.userAgent;
    if (/Mac/i.test(ua)) return "Open your browser’s downloads and use the magnifier or folder icon to show the file in Finder.";
    if (/Windows/i.test(ua)) return "In browser downloads, use the folder icon to show the file in File Explorer.";
    return "Look in your browser’s downloads to find the saved copy.";
  }
  function canPick() {
    return !mobile && window.isSecureContext && typeof window.showSaveFilePicker === "function";
  }
  function fileVersion(file, scope) {
    return {scope, name: file.name, size: file.size, modified: file.modified};
  }

  async function saveWithPicker(file, href) {
    const handle = await window.showSaveFilePicker({ suggestedName: file.name });
    const controller = new AbortController();
    let writer;
    try {
      const response = await fetch(href, { credentials: "same-origin", cache: "no-store", signal: controller.signal });
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        throw new Error(error.error || "The download did not finish. Try again.");
      }
      writer = await handle.createWritable();
      let total = 0;
      if (response.body) {
        const reader = response.body.getReader();
        try {
          for (;;) {
            const {value, done} = await reader.read();
            if (done) break;
            total += value.byteLength;
            if (total > file.size) throw new Error("The download did not finish. Try again.");
            await writer.write(value);
          }
        } finally { reader.releaseLock(); }
      }
      if (total !== file.size) throw new Error("The download did not finish. Try again.");
      await writer.close();
      return {kind: "picker", savedName: handle.name || file.name};
    } catch (error) {
      controller.abort();
      if (writer) await writer.abort().catch(() => {});
      throw error;
    }
  }

  function setMessage(key, message) {
    messages.delete(key);
    if (message) messages.set(key, message);
    if (messages.size > limit) messages.delete(messages.keys().next().value);
  }

  function visibleKey(version) {
    return state?.downloadScope === version.scope && state.files?.some(file =>
      file.name === version.name && file.modified === version.modified && file.size === version.size);
  }

  async function save(file, version, key, href, host) {
    active.set(key, "download");
    setMessage(key, "");
    render(true);
    try {
      let record;
      if (host) {
        const result = await api("local/download", version);
        if (!result.receipt || !result.savedName) throw new Error("The download did not finish. Try again.");
        record = {kind: "host", receipt: result.receipt, savedName: result.savedName};
      } else {
        record = await saveWithPicker(file, href);
      }
      remember(key, record);
      if (visibleKey(version)) announce(t("Downloaded") + " · " + record.savedName);
    } catch (error) {
      const unavailable = !host && ["SecurityError", "NotAllowedError", "NotSupportedError"].includes(error.name);
      const message = unavailable ? "The save picker is unavailable. Use browser download instead." :
        error.name === "AbortError" ? "The download was cancelled." :
        error.name === "Error" ? error.message : "Your browser could not save the file. Try again or choose another folder.";
      setMessage(key, message);
      if (visibleKey(version)) announce(t(message));
    } finally {
      active.delete(key);
      render(true);
    }
  }

  async function reveal(key, version, record) {
    if (active.has(key) || !record.receipt) return;
    active.set(key, "reveal");
    setMessage(key, "");
    render(true);
    try {
      await api("local/reveal", {receipt: record.receipt});
    } catch (error) {
      if (error.status === 410 && records.get(key)?.receipt === record.receipt) {
        remember(key, {kind: "host", savedName: record.savedName});
      }
      setMessage(key, error.message);
      if (visibleKey(version)) announce(t(error.message));
    } finally {
      active.delete(key);
      render(true);
    }
  }

  function row(file, session) {
    const host = !mobile && session.role === "host" && ["windows", "darwin"].includes(session.hostOS);
    const version = fileVersion(file, session.downloadScope);
    const key = JSON.stringify([version.scope, version.name, version.size, version.modified]);
    const record = records.get(key);
    const busy = active.get(key);
    const downloaded = record && record.kind !== "native";
    const {row, info} = item(file.name, bytes(file.size) + " · " + when(file.modified), fileKind(file.name));
    const actions = node("div", "download-actions");
    row.append(actions);

    if (downloaded) {
      info.append(node("span", "download-status", "✓ " + t("Downloaded")));
      if (record.savedName && record.savedName !== file.name) {
        info.append(node("small", "saved-copy-name", t("Saved as") + " " + record.savedName));
      }
    }
    const href = "/api/download?" + new URLSearchParams(version).toString();
    const download = node(host ? "button" : "a", "row-action download-link");
    if (host) {
      download.type = "button";
    } else {
      download.href = href;
      download.download = file.name;
    }
    const pickerUnavailable = messages.get(key) === "The save picker is unavailable. Use browser download instead.";
    const label = busy === "download" ? "Downloading…" : pickerUnavailable ? "Use browser download" :
      downloaded || record?.kind === "native" ? "Download again" : "Download";
    download.setAttribute("aria-label", t(label) + " " + file.name);
    download.append(icon("download"), node("span", "", t(label)));
    download.addEventListener("click", event => {
      if (!host && (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0)) return;
      if (active.has(key) || event.detail > 1) { event.preventDefault(); return; }
      if (host || (canPick() && !pickerUnavailable)) {
        event.preventDefault();
        save(file, version, key, href, host);
      } else {
        // Leave this link in the document until the browser has handled its native download.
        if (!downloaded) remember(key, {kind: "native"});
        setMessage(key, "");
        setTimeout(() => render(true), 0);
      }
    });
    if (busy) {
      row.setAttribute("aria-busy", "true");
      download.setAttribute("aria-disabled", "true");
    }
    actions.append(download);

    if (host && record?.kind === "host" && record.receipt) {
      const name = session.hostOS === "darwin" ? "Show in Finder" : session.hostOS === "windows" ? "Show in File Explorer" : "Show in folder";
      const revealButton = node("button", "row-action reveal-download", t(busy === "reveal" ? "Opening folder…" : name));
      revealButton.type = "button";
      revealButton.disabled = !!busy;
      revealButton.onclick = () => reveal(key, version, record);
      actions.append(revealButton);
    }
    if (!mobile && (record?.kind === "confirmed" || record?.kind === "picker")) {
      const details = node("details", "find-download");
      details.append(node("summary", "", t("Find download")));
      const hint = record.kind === "picker"
        ? (record.savedName || file.name) + " · " + t("Look in the folder you chose when saving.")
        : t(nativeHelp());
      details.append(node("small", "download-help", hint));
      info.append(details);
    }
    if (record?.kind === "native") {
      if (!mobile) info.append(node("small", "download-help", t(nativeHelp())));
      const confirm = node("button", "row-action confirm-download", t("Mark as downloaded"));
      confirm.type = "button";
      confirm.onclick = () => {
        remember(key, {kind: "confirmed", savedName: file.name});
        announce(t("Downloaded") + " · " + file.name);
        render(true);
      };
      actions.append(confirm);
    }
    if (messages.has(key)) info.append(node("small", "download-message", t(messages.get(key))));
    if (record || busy || messages.has(key)) row.classList.add("has-download-detail");
    return row;
  }
  return {row, busy: () => active.size > 0};
})();
