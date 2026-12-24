import { type ReactNode, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { appText } from "@/components/admin/administratorAppsApi";
import { useProductPages } from "@/components/product/productPagesContext";
import { useOverlayLayer } from "@/lib/overlayLayer";
import type { DbProperty, Page } from "@/lib/types";
import { AppPlaceFrame } from "./AppPlaceFrame";
import styles from "./AppPropertyCell.module.css";
import { pagesPropertyEditorDrawer, usePagesApps } from "./platformPageApps";
import { PlatformSeatFrame } from "./PlatformSeatFrame";
import { POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { appBridgeRefusal } from "./appFrameBridge";
import { fieldEnter } from "@/lib/fieldKeyBoundary";

// A database cell an app draws (docs/app-platform.md 10-1): the
// property names the app and its editor; while the person may use that app
// in the page's organization, the cell shows the app's frame, no bigger than
// the cell and taking no clicks, and choosing the cell opens the editor in a
// box Leafen draws under it. The value keeps the property's own type —
// checked here before it is written — so without the app the cell is
// Leafen's own again. An app of the platform layer with the editor draws it
// in the platform's place for it (PlatformSeatFrame), the same way and in
// the same box; a page plugin of the same app id draws it only where the
// platform's doesn't give that editor, and one its organization turned off in
// its pages leaves the cells Leafen's own.

const EDITOR_HEIGHT = 240;
const EDITOR_WIDTH = 320;
const TEXT_MAX = 2000;

type Option = { id: string; name: string; color: string };

/** The value an editor sets, in the property's type, or why it can't be. */
function appCellValue(type: string, options: readonly Option[], raw: unknown): { value: unknown } | { refused: string } {
  const known = (id: unknown) => typeof id === "string" && options.some((option) => option.id === id);
  switch (type) {
    case "number":
      return raw === null || (typeof raw === "number" && Number.isFinite(raw)) ? { value: raw } : { refused: "a number or null" };
    case "checkbox":
      return typeof raw === "boolean" ? { value: raw } : { refused: "true or false" };
    case "select":
    case "status":
      return raw === null || known(raw) ? { value: raw } : { refused: "one of the property's option ids, or null" };
    case "multi_select":
      return Array.isArray(raw) && raw.length <= 100 && raw.every(known) && new Set(raw).size === raw.length
        ? { value: raw } : { refused: "a list of the property's option ids, each once" };
    default:
      return typeof raw === "string" && raw.length <= TEXT_MAX ? { value: raw } : { refused: "text of up to 2000 characters" };
  }
}

/** A property's editable value as an app's editor draws it, where its property names one, else Leafen's own (`own`). */
export function withAppEditor(prop: DbProperty, row: Page, onSet: (value: unknown) => void, own: ReactNode): ReactNode {
  return prop.config?.appEditor ? <AppPropertyCell row={row} prop={prop} editable onSet={onSet} fallback={own} /> : own;
}

export function AppPropertyCell({ row, prop, editable, onSet, fallback }: {
  row: Page;
  prop: DbProperty;
  editable: boolean;
  /** Writes a checked value. */
  onSet(value: unknown): void;
  fallback: ReactNode;
}) {
  const { t, i18n } = useTranslation("common");
  const pages = useProductPages();
  const session = pages?.session;
  const organizationId = pages?.organizationId;
  const named = prop.config?.appEditor;
  const apps = usePagesApps(session, organizationId, Boolean(session && named));
  // Drawn by an app once the apps are read, so a cell never shows one app and then another.
  const drawer = named && apps.loaded ? pagesPropertyEditorDrawer(apps, named.app, named.editor, prop.type, organizationId) : null;
  const value = row.properties?.[prop.id] ?? null;
  const options = useMemo(() => (prop.config?.options ?? []).map(({ id, name, color }) => ({ id, name, color })), [prop.config?.options]);
  const shown = JSON.stringify({ value, options });
  const cellRef = useRef<HTMLDivElement>(null);
  const boxRef = useRef<HTMLDivElement>(null);
  const displayPort = useRef<MessagePort | null>(null);
  const editorPort = useRef<MessagePort | null>(null);
  const [visible, setVisible] = useState(false);
  const [open, setOpen] = useState<{ left: number; top: number; width: number } | null>(null);
  // The box as drawn, which a line its place adds over the editor's height makes taller (PlatformSeatFrame).
  const [boxHeight, setBoxHeight] = useState(0);
  // The cell keeps focus while the app's editor is open (the frame can't
  // hear the page's keys), so it counts as the box's for Escape; pressed in
  // the editor's frame, an Escape the app left unused is told by the frame.
  const { zIndex } = useOverlayLayer(Boolean(open), { kind: "menu", ref: boxRef, onEscape: () => setOpen(null), onOutsidePress: () => setOpen(null),
    inside: () => [cellRef.current], returnFocusRef: cellRef });

  // A cell's frame opens only once the cell is on screen.
  const drawn = Boolean(drawer);
  useEffect(() => {
    const cell = cellRef.current;
    if (!cell || !drawn || visible) return undefined;
    const watch = new IntersectionObserver((entries) => { if (entries.some((entry) => entry.isIntersecting)) setVisible(true); });
    watch.observe(cell);
    return () => watch.disconnect();
  }, [drawn, visible]);
  const opened = Boolean(open);
  useLayoutEffect(() => {
    const box = boxRef.current;
    if (!opened || !box) return undefined;
    const watch = new ResizeObserver(() => setBoxHeight(box.offsetHeight));
    watch.observe(box);
    return () => watch.disconnect();
  }, [opened]);
  // The value changed here or elsewhere: both frames hear it (a platform
  // app's places hear it from their own frame, PlatformSeatFrame).
  useEffect(() => {
    const message = { type: "value", ...(JSON.parse(shown) as object) };
    displayPort.current?.postMessage(message);
    editorPort.current?.postMessage(message);
  }, [shown]);

  if (!session || !drawer) return <>{fallback}</>;
  const platform = "platform" in drawer ? drawer.platform : null;
  const usable = "plugin" in drawer ? drawer.plugin : null;
  const name = "platform" in drawer ? drawer.editor.name : appText(drawer.editor.name, i18n.language);
  const appName = "platform" in drawer ? drawer.platform.name : appText(drawer.plugin.name, i18n.language);
  const context = (place: "propertyCell" | "propertyEditor") => ({
    rowId: row.id, propertyId: prop.id, type: prop.type, editable: place === "propertyEditor" && editable, ...(JSON.parse(shown) as object),
  });
  // A platform app's place hears it as its frame says it (PlatformSeatFrame): the type by its own name.
  const seatContext = (place: "propertyCell" | "propertyEditor") => {
    const { type, ...rest } = context(place);
    return { place, propertyType: type, workspaceId: row.workspaceId, ...rest };
  };
  // The value the editor sets, written once it holds to the property's type; else why not.
  const write = (raw: unknown): string | null => {
    const checked = appCellValue(prop.type, options, raw);
    if ("refused" in checked) return checked.refused;
    onSet(checked.value);
    return null;
  };
  const choose = () => {
    if (!editable || !cellRef.current) return;
    const box = cellRef.current.getBoundingClientRect();
    const width = Math.min(Math.max(box.width, EDITOR_WIDTH), window.innerWidth - POPOVER_MARGIN * 2);
    setOpen({ left: Math.max(POPOVER_MARGIN, Math.min(box.left, window.innerWidth - width - POPOVER_MARGIN)), top: box.bottom + 4, width });
  };
  // An Escape the editor's frame told of closes the box as one pressed outside it does, the focus back on the cell.
  const closeByEscape = () => {
    setOpen(null);
    cellRef.current?.focus({ preventScroll: true });
  };
  const height = drawer.editor.height || EDITOR_HEIGHT;
  // The box stays 7 above the window's foot: as drawn, or, before, its head (37) over the editor.
  const reach = boxHeight ? boxHeight + 7 : height + 44;
  const seat = `propertyEditor/${drawer.editor.key}`;
  const cellStyle = { position: "absolute", inset: 0, height: "100%", pointerEvents: "none" } as const;
  return (
    <>
      <div ref={cellRef} className={styles.cell} role={editable ? "button" : undefined} tabIndex={editable ? 0 : undefined}
        aria-label={t("appPlace.cellLabel", { name: prop.name, editor: name })} data-app-property-cell={prop.id}
        onClick={choose} onKeyDown={(event) => { if (fieldEnter(event) || event.key === " ") { event.preventDefault(); choose(); } }}>
        {!visible ? null : platform ? (
          <PlatformSeatFrame app={platform} seat={seat} title={name} style={cellStyle} queued={false}
            context={seatContext("propertyCell")} />
        ) : usable ? (
          <AppPlaceFrame session={session} usable={usable} place="propertyCell" opens={{ surface: "propertyEditor", editor: drawer.editor.key }} shared
            title={name} style={cellStyle} context={() => context("propertyCell")} port={displayPort} />
        ) : null}
      </div>
      {open && typeof document !== "undefined" ? createPortal(
        <div ref={boxRef} className={styles.editor} role="dialog" aria-label={name} data-app-property-editor={prop.id}
          style={{ left: open.left, top: Math.min(open.top, window.innerHeight - reach), width: open.width, zIndex }}>
          <div className={styles.head}>
            <span className={styles.name}>{name}</span>
            <span className={styles.mark}>{t(platform ? "appPlace.platformMarkNamed" : "appPlace.markNamed", { app: appName })}</span>
          </div>
          {platform ? (
            <PlatformSeatFrame app={platform} seat={seat} title={name} style={{ height, flex: "0 0 auto" }} queued={false}
              context={seatContext("propertyEditor")} onSetValue={write} onCloseEditor={() => setOpen(null)} onEscape={closeByEscape} />
          ) : usable ? (
            <AppPlaceFrame session={session} usable={usable} place="propertyEditor" opens={{ surface: "propertyEditor", editor: drawer.editor.key }}
              title={name} style={{ height }} context={() => context("propertyEditor")} port={editorPort} onEscape={closeByEscape}
              extra={async (method, params) => {
                if (method === "closeEditor") {
                  setOpen(null);
                  return null;
                }
                if (method !== "setValue") throw appBridgeRefusal("unknownCall");
                const refused = write(params.value);
                if (refused) throw new Error(`invalid_value: ${refused}`);
                return null;
              }} />
          ) : null}
        </div>,
        document.body,
      ) : null}
    </>
  );
}
