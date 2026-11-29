import { api, isWails, onEvent, win, type Ctx, type Status } from "./api";
import { APP_VERSION } from "./version";
import { icon, mark, type Icon } from "./ui";
import { mountConsole } from "./views/console";
import { mountImport } from "./views/import";
import { mountLibrary } from "./views/library";
import { mountSettings } from "./views/settings";

type View = "console" | "import" | "files" | "settings";
const views = {
  files: { name: "File library", icon: "library", mount: mountLibrary },
  import: { name: "Import files", icon: "import", mount: mountImport },
  console: { name: "Console", icon: "console", mount: mountConsole },
  settings: { name: "Settings", icon: "settings", mount: mountSettings },
} as const;
const ctx: Ctx = { toast, confirm };

function toast(msg: string): void {
  const host = document.getElementById("toasts")!;
  const el = document.createElement("div");
  el.className = "toast";
  el.textContent = msg;
  host.appendChild(el);
  window.setTimeout(() => el.remove(), 3600);
}
function confirm(msg: string): Promise<boolean> {
  const dialog = document.querySelector<HTMLDialogElement>("#confirm")!;
  document.getElementById("confirm-text")!.textContent = msg;
  dialog.returnValue = "";
  dialog.showModal();
  return new Promise((resolve) =>
    dialog.addEventListener("close", () => resolve(dialog.returnValue === "yes"), { once: true }),
  );
}
function nav(view: View) {
  return `<button data-view="${view}" title="${views[view].name}">${icon(views[view].icon, 18)}<span>${views[view].name}</span></button>`;
}
function windowButton(id: string, name: string, glyph: Icon) {
  return `<button id="tb-${id}" title="${name}" aria-label="${name}">${icon(glyph, 14)}</button>`;
}
function shell(): void {
  document.getElementById("app")!.innerHTML = `
    <div class="titlebar" data-wails-drag>
      <div class="tb-left">${mark}<strong>WayerPC</strong><span class="tb-context">Desktop workspace</span></div>
      <div class="tb-right">${!isWails() ? '<span class="preview-label">Browser preview</span>' : ""}
        ${windowButton("min", "Minimize", "minus")}${windowButton("max", "Maximize", "max")}${windowButton("close", "Close", "close")}
      </div>
    </div>
    <div class="body">
      <nav class="sidebar" aria-label="Workspace navigation">
        <div class="brand">${mark}<div><b>Wayer<span>PC</span></b><small>TRANSFER DESKTOP</small></div></div>
        <div class="nav-label">Workspace</div>
        ${nav("files")}${nav("import")}${nav("console")}
        <div class="nav-label system-label">System</div>${nav("settings")}
        <div class="spacer"></div>
        <div class="connection">
          <div class="nav-label">Local connection</div>
          <div class="link-diagram" aria-hidden="true"><svg viewBox="0 0 174 44" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="10" y="7" width="17" height="29" rx="3"/><path d="M15 10h6m-4 22h3"/><path d="M35 21h96" stroke-dasharray="2 4"/><path d="m80 17 4 4-4 4m6-8 4 4-4 4" stroke="#e9956b"/><rect x="137" y="9" width="25" height="18" rx="1.2"/><path d="m136 29-4 4h35l-4-4"/></svg></div>
          <div class="link-state"><i class="status-dot" id="link-dot"></i><strong id="link-state">Checking server</strong></div>
          <span class="link-addr" id="link-addr">—</span>
        </div>
        <button id="nav-quit" title="Exit workspace">${icon("exit", 17)}<span>Exit workspace</span></button>
      </nav>
      <div class="main-shell">
        <main class="view"><div class="contextbar"><div>${icon("grid", 14)} Workspace <span class="slash">/</span> <strong id="context-view"></strong></div><span class="context-local">${icon("monitor", 14)} This device</span></div><div id="view"></div></main>
        <footer class="statusbar"><span>${icon("drive", 14)}<span id="storage-path">Local storage</span></span><span>WayerPC <b id="tb-ver">v${APP_VERSION}</b></span></footer>
      </div>
    </div>
    <div id="toasts" class="toasts" role="status"></div>
    <dialog id="confirm" class="dialog" aria-labelledby="confirm-title"><form method="dialog"><div class="eyebrow">Workspace action</div><h3 id="confirm-title">Confirm change</h3><p id="confirm-text"></p><div class="row end"><button value="no" class="btn ghost" autofocus>Cancel</button><button value="yes" class="btn primary">Confirm</button></div></form></dialog>`;
}
function boot(): void {
  shell();
  let unmount = () => {};
  const go = (v: View) => {
    unmount();
    document.querySelectorAll<HTMLButtonElement>("[data-view]").forEach((b) => {
      b.classList.toggle("on", b.dataset.view === v);
      if (b.dataset.view === v) b.setAttribute("aria-current", "page");
      else b.removeAttribute("aria-current");
    });
    document.getElementById("context-view")!.textContent = views[v].name;
    document.querySelector(".view")!.scrollTop = 0;
    // Keep in-flight callbacks attached to their original (possibly detached)
    // view; a delayed settings/import response must not query the next screen.
    const pane = document.createElement("div");
    document.getElementById("view")!.replaceChildren(pane);
    unmount = views[v].mount(pane, ctx);
  };
  document
    .querySelectorAll<HTMLButtonElement>("[data-view]")
    .forEach((b) => (b.onclick = () => go(b.dataset.view as View)));
  const native = (fn: () => void) => () =>
    isWails() ? fn() : toast("Window controls are available in the desktop app.");
  document.getElementById("nav-quit")!.onclick = native(win.quit);
  document.getElementById("tb-min")!.onclick = native(win.min);
  document.getElementById("tb-max")!.onclick = native(win.toggleMax);
  document.getElementById("tb-close")!.onclick = native(win.quit);
  document.addEventListener("keydown", (e) => {
    if (!e.ctrlKey || document.querySelector("dialog[open]")) return;
    const map: Record<string, View> = { "1": "console", "2": "import", "3": "files", "4": "settings" };
    if (map[e.key]) {
      e.preventDefault();
      go(map[e.key]);
    }
  });
  const status = (st: Status) => {
    document.getElementById("link-state")!.textContent = st.server.running
      ? "Server online"
      : "Server offline";
    document.getElementById("link-dot")!.classList.toggle("online", st.server.running);
    document.getElementById("link-addr")!.textContent = st.server.addr || "Not connected";
    document.getElementById("storage-path")!.textContent = st.dataRoot || "No data folder selected";
  };
  onEvent("stats", status);
  api
    .getStatus()
    .then(status)
    .catch(() => {});
  api
    .getVersion()
    .then((v) => (document.getElementById("tb-ver")!.textContent = `v${v.version}`))
    .catch(() => {});
  go("files");
}
document.readyState === "loading" ? document.addEventListener("DOMContentLoaded", boot) : boot();
