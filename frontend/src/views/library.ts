import { api, fmtDate, onEvent, type Ctx, type FileItem, type Preview, type Segment } from "../api";
import { bytes, esc, icon } from "../ui";
import { fileArt, fileKind, folderArt, visiblePreviews } from "../previews";

type Item = FileItem & { missing?: boolean };
type Sort = "date" | "name" | "size";
const labels = { received: "Received", shared: "Shared", catalog: "Imported catalog" };
const join = (rel: string, name: string) => (rel ? `${rel}/${name}` : name);
const count = (n: number, what: string) => `${n} ${what}${n === 1 ? "" : "s"}`;
const prettyDir = (name: string) =>
  ["images", "documents", "presentations"].includes(name) ? name[0].toUpperCase() + name.slice(1) : name;
const dateFormat = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  year: "numeric",
});
const dateLabel = (iso: string) => {
  const d = new Date(iso);
  return !iso || Number.isNaN(d.valueOf()) ? "—" : dateFormat.format(d);
};

function empty(title: string, sub: string) {
  return `<div class="empty"><span>${icon("library", 24)}</span><strong>${esc(title)}</strong><p>${esc(sub)}</p></div>`;
}
function folderSection(n: number, path: string) {
  if (!n) return "";
  return `<section class="folder-section">
    <div class="section-head">
      <h2>Folders <small>${String(n).padStart(2, "0")}</small></h2>
      <span class="path-caption">${icon("library", 13)} ${esc(path)}/</span>
    </div>
    <div class="folder-grid"></div>
  </section>`;
}
function filesSection(which: Segment, n: number, hasFolders: boolean) {
  let listing: string;
  if (n) {
    listing = `<div class="file-list" role="table" aria-label="Files">
      <div class="file-columns file-heading" role="row">
        <span role="columnheader">File name</span><span class="type-col" role="columnheader">Type</span>
        <span class="size-col" role="columnheader">Size</span>
        <span class="date-col" role="columnheader">${which === "catalog" ? "Imported" : "Modified"}</span>
        <span role="columnheader" class="sr-only">Actions</span>
      </div></div>`;
  } else if (which === "catalog") {
    listing = empty("No imported files", "Use Import files to register files without copying them.");
  } else if (hasFolders) {
    listing = empty("No loose files", "Open a folder above to browse its contents.");
  } else {
    listing = empty(
      "This folder is empty",
      which === "received"
        ? "Files sent from your phone appear here."
        : "Files placed in this shared folder appear here.",
    );
  }
  return `<section class="files-section"><div class="section-head">
    <h2>${which === "catalog" ? "Catalog entries" : "Files"} <small>${String(n).padStart(2, "0")}</small></h2>
    <label class="sort-label">${icon("sort", 15)} Sort by
      <select id="f-sort" aria-label="Sort files by">
        <option value="date">Newest</option><option value="name">Name</option><option value="size">Size</option>
      </select>${icon("down", 11)}
    </label></div>${listing}</section>`;
}

export function mountLibrary(root: HTMLElement, ctx: Ctx): () => void {
  root.innerHTML = `<section class="page library-page">
    <header class="page-head"><div><div class="eyebrow">Storage workspace</div><h1>File library</h1><p class="muted">Browse, preview and organize your local files.</p></div>
      <div class="row head-actions"><button id="f-refresh" class="btn ghost">${icon("refresh")} Refresh</button><button id="f-organize" class="btn primary" title="Organize this storage area by file type">${icon("organize")} Organize files</button></div>
    </header>
    <div class="library-tabs" aria-label="Library locations">${(["received", "shared", "catalog"] as Segment[]).map((s) => `<button data-seg="${s}">${icon(s)} ${labels[s]}</button>`).join("")}</div>
    <div id="f-crumb" class="crumb" aria-label="Folder path"></div>
    <div id="f-content" aria-busy="true"><div class="empty">Loading files…</div></div>
    <dialog class="dialog preview-dialog" id="f-preview" aria-labelledby="preview-name"></dialog>
  </section>`;
  const $ = <T extends HTMLElement>(s: string) => root.querySelector<T>(s)!;
  const content = $("#f-content"),
    crumb = $("#f-crumb"),
    organize = $<HTMLButtonElement>("#f-organize");
  const dialog = $<HTMLDialogElement>("#f-preview");
  let seg: Segment = "received",
    rel = "",
    sort: Sort = "date",
    generation = 0;
  let previews = visiblePreviews();

  function reveal(path: string) {
    api
      .reveal(path)
      .then((msg) => {
        if (msg !== "ok") ctx.toast(msg);
      })
      .catch((e) => ctx.toast(String(e)));
  }
  function location(folder: string) {
    content.innerHTML = `<div class="empty">Loading files…</div>`;
    rel = folder;
    void paint();
  }
  function paintCrumb() {
    crumb.replaceChildren();
    crumb.hidden = !rel || seg === "catalog";
    if (crumb.hidden) return;
    const parts = rel.split("/");
    let path = "";
    for (const [i, name] of [labels[seg], ...parts].entries()) {
      if (i) {
        path = join(path, name);
        crumb.insertAdjacentHTML("beforeend", icon("right", 11));
      }
      const to = path;
      const b = document.createElement("button");
      b.textContent = name;
      b.disabled = i === parts.length;
      b.onclick = () => location(to);
      crumb.appendChild(b);
    }
  }
  function inspect(f: Item, p: Preview) {
    dialog.innerHTML = `<div class="row between"><div class="eyebrow">File preview</div><button class="icon-btn close-dialog" aria-label="Close preview">${icon("close")}</button></div>
      <h2 id="preview-name">${esc(f.name)}</h2><div class="inspect-content"></div>
      <dl><dt>Location</dt><dd>${esc(f.path)}</dd><dt>Size</dt><dd>${bytes(f.size)}</dd><dt>${seg === "catalog" ? "Imported" : "Modified"}</dt><dd>${esc(fmtDate(f.modTime))}</dd></dl>
      <button class="btn primary reveal-preview" ${f.missing ? "disabled" : ""}>${icon("reveal")} Reveal in folder</button>`;
    const stage = dialog.querySelector<HTMLElement>(".inspect-content")!;
    if (p.thumbnail) {
      const img = new Image();
      img.src = p.thumbnail;
      img.alt = `Preview of ${f.name}`;
      stage.append(img);
    } else
      stage.textContent =
        p.excerpt ||
        (f.missing ? "This file is missing on disk." : "No content preview available for this file.");
    dialog.querySelector<HTMLButtonElement>(".close-dialog")!.onclick = () => dialog.close();
    dialog.querySelector<HTMLButtonElement>(".reveal-preview")!.onclick = () => reveal(f.path);
    if (!dialog.open) dialog.showModal();
  }
  async function paint() {
    const id = ++generation,
      which = seg,
      here = rel;
    previews.stop();
    previews = visiblePreviews();
    if (dialog.open) dialog.close();
    root.querySelectorAll<HTMLButtonElement>("[data-seg]").forEach((b) => {
      b.classList.toggle("on", b.dataset.seg === seg);
      b.setAttribute("aria-pressed", String(b.dataset.seg === seg));
    });
    organize.hidden = which === "catalog" || !!here;
    paintCrumb();
    content.setAttribute("aria-busy", "true");
    content.inert = true;
    let items: Item[];
    try {
      items =
        which === "catalog"
          ? (await api.catalogList()).map((c) => ({
              name: c.name,
              path: c.path,
              size: c.sizeBytes,
              modTime: c.importedAt,
              isDir: false,
              missing: !c.exists,
            }))
          : await api.listFolder(which, here);
    } catch (e) {
      if (id === generation) {
        content.innerHTML = empty("Could not read this location", String(e));
        content.inert = false;
        content.setAttribute("aria-busy", "false");
      }
      return;
    }
    if (id !== generation) return;
    const dirs = items.filter((f) => f.isDir).sort((a, b) => a.name.localeCompare(b.name));
    const files = items
      .filter((f) => !f.isDir)
      .sort(
        (a, b) =>
          (sort === "size"
            ? b.size - a.size
            : sort === "date"
              ? (Date.parse(b.modTime) || 0) - (Date.parse(a.modTime) || 0)
              : 0) || a.name.localeCompare(b.name),
      );
    const key = (f: Item) => (which === "catalog" ? f.path : join(here, f.name));
    content.innerHTML =
      folderSection(dirs.length, here ? join(which, here) : which) +
      filesSection(which, files.length, !!dirs.length);
    const select = $<HTMLSelectElement>("#f-sort");
    select.value = sort;
    select.onchange = () => {
      sort = select.value as Sort;
      void paint();
    };
    const grid = root.querySelector(".folder-grid");
    dirs.forEach((f, index) => {
      const el = document.createElement("button");
      el.className = "folder-entry";
      el.title = `Open ${f.name}`;
      el.innerHTML = `${folderArt(f.name, index)}<span class="folder-caption"><strong>${esc(prettyDir(f.name))}</strong>${icon("right", 14)}</span><span class="folder-detail">Folder</span>`;
      el.onclick = () => location(key(f));
      grid!.append(el);
      previews.add(el, async () => {
        const p = await api.preview(which, key(f));
        if (id !== generation) return;
        el.querySelector(".folder-stage")!.outerHTML = folderArt(f.name, index, p);
        const detail = el.querySelector(".folder-detail")!;
        detail.textContent = `${p.count}${p.more ? "+" : ""} item${p.count === 1 && !p.more ? "" : "s"}${p.children?.length ? "  ·  " + p.children[0] : ""}`;
        el.title = `Open ${f.name}${p.children?.length ? " — " + p.children.join(", ") : ""}`;
      });
    });
    const list = root.querySelector(".file-list");
    for (const f of files) {
      const el = document.createElement("div");
      el.className = "file-columns file-row";
      el.setAttribute("role", "row");
      const kind = fileKind(f.name),
        ext = f.name.includes(".") ? f.name.split(".").pop()!.toUpperCase() : "";
      el.innerHTML = `<div class="file-identity" role="cell"><button class="inspect" aria-label="Preview ${esc(f.name)}">${fileArt(f.name)}<span class="file-copy"><strong>${esc(f.name)}</strong><small class="snippet ${f.missing ? "missing" : ""}"></small></span></button></div>
        <span class="type-col" role="cell"><i class="type-tick ${kind.style}"></i>${kind.label}</span><span role="cell" class="size-col">${bytes(f.size)}</span><time role="cell" class="date-col">${esc(dateLabel(f.modTime))}</time>
        <div class="file-actions" role="cell"><button class="icon-btn reveal" title="Reveal in folder" aria-label="Reveal ${esc(f.name)} in folder" ${f.missing ? "disabled" : ""}>${icon("reveal", 15)}</button>${which === "catalog" ? `<button class="icon-btn danger remove" title="Remove from catalog" aria-label="Remove ${esc(f.name)} from catalog">${icon("trash", 15)}</button>` : ""}</div>`;
      const snippet = el.querySelector<HTMLElement>(".snippet")!;
      snippet.textContent = f.missing
        ? "Missing on disk"
        : which === "catalog"
          ? f.path
          : `${ext || "Local"} file`;
      el.querySelector<HTMLElement>(".inspect")!.title = f.path;
      let pending: Promise<Preview> | undefined;
      const load = (): Promise<Preview> =>
        (pending ??= !f.missing
          ? api.preview(which, key(f)).catch(() => ({ count: 0 }))
          : Promise.resolve({ count: 0 }));
      el.querySelector<HTMLButtonElement>(".inspect")!.onclick = async () => {
        const p = await load();
        if (generation === id) inspect(f, p);
      };
      el.querySelector<HTMLButtonElement>(".reveal")!.onclick = () => reveal(f.path);
      const remove = el.querySelector<HTMLButtonElement>(".remove");
      if (remove)
        remove.onclick = async () => {
          if (!(await ctx.confirm(`Remove ${f.name} from the catalog? The file stays on disk.`))) return;
          try {
            await api.catalogRemove(f.path);
            ctx.toast("Removed from catalog");
          } catch (e) {
            ctx.toast(String(e));
          }
        };
      list!.append(el);
      previews.add(el, async () => {
        const p = await load();
        if (generation !== id) return;
        el.querySelector(".file-thumb")!.outerHTML = fileArt(f.name, p);
        if (p.excerpt) snippet.textContent = p.excerpt;
      });
    }
    content.inert = false;
    content.setAttribute("aria-busy", "false");
  }
  root.querySelectorAll<HTMLButtonElement>("[data-seg]").forEach(
    (b) =>
      (b.onclick = () => {
        seg = b.dataset.seg as Segment;
        location("");
      }),
  );
  $("#f-refresh").onclick = () => {
    void paint();
  };
  organize.onclick = async () => {
    if (seg === "catalog") return;
    organize.disabled = true;
    try {
      const r = await (seg === "received" ? api.organizeReceived() : api.organizeShared());
      ctx.toast(
        `${count(r.moved, "file")} moved · ${count(r.duplicates, "duplicate")} merged · ${r.skipped} skipped`,
      );
    } catch (e) {
      ctx.toast(String(e));
    } finally {
      organize.disabled = false;
      if (organize.isConnected) void paint();
    }
  };
  const off = onEvent("catalog-changed", () => void paint());
  void paint();
  return () => {
    generation++;
    previews.stop();
    if (dialog.open) dialog.close();
    off();
  };
}
