// App files: a folder for each installed app the person sees something of, by
// the app's name and picture, opened as any folder is; and what a search finds
// by name among all of them. Nothing in it is in another list of theirs — My
// Drive, shared with them, recent, a search of the drive.
import { useEffect, useState, type KeyboardEvent, type MouseEvent } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { appManages, readAppPlaces, useAppPlaces, type AppPlace } from "../files/appPlaces";
import { FileView } from "../files/FileView";
import { LayoutToggle } from "../files/LayoutToggle";
import { PickedCount } from "../files/SelectionBar";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { go } from "../router";
import { openPlace } from "../shell/openPlace";
import { pointOf } from "../shell/pointOf";
import { offItems, ViewList, ViewTop } from "../shell/View";
import { useDrive } from "../state";
import { AppMark, appSearch } from "./AppBand";
import "../drives/drives.css";

export function AppFiles({ text }: { text: string }) {
  if (text) {
    return <FileView source={{ kind: "apps", text }} title={t("apps.files.found")} emptyTitle="apps.files.noneTitle" emptyBody="apps.files.noneBody" />;
  }
  return <Places />;
}

function Places() {
  const { layout, tick } = useDrive();
  const places = useAppPlaces();
  const [text, setText] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  // What the apps gave the person since is read as the page is opened, and as anything of the drive is read anew.
  useEffect(() => void readAppPlaces(), [tick]);
  const open = (place: AppPlace) => go(`/drive/folders/${place.id}`);
  const menuOf = (place: AppPlace): MenuItem[] => [
    { label: t("dialog.open"), icon: "folder", onSelect: () => open(place) },
    ...(place.path ? [{ label: t("apps.files.open"), icon: "open" as const, onSelect: () => openPlace(place.path ?? "") }] : []),
    ...(place.manages ? ["separator" as const, { label: t("apps.files.trash"), icon: "trash" as const, onSelect: () => go(`/drive/trash/${place.id}`) }] : []),
  ];
  const openMenu = (place: AppPlace, x: number, y: number) => (setPicked(place.id), setMenu({ items: menuOf(place), x, y }));
  const pickedPlace = places?.find((place) => place.id === picked);
  const find = (event: KeyboardEvent) => event.key === "Enter" && !event.nativeEvent.isComposing && text.trim() && go(appSearch(text));
  return (
    <div className="file-view" onClick={(event) => offItems(event) && setPicked(null)}>
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">{t("nav.appFiles")}</h1>
          <div className="view-tools"><LayoutToggle /></div>
        </div>
        {pickedPlace ? (
          <div className="selection-bar drives-bar" role="toolbar" aria-label={t("selection.label")}>
            <PickedCount count={1} onClear={() => setPicked(null)} />
            <i className="selection-rule" />
            <button className="icon-button small" aria-label={t("row.more")} aria-haspopup="menu" onClick={(event) => (({ x, y }) => openMenu(pickedPlace, x, y))(pointOf(event))}>
              <Icon name="more" size={18} />
            </button>
          </div>
        ) : (
          <label className="drive-search">
            <Icon name="search" size={20} />
            <input aria-label={t("apps.files.search")} placeholder={t("apps.files.search")} value={text} onChange={(event) => setText(event.target.value)} onKeyDown={find} />
          </label>
        )}
      </ViewTop>
      <ViewList>
        {places === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : places.length === 0 ? (
          <div className="empty">
            <div className="empty-art" aria-hidden />
            <h2>{t("apps.files.emptyTitle")}</h2>
            <p>{t("apps.files.emptyBody")}</p>
          </div>
        ) : (
          <div className={layout === "grid" ? "file-grid drives-grid" : "file-table"} role="grid" aria-label={t("nav.appFiles")}>
            {layout === "list" && (
              <div className="file-row file-head app-cols" role="row">
                <span className="cell" role="columnheader">{t("apps.files.app")}</span>
                <span />
              </div>
            )}
            {places.map((place, index) => {
              const more = (
                <button className="icon-button small" aria-label={t("row.more")} aria-haspopup="menu"
                  onClick={(event) => {
                    event.stopPropagation();
                    const box = event.currentTarget.getBoundingClientRect();
                    openMenu(place, startOf(box), box.bottom);
                  }}
                >
                  <Icon name="more" size={18} />
                </button>
              );
              const step = (event: KeyboardEvent<HTMLElement>, by: number) => {
                event.preventDefault();
                const rows = [...(event.currentTarget.closest("[role=grid]")?.querySelectorAll<HTMLElement>("[data-id]") ?? [])];
                const next = rows[index + by];
                if (next) (setPicked(next.dataset.id ?? null), next.focus());
              };
              const item = {
                "data-id": place.id,
                "aria-selected": picked === place.id,
                tabIndex: (picked ?? places[0].id) === place.id ? 0 : -1,
                "data-tip": appManages(place),
                onClick: () => setPicked(place.id),
                onDoubleClick: () => open(place),
                onKeyDown: (event: KeyboardEvent<HTMLElement>) => {
                  if (event.target !== event.currentTarget) return;
                  if (event.key === "Enter") open(place);
                  else if (event.key === "Escape") setPicked(null);
                  else if (event.key === "ArrowDown" || event.key === "ArrowUp") step(event, event.key === "ArrowDown" ? 1 : -1);
                },
                onContextMenu: (event: MouseEvent) => (event.preventDefault(), openMenu(place, event.clientX, event.clientY)),
              };
              return layout === "grid" ? (
                <div key={place.id} className="tile-row" role="row">
                  <div role="gridcell" className={`tile drive-tile${picked === place.id ? " selected" : ""}`} {...item}>
                    <div className="tile-head">
                      <Icon name="apps" size={16} />
                      <span className="tile-name" dir="auto">{place.name}</span>
                      {more}
                    </div>
                    <div className="tile-body app-tile"><AppMark place={place} size={64} /></div>
                  </div>
                </div>
              ) : (
                <div key={place.id} className={`file-row app-cols${picked === place.id ? " selected" : ""}`} role="row" {...item}>
                  <div className="cell name-cell" role="gridcell">
                    <AppMark place={place} />
                    <span className="file-name" dir="auto">{place.name}</span>
                  </div>
                  <div className="cell actions" role="gridcell">{more}</div>
                </div>
              );
            })}
          </div>
        )}
      </ViewList>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}
