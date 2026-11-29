// Small inline symbols keep the desktop UI self-contained (no icon font/CDN).
const paths = {
  library: '<path d="M3 7V5h6l2 2h10v12H3z"/><path d="M3 10h18"/>',
  import: '<path d="M12 3v12m-4-4 4 4 4-4M4 15v5h16v-5"/>',
  console: '<rect x="3" y="4" width="18" height="16" rx="1"/><path d="m6.5 9 3 3-3 3m5 0H17"/>',
  settings:
    '<path d="m9 5 1-2h4l1 2 2 1 2-.2 2 3.4-1.4 1.8v2l1.4 1.8-2 3.4-2-.2-2 1-1 2h-4l-1-2-2-1-2 .2-2-3.4L4.4 13v-2L3 9.2l2-3.4 2 .2z"/><circle cx="12" cy="12" r="3"/>',
  exit: '<path d="M10 4H4v16h6m-1-8h12m-4-4 4 4-4 4"/>',
  drive: '<path d="M5.5 5h13l3 9v5h-19v-5zM3 14h18m-5 2.5h2"/>',
  grid: '<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>',
  refresh: '<path d="M20 9a8 8 0 0 0-14-3L3.5 9M3 4v5h5m-4 6a8 8 0 0 0 14 3l2.5-3m.5 5v-5h-5"/>',
  organize: '<path d="M4 4h7v5H4zm9 11h7v5h-7zm-6-6v8.5h6M14 6.5h6m-3-3 3 3-3 3"/>',
  received: '<path d="m3 13 3-8h3m6 0h3l3 8v6H3zM3 13h5l2 3h4l2-3h5M12 2v9M9 8l3 3 3-3"/>',
  shared: '<path d="M3 10h8v10H3zm8 6h9v-5m-6-3 4-4 4 4m-4-4v9"/>',
  catalog: '<path d="m4 5-1 14m5-14v14m4-14v14m3-13 4-1 3 14-4 1z"/>',
  reveal: '<path d="M14 3h7v7m0-7L10 14M10 5H4v15h15v-6"/>',
  right: '<path d="m9 5 7 7-7 7"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  document: '<path d="M5 3h9l5 5v13H5zM14 3v6h5M8 13h8m-8 4h6"/>',
  image:
    '<rect x="3" y="4" width="18" height="16" rx="1"/><circle cx="8" cy="9" r="1.5"/><path d="m4 18 5-5 3 3 4-6 5 6"/>',
  slides: '<path d="M3 4h18v13H3zm9 13v4m-5 0 5-3 5 3M7 13V9m4 4v-2m4 2V7"/>',
  file: '<path d="M5 3h9l5 5v13H5zM14 3v6h5"/>',
  archive: '<path d="M3 4h18v5H3zm2 5h14v12H5zm4 4h6"/>',
  trash: '<path d="M3 6h18M8 6V3h8v3M6 6l1 15h10l1-15M10 10v7m4-7v7"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  minus: '<path d="M5 12h14"/>',
  max: '<rect x="5" y="5" width="14" height="14"/>',
  sort: '<path d="M3 6h17M3 12h12M3 18h7"/>',
  monitor: '<rect x="2.5" y="4" width="19" height="13" rx="1"/><path d="M12 17v4m-5 0h10"/>',
} as const;
export type Icon = keyof typeof paths;
export function icon(name: Icon, size = 16): string {
  return `<svg class="icon" aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${paths[name]}</svg>`;
}
// The same local artwork is the favicon and the source for native app icons.
export const mark = `<img class="brand-mark" src="${import.meta.env.BASE_URL}wayer-icon.svg" width="40" height="40" alt="" draggable="false">`;
export function esc(s: string): string {
  return s.replace(
    /[&<>"']/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!,
  );
}
export function bytes(n: number): string {
  if (n < 1024) return `${n} B`;
  const i = Math.min(4, Math.floor(Math.log(n) / Math.log(1024)));
  return `${Number((n / 1024 ** i).toFixed(1))} ${["B", "KB", "MB", "GB", "TB"][i]}`;
}
