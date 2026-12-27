// Sends the page of the current tab to the Vardiya app on this computer. The
// page is read only after a click on "send"; nothing runs in the background.
const APP = "http://127.0.0.1:47821/clip"; // internal/clip.Port
const api = globalThis.browser ?? globalThis.chrome;
const $ = (id) => document.getElementById(id);
const msg = (key, ...args) => api.i18n.getMessage(key, args);

/** Runs in the page: its address and its HTML without what the app does not read or the user typed. */
function pageHTML() {
  const root = document.documentElement.cloneNode(true);
  const drop = "script:not([type='application/ld+json']), style, link, svg, canvas, iframe, video, audio, img, textarea, select,"
    + " input:not([name='__VIEWSTATE']), [contenteditable]:not([contenteditable='false']), [role='textbox']";
  root.querySelectorAll(drop).forEach((el) => el.localName !== "body" && el.remove());
  // The app tells the page-wide form of ASP.NET by this field; its value is of no use.
  root.querySelectorAll("input").forEach((el) => el.setAttribute("value", ""));
  return { url: location.href, html: root.outerHTML };
}

function show(setup) {
  $("setup").hidden = !setup;
  $("main").hidden = setup;
}

async function send(tab) {
  $("send").disabled = true;
  $("status").textContent = msg("sending");
  try {
    // Firefox lets the user withhold host permissions; Chrome grants them on install.
    if (!(await api.permissions.request({ origins: ["http://127.0.0.1/*"] }))) throw new Error(msg("errPermission"));
    let page;
    try {
      [{ result: page }] = await api.scripting.executeScript({ target: { tabId: tab.id }, func: pageHTML });
    } catch {
      throw new Error(msg("errPage"));
    }
    const { token } = await api.storage.local.get("token");
    let res;
    try {
      res = await fetch(APP, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Vardiya-Token": token },
        body: JSON.stringify(page),
      });
    } catch {
      throw new Error(msg("errApp"));
    }
    const data = await res.json().catch(() => ({}));
    if (res.status === 401) {
      show(true);
      throw new Error(msg("errToken"));
    }
    if (res.status === 413) throw new Error(msg("errSize"));
    if (!res.ok) throw new Error(data.error || msg("errOther", String(res.status)));
    $("status").textContent = msg(data.created ? "added" : "updated", data.title);
  } catch (e) {
    $("status").textContent = e.message;
  }
  $("send").disabled = false;
}

async function init() {
  document.documentElement.lang = api.i18n.getUILanguage();
  document.querySelectorAll("[data-msg]").forEach((el) => (el.textContent = msg(el.dataset.msg)));
  $("token").placeholder = msg("tokenPlaceholder");
  $("setup").addEventListener("submit", async (e) => {
    e.preventDefault();
    await api.storage.local.set({ token: $("token").value.trim() });
    $("token").value = "";
    $("status").textContent = "";
    show(false);
  });
  $("change").addEventListener("click", () => show(true));
  const [tab] = await api.tabs.query({ active: true, currentWindow: true });
  $("title").textContent = tab?.title ?? "";
  $("send").addEventListener("click", () => send(tab));
  show(!(await api.storage.local.get("token")).token);
}
init();
