# 03 — Desktop workspace

WayerPC uses a frameless Wails window with a Vite/TypeScript frontend. The
library opens first. The title strip is draggable except for its window
controls, and the status bar shows the current storage root and build.
Navigation, controls, and file rows use flat surfaces, fine dividers, and
visible keyboard focus. Dialogs support Escape and keyboard navigation.

| Source (`frontend/src/`) | Responsibility |
|---|---|
| `main.ts`, `ui.ts`, `styles.css` | Window controls, sidebar, routing, icons, layout, notices and confirmations |
| `api.ts` | Typed calls into `window.go.main.App` and Wails event subscriptions |
| `dev-mock.ts` | In-memory browser workspace, separate Received/Shared trees and a catalog of references |
| `views/library.ts`, `previews.ts` | Folder navigation, sorting, organizing, previews, reveal and catalog removal |
| `views/import.ts` | Search, selection, OS pickers and registering paths without copying files |
| `views/console.ts` | Connection status, traffic counters, activity log and server controls |
| `views/settings.ts` | Storage location/relocation, host/port and version |

## Files

`ListFolder(which, rel)` lists just the immediate visible entries. Opening a
folder updates the breadcrumb; selecting a file opens its preview and details.
`GetFilePreview` is a separate, lazy request, scoped to the selected root or
an exact registered catalog path. The backend returns only bounded thumbnail
and plain-text data. Off-screen entries do not hold up the list. Stale list
responses and queued previews are discarded on navigation.

`OrganizeReceived` and `OrganizeShared` operate at their respective roots.
The UI reports moves, merged duplicates, and skips. Catalog removal only
unregisters the path. See [organizing and previews](../README.md#organizing-and-previews)
for the filesystem policy and supported formats.

## Running and checking the views

- `pnpm --dir frontend dev`: browser preview with sample files; no access to
  the native filesystem. The two sample photos are local demo assets. Inter
  is bundled offline, with its license in `frontend/public/licenses/`.
- `pnpm --dir frontend test`: regression check for browser-preview organization, catalog paths and separation of the two storage areas.
- `wails dev`: real Go bridge, file previews, dialogs, and storage.
- `Ctrl+1` Console, `Ctrl+2` Import, `Ctrl+3` File library, `Ctrl+4` Settings.
- Go publishes `log`, `stats`, and `catalog-changed`. Only the active view
  subscribes to view-specific events; the connection indicator is persistent.
- Quick browser check: open Images, go back via Received, preview the loose
  photo and notes, then organize twice. The second pass should move nothing.
  Shared should still have its own files. Check that catalog removal asks for
  confirmation and leaves the corresponding file in Received.
