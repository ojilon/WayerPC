// In-memory browser workspace. Native requests never need these fixture files.
import type { FileItem, Preview, Segment, Status, StorageInfo } from "./api";
import { APP_VERSION } from "./version";
import alpine from "./assets/demo/alpine.jpg";
import dunes from "./assets/demo/dunes.jpg";

type Area = Exclude<Segment, "catalog">;
type DemoFile = { rel: string; size: number; modTime: string; preview: Preview; category?: string };
const now = Date.now();
const day = (days: number) => new Date(now - days * 86400_000).toISOString();
const photo = (src: string) => ({ count: 0, thumbnail: src });
const text = (excerpt: string) => ({ count: 0, excerpt });
const file = (
  rel: string,
  size: number,
  age: number,
  preview: Preview,
  category?: string,
): DemoFile => ({ rel, size, modTime: day(age), preview, category });
const data: Record<Area, DemoFile[]> = {
  received: [
    file(
      "documents/Design brief.docx",
      126000,
      2,
      text(
        "Design brief. An identity system for a small, independent design studio. Start with a simple mark and a warm, natural palette.",
      ),
    ),
    file(
      "documents/Reading list.md",
      824,
      3,
      text("Reading list. Ways of Seeing; The Art of Noticing; On Photography."),
    ),
    file("images/Alpine lake.jpg", 3420000, 2, photo(alpine)),
    file("images/Layout sketch.svg", 82100, 3, { count: 0 }),
    file(
      "presentations/Studio introduction.pptx",
      1680000,
      3,
      text("Studio introduction. A collection of ideas, experiments and works in progress."),
    ),
    file("Dune study.jpg", 2489000, 0, photo(dunes), "images"),
    file(
      "Field notes.md",
      4230,
      0.7,
      text("Notes from the field — light, texture, and the changing landscape."),
      "documents",
    ),
    file(
      "Project overview.pptx",
      1910000,
      1,
      text("Project overview. A first look at the goals, timeline and next steps for our studio."),
      "presentations",
    ),
    file("Reference pack.zip", 7128000, 2, { count: 0 }),
  ],
  shared: [
    file(
      "documents/Handoff notes.txt",
      1932,
      1,
      text(
        "Handoff notes. The latest review is ready for the team. Check the shared references before starting.",
      ),
    ),
    file(
      "Review slides.pptx",
      1870000,
      0,
      text("Weekly review. Milestones, decisions, and open questions for the next session."),
      "presentations",
    ),
  ],
};
let dataRoot = "D:/WayerPC/data";
const catalog = new Map<string, DemoFile>();
const external = [
  file(
    "D:/Studio/Travel journal.txt",
    2052,
    2,
    text("Travel journal. Early morning by the lake, with fresh snow on the ridgeline."),
  ),
  file("D:/Studio/Reading notes.md", 1200, 3, text("Ideas for the next edition of the field guide.")),
];
catalog.set(external[0].rel, external[0]);
// A catalog row is a reference to the *same* file, not another copy.
const registered = data.received.find((f) => f.rel === "Dune study.jpg")!;
catalog.set(`${dataRoot}/received/${registered.rel}`, registered);
const basename = (p: string) => p.split("/").pop()!;
const full = (a: Area, rel: string) => `${dataRoot}/${a}/${rel}`;
function list(a: Area, rel: string): FileItem[] {
  const prefix = rel ? `${rel}/` : "",
    items = new Map<string, FileItem>();
  for (const f of data[a]) {
    if (!f.rel.startsWith(prefix)) continue;
    const rest = f.rel.slice(prefix.length),
      name = rest.split("/")[0],
      isDir = rest.includes("/");
    items.set(name, {
      name,
      path: full(a, prefix + name),
      size: isDir ? 0 : f.size,
      modTime: f.modTime,
      isDir,
    });
  }
  return [...items.values()];
}
function preview(seg: Segment, item: string): Preview {
  if (seg === "catalog") return catalog.get(item)?.preview || { count: 0 };
  const f = data[seg].find((f) => f.rel === item);
  if (f) return f.preview;
  const children = list(seg, item),
    sample = data[seg].find((f) => f.rel.startsWith(item + "/"));
  return {
    ...sample?.preview,
    sample: sample && basename(sample.rel),
    count: children.length,
    children: children.slice(0, 3).map((c) => c.name),
  };
}
function organize(a: Area) {
  let moved = 0,
    skipped = 0;
  for (const f of data[a]) {
    if (f.rel.includes("/")) continue;
    if (!f.category) {
      skipped++;
      continue;
    }
    const old = full(a, f.rel);
    f.rel = `${f.category}/${f.rel}`;
    moved++;
    if (catalog.delete(old)) catalog.set(full(a, f.rel), f);
  }
  emit("catalog-changed");
  return { moved, skipped, duplicates: 0 };
}

type Handler = (data: any) => void;
const subs = new Map<string, Set<Handler>>();
function emit(event: string, value: unknown = null) {
  subs.get(event)?.forEach((h) => h(value));
}
let running = true,
  start = now - 3600_000,
  clock = 0;
const logs = ["[SERVER] Browser preview — showing a sample workspace."];
function log(s: string) {
  logs.push(s);
  if (logs.length > 2000) logs.shift();
  emit("log", s);
}
function mockStatus(): Status {
  return {
    server: {
      running,
      addr: "0.0.0.0:5000",
      active: 0,
      total: 3,
      bytesSent: 245000,
      bytesReceived: 1820000,
      startTimeUnix: start / 1000,
      uptimeSecs: running ? Math.floor((Date.now() - start) / 1000) : 0,
    },
    dataRoot,
    shared: full("shared", ""),
    received: full("received", ""),
    onboarded: true,
    diskUsage: [...data.received, ...data.shared].reduce((n, f) => n + f.size, 0),
    catalogSize: catalog.size,
  };
}
function setRunning(on: boolean) {
  if (on && !running) start = Date.now();
  running = on;
  const msg = running ? "Server started" : "Server stopped";
  log(`[SERVER] ${msg}`);
  emit("stats", mockStatus());
  return msg;
}
const settings = new Map<string, string>();
const handlers: Record<string, (...args: any[]) => any> = {
  GetVersion: () => ({
    appName: "WayerPC",
    version: APP_VERSION,
    protocolVersion: 1,
    description: "Phone to PC file transfer over a local hotspot.",
  }),
  GetStatus: mockStatus,
  StartServer: () => setRunning(true),
  StopServer: () => setRunning(false),
  GetLogs: () => [...logs],
  ClearLogs: () => {
    logs.length = 0;
  },
  SearchUser: (q: string) =>
    external
      .filter((f) => basename(f.rel).toLowerCase().includes(q.toLowerCase()))
      .map((f) => ({ name: basename(f.rel), path: f.rel })),
  SearchApp: (q: string) =>
    (["shared", "received"] as Area[]).flatMap((a) =>
      data[a]
        .filter((f) => basename(f.rel).toLowerCase() === q.toLowerCase())
        .map((f) => ({ name: basename(f.rel), path: full(a, f.rel) })),
    ),
  CatalogList: () =>
    [...catalog].map(([path, f], i) => ({
      id: i + 1,
      path,
      name: basename(path),
      sizeBytes: f.size,
      importedAt: f.modTime,
      exists: true,
    })),
  CatalogAddPaths: (paths: string[]) => {
    let added = 0;
    for (const p of paths) {
      const f = external.find((f) => f.rel === p);
      if (f) {
        catalog.set(p, f);
        added++;
      }
    }
    emit("catalog-changed");
    return { added, skipped: paths.length - added };
  },
  CatalogAddFolder: () => handlers.CatalogAddPaths(external.map((f) => f.rel)),
  CatalogRemove: (p: string) => {
    catalog.delete(p);
    emit("catalog-changed");
  },
  ListReceived: () => list("received", ""),
  ListShared: () => list("shared", ""),
  ListFolder: list,
  GetFilePreview: preview,
  OrganizeReceived: () => organize("received"),
  OrganizeShared: () => organize("shared"),
  GetStorageInfo: (): StorageInfo => ({
    ...mockStatus(),
    installDir: "D:/WayerPC",
    dbPath: `${dataRoot}/Data/wayerpc.db`,
  }),
  SetDataRoot: (dir: string) => {
    dataRoot = dir;
    emit("stats", mockStatus());
    return handlers.GetStorageInfo();
  },
  PickFolder: () => "",
  PickFiles: () => null,
  RevealInExplorer: () => "Open the desktop app to reveal files on disk.",
  GetSetting: (k: string) => settings.get(k) || "",
  SetSetting: (k: string, v: string) => settings.set(k, v),
};
export async function mockCall<T>(method: string, ...args: any[]): Promise<T> {
  const h = handlers[method];
  if (!h) throw new Error(`Unknown preview action: ${method}`);
  return h(...args) as T;
}
export function mockOn(event: string, cb: Handler): () => void {
  if (!clock) clock = window.setInterval(() => emit("stats", mockStatus()), 2000);
  if (!subs.has(event)) subs.set(event, new Set());
  subs.get(event)!.add(cb);
  return () => subs.get(event)?.delete(cb);
}
