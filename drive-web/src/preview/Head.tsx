// The preview's head: what is shown, its menus, what opens it and who sees
// it; and under it the tools its kind has.
import { useRef, useState, type ReactNode } from "react";
import type { DriveFile } from "../api";
import { isLocked } from "../files/keeping";
import { shownKind } from "../format";
import { t, type MessageKey } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { HeadLabels } from "../labels/HeadLabels";
import { Menu, type MenuItem } from "../Menu";
import { usePhone } from "../state";
import { ZOOM_STEPS, type Tools } from "./kinds";

export type HeadMenu = "file" | "view" | "insert" | "tools" | "help";
const names: Record<HeadMenu, MessageKey> = { file: "preview.file", view: "preview.view", insert: "preview.insert", tools: "preview.tools", help: "preview.help" };

export function Head({ file, menus, openMenu, setOpenMenu, onClose, onRename, onMove, onShortcut, onLabels, mark, opener, children }: {
  file: DriveFile | null; menus: [HeadMenu, MenuItem[]][]; openMenu: HeadMenu | null; setOpenMenu: (menu: HeadMenu | null) => void;
  onClose?: () => void; onRename: () => void; onMove?: () => void; /** Puts a shortcut to it in the person's own folders, for who may not move it. */ onShortcut?: () => void; onLabels: () => void; /** What is said of the file beside its name. */ mark?: ReactNode; opener: ReactNode; children: ReactNode;
}) {
  return (
    <div className="pv-head">
      {onClose && (
        <button className="icon-button small on-dark" aria-label={t("preview.close")} title={t("preview.close")} onClick={onClose}>
          <Icon name="close" size={20} />
        </button>
      )}
      <span className="pv-kind">{file && <KindIcon kind={shownKind(file)} size={24} />}</span>
      <div className="pv-title">
        <div className="pv-name-row">
          <button className="pv-name" title={file?.capabilities?.canRename === false ? file.name : t("menu.rename")} disabled={!file || file.capabilities?.canRename === false} onClick={onRename}>
            {file?.name ?? ""}
          </button>
          {file && isLocked(file) && <span className="pv-locked" data-tip={t("keep.lockedMark")}><Icon name="lock" size={18} label={t("keep.lockedMark")} /></span>}
          {file && <HeadLabels file={file} onPanel={onLabels} />}
          {mark}
          {file?.trashed && (
            <span className="pv-trashed">
              <Icon name="trash" size={14} /> {t("preview.inTrash")}
            </span>
          )}
        </div>
        <MenuBar menus={file ? menus : []} openMenu={openMenu} setOpenMenu={setOpenMenu} />
      </div>
      <span className="grow" />
      {onMove && (
        <button className="icon-button pv-move" aria-label={t("menu.move")} title={t("menu.move")} onClick={onMove}>
          <Icon name="move" size={24} />
        </button>
      )}
      {!onMove && onShortcut && (
        <button className="icon-button pv-move" aria-label={t("menu.addShortcut")} title={t("menu.addShortcut")} onClick={onShortcut}>
          <Icon name="shortcut" size={24} />
        </button>
      )}
      {opener}
      {children}
    </div>
  );
}

/** The head's menus under the file's name, the arrows going along them; the preview's, and that of a file read with no sign-in. */
export function MenuBar({ menus, openMenu, setOpenMenu }: { menus: [HeadMenu, MenuItem[]][]; openMenu: HeadMenu | null; setOpenMenu: (menu: HeadMenu | null) => void }) {
  const bar = useRef<HTMLDivElement>(null);
  const at = bar.current?.querySelector<HTMLElement>(`[data-menu="${openMenu}"]`)?.getBoundingClientRect();
  const items = menus.find(([name]) => name === openMenu)?.[1];
  return (
    <div className="pv-menus" role="menubar" ref={bar} aria-label={t("preview.menus")}>
      {menus.map(([name]) => (
        <button
          key={name}
          data-menu={name}
          className={`pv-menu${openMenu === name ? " on" : ""}`}
          role="menuitem"
          aria-haspopup="menu"
          aria-expanded={openMenu === name}
          onClick={() => setOpenMenu(openMenu === name ? null : name)}
          onMouseEnter={() => openMenu && openMenu !== name && setOpenMenu(name)}
          onKeyDown={(event) => {
            const by = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
            if (event.key === "ArrowDown") (event.preventDefault(), event.stopPropagation(), setOpenMenu(name));
            if (!by) return;
            event.preventDefault();
            event.stopPropagation();
            const all = [...(bar.current?.querySelectorAll<HTMLElement>("[data-menu]") ?? [])];
            all[(all.indexOf(event.currentTarget) + by + all.length) % all.length]?.focus();
          }}
        >
          {t(names[name])}
        </button>
      ))}
      {openMenu && at && items && <Menu key={openMenu} items={items} x={at.left} y={at.bottom} keep=".pv-menus" onClose={() => setOpenMenu(null)} />}
    </div>
  );
}

/** A button with a second one beside it that opens more of its kind. */
export function Split({ label, icon, sign, primary = false, items, moreLabel, dot, onClick, disabled = false }: {
  label: string; icon?: ReactNode; primary?: boolean; items: MenuItem[]; moreLabel: string; onClick?: () => void; disabled?: boolean;
  /** What stands for the whole of it in a narrow window, as the original's: a round picture, its name read out and the rest of its kind in the File menu. */
  sign: ReactNode;
  /** What a dot on it tells, where something waits. */
  dot?: string;
}) {
  const [menu, setMenu] = useState<{ end: number; y: number } | null>(null);
  const box = useRef<HTMLDivElement>(null);
  const open = () => {
    const rect = box.current?.getBoundingClientRect();
    if (rect) setMenu(menu ? null : { end: rect.right, y: rect.bottom + 2 });
  };
  return (
    <div className={`pv-split${primary ? " primary" : ""}`} ref={box}>
      <button onClick={onClick ?? open} disabled={disabled} aria-label={label} title={label} aria-haspopup={onClick ? undefined : "menu"}>
        <span className="pv-split-icon">{icon}</span>
        <span className="pv-split-sign">{sign}</span>
        <span className="pv-split-label">{label}</span>
        {!onClick && <span className="pv-split-label"><Icon name="down" size={16} /></span>}
        {dot && <span className="pv-dot" role="img" aria-label={dot} />}
      </button>
      {onClick && (
        <button className="pv-split-more" aria-label={moreLabel} title={moreLabel} aria-haspopup="menu" onClick={open}>
          <Icon name="down" size={16} />
        </button>
      )}
      {menu && <Menu items={items} end={menu.end} y={menu.y} onClose={() => setMenu(null)} />}
    </div>
  );
}

export function ToolRow({
  tools, zoom, setZoom, stepZoom, fitZoom, fitted, pages, onGo, onDownload, mayDownload, trashed = false,
  onPrint, onFull, onDetails, onComment, commentKinds, commenting, more, moreItems, mode, onHide, hidden,
}: {
  tools: Tools; zoom: number; setZoom: (zoom: number) => void; stepZoom: (by: 1 | -1) => void; fitZoom: () => void; /** The page is as wide as the window. */ fitted: boolean;
  pages: { at: number; count: number } | null; onGo: (page: number) => void;
  onDownload: () => void; mayDownload: boolean;
  /** In the trash: looked at and printed, not downloaded, as the original's. */
  trashed?: boolean; onPrint: () => void; onFull: () => void; onDetails: () => void;
  onComment?: () => void; /** A film's ways to comment, under the ▾ beside Comment. */ commentKinds?: MenuItem[];
  commenting: boolean; /** What else is done with the file, after Comment, and the same as a menu's items. */ more?: ReactNode;
  moreItems: MenuItem[]; mode?: ReactNode; onHide?: () => void; hidden: boolean;
}) {
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [kinds, setKinds] = useState<{ x: number; y: number } | null>(null);
  // On a phone, as the original's: the size's minus, its name and its plus, and the rest behind ⋮.
  const phone = usePhone();
  const [rest, setRest] = useState<{ x: number; y: number } | null>(null);
  const restItems: MenuItem[] = [
    ...(mayDownload && !trashed ? [{ label: t("preview.download"), icon: "download" as const, onSelect: onDownload }] : []),
    ...(tools.print ? [{ label: t("preview.print"), icon: "print" as const, disabled: !mayDownload, onSelect: onPrint }] : []),
    tools.details ? { label: t("view.showDetails"), icon: "info" as const, onSelect: onDetails } : { label: t("preview.fullScreen"), icon: "fullScreen" as const, onSelect: onFull },
    ...(onComment ? [{ label: t("comment.comment"), icon: "comment" as const, onSelect: onComment }] : []),
    ...moreItems,
  ];
  const [typed, setTyped] = useState<string | null>(null);
  const tool = (label: MessageKey, icon: Parameters<typeof Icon>[0]["name"], onClick: () => void, disabled = false) => (
    <button className="icon-button small on-dark" aria-label={t(label)} title={t(label)} disabled={disabled} onClick={onClick}>
      <Icon name={icon} size={20} />
    </button>
  );
  return (
    <div className="pv-tools" role="toolbar" aria-label={t("preview.toolbar")}>
      <div className="pv-tool-group first">
        {!phone && tools.pages && pages && (
          <>
            <label className="pv-page-of">
              {t("preview.page")}
              <input
                value={typed ?? String(pages.at + 1)}
                inputMode="numeric"
                aria-label={t("preview.page")}
                onFocus={(event) => event.target.select()}
                onChange={(event) => setTyped(event.target.value.replace(/\D/g, ""))}
                onBlur={() => setTyped(null)}
                onKeyDown={(event) => {
                  event.stopPropagation();
                  if (event.key === "Enter" && typed) {
                    onGo(Math.max(1, Math.min(pages.count, Number(typed))) - 1);
                    event.currentTarget.blur();
                  }
                  if (event.key === "Escape") event.currentTarget.blur();
                }}
              />
              <span>/</span>
              <span>{pages.count}</span>
            </label>
            <i className="pv-rule" />
          </>
        )}
        {!phone && mayDownload && !trashed && tool("preview.download", "download", onDownload, false)}
        {!phone && tools.print && tool("preview.print", "print", onPrint, !mayDownload)}
        {!phone && (tools.details ? tool("view.showDetails", "info", onDetails) : tool("preview.fullScreen", "fullScreen", onFull))}
        {!phone && tools.zoom && <i className="pv-rule" />}
        {tools.zoom === "image" && (
          <>
            {tool("preview.zoomOut", "zoomOut", () => stepZoom(-1), zoom <= 100)}
            {tool("preview.zoomReset", "zoomReset", () => setZoom(100), zoom === 100)}
            {tool("preview.zoomIn", "zoomIn", () => stepZoom(1), zoom >= 800)}
          </>
        )}
        {/* A page's size by steps, as the original's: its minus, how large it is, its plus. */}
        {tools.zoom === "steps" && (
          <span className="pv-zoom-steps">
            {tool("preview.zoomOut", "minus", () => stepZoom(-1), zoom <= ZOOM_STEPS[0])}
            <button
              className="pv-zoom"
              aria-haspopup="menu"
              aria-label={t("preview.zoomAt", { percent: Math.round(zoom) })}
              onClick={(event) => {
                const box = event.currentTarget.getBoundingClientRect();
                setMenu({ x: box.left, y: box.bottom + 2 });
              }}
            >
              <span>{fitted ? t("preview.zoomFit") : `${Math.round(zoom)}%`}</span>
              <i className="pv-zoom-caret" aria-hidden />
            </button>
            {tool("preview.zoomIn", "plus", () => stepZoom(1), zoom >= ZOOM_STEPS[ZOOM_STEPS.length - 1])}
          </span>
        )}
        {mode}
        {phone && (
          <button className="icon-button small on-dark" aria-label={t("row.more")} title={t("row.more")} aria-haspopup="menu"
            onClick={(event) => setRest({ x: event.currentTarget.getBoundingClientRect().left, y: event.currentTarget.getBoundingClientRect().bottom + 2 })}>
            <Icon name="more" size={20} />
          </button>
        )}
      </div>
      <div className="pv-tool-group rest" hidden={phone}>
        {onComment && !commentKinds && (
          <button className={`pv-comment-button${commenting ? " on" : ""}`} aria-pressed={commenting} onClick={onComment}>
            <Icon name="comment" size={20} /> {t("comment.comment")}
          </button>
        )}
        {/* A film's, as the original's: Comment (at the moment it is at) and, beside it, ▾ for a comment at a moment or on the whole file. */}
        {onComment && commentKinds && (
          <span className="pv-comment-split">
            <button aria-pressed={commenting} onClick={onComment}>
              <Icon name="comment" size={20} /> {t("comment.comment")}
            </button>
            <button className={kinds ? "on" : undefined} aria-label={t("comment.kinds")} title={t("comment.kinds")} aria-haspopup="menu" aria-expanded={!!kinds}
              onClick={(event) => (kinds ? setKinds(null) : setKinds({ x: event.currentTarget.getBoundingClientRect().left, y: event.currentTarget.getBoundingClientRect().bottom + 4 }))}>
              <i className="pv-zoom-caret" aria-hidden />
            </button>
          </span>
        )}
        {more}
      </div>
      {onHide && (
        <div className="pv-tool-group last">
          <button className="icon-button small on-dark" aria-label={t(hidden ? "preview.showHead" : "preview.hideHead")} title={t(hidden ? "preview.showHead" : "preview.hideHead")} onClick={onHide}>
            <Icon name={hidden ? "down" : "up"} size={20} />
          </button>
        </div>
      )}
      {rest && <Menu items={restItems} x={rest.x} y={rest.y} onClose={() => setRest(null)} />}
      {kinds && commentKinds && <Menu items={commentKinds} x={kinds.x} y={kinds.y} className="pv-comment-kinds" onClose={() => setKinds(null)} />}
      {menu && (
        <Menu
          items={[{ label: t("preview.zoomFit"), onSelect: fitZoom }, "separator", ...ZOOM_STEPS.map((step) => ({ label: `${step}%`, checked: zoom === step || undefined, onSelect: () => setZoom(step) }))]}
          x={menu.x}
          y={menu.y}
          onClose={() => setMenu(null)}
        />
      )}
    </div>
  );
}
