// The shared drives page: its title with the hidden drives beside it (or the
// way back from them), a box to find a drive by name that a picked drive's bar
// takes the place of, and the drives with their members; empty, it says what a
// shared drive is for and offers to make one.
import { useEffect, useRef, useState, type KeyboardEvent, type MouseEvent } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { api, quoted, type SharedDrive } from "../api";
import { LayoutToggle } from "../files/LayoutToggle";
import { ListEnd, usePages } from "../files/pages";
import { t } from "../i18n";
import { PickedCount } from "../files/SelectionBar";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { go } from "../router";
import { DetailsButton } from "../shell/DetailsButton";
import { offItems, ViewList, ViewTop } from "../shell/View";
import { pointOf } from "../shell/pointOf";
import { useSettled } from "../shell/settled";
import { useDrive } from "../state";
import { useDriveActions } from "./driveActions";
import { DriveFace } from "./DriveFace";
import { knowDrives, shownDrives } from "./drivesShown";
import "./drives.css";

const shownDrivesWith = { keep: shownDrives.kept, edits: shownDrives.edits };

export function SharedDrives({ hidden }: { hidden: boolean }) {
  const { about, tick, aside, fail, layout, setPlace } = useDrive();
  const actions = useDriveActions();
  const [text, setText] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const words = useSettled(text.trim());
  const terms = `hidden = ${hidden}${words ? ` and name contains ${quoted(words)}` : ""}`;
  const { items, more } = usePages((token) => api.drives(terms, token).then((answer) => ({ items: answer.drives, next: answer.nextPageToken })), terms, `${tick} ${aside}`, fail, shownDrivesWith);
  useEffect(() => void (items && knowDrives(items)), [items]);
  // Those found for the words before stay until the new ones come.
  const last = useRef<{ hidden: boolean; drives: SharedDrive[] } | null>(null);
  if (items) last.current = { hidden, drives: items };
  const drives = items ?? (last.current?.hidden === hidden ? last.current.drives : null);
  // One hidden, or shown again, leaves the list it was in at once.
  const shown = (drives ?? []).filter((drive) => Boolean(drive.hidden) === hidden);
  const pickedDrive = shown.find((drive) => drive.id === picked);
  // The details pane tells of the drive picked: its picture and name over its details and its activity.
  useEffect(() => setPlace(pickedDrive ? { id: pickedDrive.id, name: pickedDrive.name, drive: true } : null), [pickedDrive?.id, pickedDrive?.name, setPlace]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => () => setPlace(null), [setPlace]);
  const open = (drive: SharedDrive) => go(`/drive/folders/${drive.id}`);
  const openMenu = (drive: SharedDrive, x: number, y: number) => {
    setPicked(drive.id);
    setMenu({ items: actions.menu(drive), x, y });
  };

  return (
    <div className="file-view" onClick={(event) => offItems(event) && setPicked(null)}>
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">
            {t(hidden ? "drives.hidden" : "drives.title")}
          </h1>
          <div className="view-tools">
            <button className="text-button drives-hidden-link" onClick={() => go(hidden ? "/drive/shared-drives" : "/drive/shared-drives-hidden")}>
              {t(hidden ? "drives.backToDrives" : "drives.hidden")}
            </button>
            {/* The drives' layout and their details beside. */}
            <LayoutToggle />
            <DetailsButton />
          </div>
        </div>
        {pickedDrive ? (
          <div className="selection-bar drives-bar" role="toolbar" aria-label={t("selection.label")}>
            <PickedCount count={1} onClear={() => setPicked(null)} />
            <i className="selection-rule" />
            <button className="icon-button small" aria-label={t("row.more")} aria-haspopup="menu" onClick={(event) => (({ x, y }) => openMenu(pickedDrive, x, y))(pointOf(event))}>
              <Icon name="more" size={18} />
            </button>
          </div>
        ) : (
          <label className="drive-search">
            <Icon name="search" size={20} />
            <input aria-label={t("drives.search")} placeholder={t("drives.search")} value={text} onChange={(event) => setText(event.target.value)} />
          </label>
        )}
      </ViewTop>
      <ViewList of={String(hidden)}>
        {drives === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : shown.length === 0 && !text ? (
          <div className="empty">
            <div className="empty-art drives-art" aria-hidden />
            <h2>{t(hidden ? "drives.emptyHiddenTitle" : "drives.emptyTitle")}</h2>
            <p>{t(hidden ? "drives.emptyHiddenBody" : "drives.emptyBody")}</p>
            {!hidden && about.canCreateDrives !== false && (
              <button className="pill-button primary" onClick={actions.create}>
                {t("drives.create")}
              </button>
            )}
          </div>
        ) : (
          <div className={layout === "grid" ? "file-grid drives-grid" : "file-table"} role="grid">
            {layout === "list" && (
              <div className="file-row file-head drive-cols" role="row">
                <span className="cell" role="columnheader">
                  {t("drives.name")}
                </span>
                <span className="cell" role="columnheader">
                  {t("drives.members")}
                </span>
                <span />
              </div>
            )}
            {shown.map((drive) => {
              const more = (
                <button
                  className="icon-button small"
                  aria-label={t("row.more")}
                  aria-haspopup="menu"
                  onClick={(event) => {
                    event.stopPropagation();
                    // Hung from the button's foot at its left, to the right where there is room, else ending there.
                    const box = event.currentTarget.getBoundingClientRect();
                    openMenu(drive, startOf(box), box.bottom);
                  }}
                >
                  <Icon name="more" size={18} />
                </button>
              );
              const item = {
                "data-id": drive.id,
                "aria-selected": picked === drive.id,
                tabIndex: 0,
                onClick: () => setPicked(drive.id),
                onDoubleClick: () => open(drive),
                onKeyDown: (event: KeyboardEvent) => (event.key === "Enter" ? open(drive) : event.key === "Escape" && setPicked(null)),
                onContextMenu: (event: MouseEvent) => {
                  event.preventDefault();
                  openMenu(drive, event.clientX, event.clientY);
                },
              };
              // A tile: the drive's mark, its name and its menu over its picture, as a file's tile over its preview.
              return layout === "grid" ? (
                <div key={drive.id} className="tile-row" role="row">
                  <div role="gridcell" className={`tile drive-tile${picked === drive.id ? " selected" : ""}`} {...item}>
                    <div className="tile-head">
                      <Icon name="sharedDrive" size={16} />
                      <span className="tile-name">{drive.name}</span>
                      {more}
                    </div>
                    <div className="tile-body">
                      <DriveFace drive={drive} fill />
                    </div>
                  </div>
                </div>
              ) : (
                <div key={drive.id} role="row" className={`file-row drive-cols${picked === drive.id ? " selected" : ""}`} {...item}>
                  <span className="cell">
                    <DriveFace drive={drive} size={24} round />
                    <span className="file-name">{drive.name}</span>
                  </span>
                  <span className="cell col-owner">
                    {t("drives.memberCount", { count: drive.memberCount ?? 0 })}
                  </span>
                  <span className="cell actions">{more}</span>
                </div>
              );
            })}
            <ListEnd more={more} />
          </div>
        )}
      </ViewList>
      {menu && <Menu className="item-menu" items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
    </div>
  );
}
