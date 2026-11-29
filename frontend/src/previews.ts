import type { Preview } from "./api";
import { esc, icon, type Icon } from "./ui";

export function fileKind(name: string): { style: string; label: string; icon: Icon } {
  const dot = name.lastIndexOf(".");
  const ext = dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
  if (/^(jpe?g|gif|png|webp|bmp|svg|hei[cf]|tiff?|ico|raw|cr2|nef)$/.test(ext))
    return { style: "photo", label: "Image", icon: "image" };
  if (/^(pptx?|odp|key)$/.test(ext)) return { style: "slide", label: "Presentation", icon: "slides" };
  if (/^(zip|rar|7z|gz|tar)$/.test(ext)) return { style: "archive", label: "Archive", icon: "archive" };
  if (/^(pdf|docx?|txt|rtf|odt|md|csv|xlsx?|ods|epub|pages)$/.test(ext))
    return { style: "paper", label: "Document", icon: "document" };
  return { style: "other", label: "File", icon: "file" };
}

// Text is always escaped, including inside the tiny printed page. Never embed
// an original document, SVG, iframe, OS path, or document-supplied resource.
function sample(name: string, p?: Preview) {
  const kind = fileKind(name);
  if (p?.thumbnail) return `<img alt="" src="${esc(p.thumbnail)}" draggable="false">`;
  if (p?.excerpt)
    return `<span class="mini-page ${kind.style}"><b>${esc(name.replace(/\.[^.]+$/, ""))}</b><span>${esc(p.excerpt)}</span></span>`;
  return `<span class="type-glyph ${kind.style}">${icon(kind.icon, 24)}</span>`;
}
export function fileArt(name: string, p?: Preview) {
  return `<span class="file-thumb ${fileKind(name).style}">${sample(name, p)}</span>`;
}
const covers = new Map<string, { style: string; symbol: Icon; label: string }>([
  ["documents", { style: "paper", symbol: "document", label: "DOC" }],
  ["images", { style: "photo", symbol: "image", label: "IMG" }],
  ["presentations", { style: "slide", symbol: "slides", label: "SLD" }],
]);
export function folderArt(name: string, index: number, p?: Preview) {
  const { style, symbol, label } = covers.get(name) ?? {
    style: "other",
    symbol: "library",
    label: "DIR",
  };
  const nameOnSheet = p?.sample || p?.children?.[0];
  const other = p?.children?.find((child) => child !== nameOnSheet);
  return `<span class="folder-stage ${style}" aria-hidden="true">
    <span class="stage-index">DIR <i>/</i> ${String(index + 1).padStart(2, "0")}</span><span class="stage-cross">+</span>
    <span class="physical-folder">
      <span class="folder-back"></span>
      ${other ? `<span class="folder-sheet rear-sheet">${esc(other)}</span>` : ""}
      ${nameOnSheet ? `<span class="folder-sheet front-sheet">${sample(nameOnSheet, p)}</span>` : ""}
      <span class="folder-face"><span class="folder-symbol">${icon(symbol, 16)}</span><span class="folder-sticker">${label}<i></i></span></span>
    </span></span>`;
}

// A large library should not decode hundreds of images merely to draw its
// filenames. Drop queued work when the segment, folder, or view changes.
export function visiblePreviews() {
  const jobs = new WeakMap<Element, () => Promise<void>>();
  const queue: (() => Promise<void>)[] = [];
  let active = 0,
    stopped = false;
  const drain = () => {
    while (!stopped && active < 2 && queue.length) {
      const job = queue.shift()!;
      active++;
      job()
        .catch(() => {})
        .finally(() => {
          active--;
          drain();
        });
    }
  };
  const observer = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        if (!e.isIntersecting) continue;
        observer.unobserve(e.target);
        const job = jobs.get(e.target);
        if (job) queue.push(job);
      }
      drain();
    },
    { rootMargin: "120px" },
  );
  return {
    add(el: Element, job: () => Promise<void>) {
      jobs.set(el, job);
      observer.observe(el);
    },
    stop() {
      stopped = true;
      queue.length = 0;
      observer.disconnect();
    },
  };
}
