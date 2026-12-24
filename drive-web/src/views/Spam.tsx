// What the person reported, their spam: it shows here alone, goes for good
// after thirty days, and comes back to where it was when it is no spam after
// all.
import { useEffect, useState } from "react";
import { api, type DriveFile } from "../api";
import { eachItem, told } from "../files/each";
import { eachShown } from "../files/doing";
import { FileTable } from "../files/FileTable";
import { usePicking } from "../files/picking";
import { ListEnd, usePages } from "../files/pages";
import { fileEdits, keptFiles } from "../files/shown";
import { t } from "../i18n";
import { PickedCount } from "../files/SelectionBar";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { Confirm } from "../share/parts";
import { sharingApi } from "../share/sharingApi";
import { DetailsButton } from "../shell/DetailsButton";
import { offItems, ViewList, ViewTop } from "../shell/View";
import { useDrive } from "../state";
import "../share/share.css";

export function Spam() {
  const { tick, fail, notify, refresh, refreshAside, layout } = useDrive();
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const [deleting, setDeleting] = useState<DriveFile[] | "all" | null>(null);
  const { items: files, more } = usePages(
    (token) => api.list("spamByMe = true", "sharedWithMeTime desc", token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })),
    "spam", tick, fail, { keep: keptFiles, edits: fileEdits },
  );
  // It picks as every list picks (⇧ up to an item too).
  const { selected, setSelected, picked, select } = usePicking(files);
  useEffect(() => setSelected(new Set()), [tick, setSelected]);
  const each = async (chosen: DriveFile[], act: (id: string) => Promise<unknown>, said: string) => {
    const { done, failed } = await eachItem(chosen, (file) => act(file.id));
    refresh();
    if (!done.length) return fail(failed[0].error);
    notify(told(said, failed));
  };
  // Out of the spam at once, back in the lists it belongs in as the server gives it.
  const free = async (chosen: DriveFile[]) => {
    const { done, failed } = await eachShown(chosen, () => null, (file) => sharingApi.notSpam(file.id), { answered: (file) => file, refused: refresh });
    refreshAside();
    if (!done.length) return fail(failed[0].error);
    notify(told(t("spam.freed"), failed));
  };
  const remove = (what: DriveFile[] | "all") => {
    setDeleting(null);
    if (what === "all") void sharingApi.deleteSpam().then(() => (refresh(), notify(t("spam.emptied"))), fail);
    else void each(what, sharingApi.deleteSpam, t("keep.deleted"));
  };
  const items = (chosen: DriveFile[]): MenuItem[] => [
    { label: t("spam.notSpam"), icon: "restore", onSelect: () => void free(chosen) },
    "separator",
    { label: t("keep.deleteButton"), icon: "trash", onSelect: () => setDeleting(chosen) },
  ];
  return (
    <div className="file-view spam" onClick={(event) => offItems(event) && setSelected(new Set())}>
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">{t("nav.spam")}</h1>
          {/* Its details beside, and no layout to choose. */}
          <div className="view-tools">
            <DetailsButton />
          </div>
        </div>
        {picked.length > 0 && (
          <div className="selection-bar" role="toolbar">
            <PickedCount count={picked.length} onClear={() => setSelected(new Set())} />
            <i className="selection-rule" />
            <button className="icon-button small" aria-label={t("spam.notSpam")} title={t("spam.notSpam")} onClick={() => void free(picked)}>
              <Icon name="restore" size={18} />
            </button>
            <i className="selection-rule" />
            <button className="icon-button small" aria-label={t("keep.deleteButton")} title={t("keep.deleteButton")} onClick={() => setDeleting(picked)}>
              <Icon name="trash" size={18} />
            </button>
          </div>
        )}
      </ViewTop>
      <ViewList>
        {files === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : files.length === 0 ? (
          <div className="empty">
            <div className="empty-art" aria-hidden />
            <h2>{t("spam.emptyTitle")}</h2>
            <p>{t("spam.emptyBody")}</p>
          </div>
        ) : (
          <>
            <div className="banner trash-banner">
              <span className="grow">{t("spam.banner")}</span>
              <button className="text-button" onClick={() => setDeleting("all")}>
                {t("spam.empty")}
              </button>
            </div>
            <FileTable
              files={files} columns={["sharedBy", "sharedDate"]} layout={layout} selected={selected} onSelect={select} onOpen={() => undefined}
              onMenu={(file, x, y) => setMenu({ items: items(selected.has(file.id) ? picked : [file]), x, y })} onAction={() => undefined} quiet
            />
            <ListEnd more={more} />
          </>
        )}
      </ViewList>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
      {deleting && (
        <Confirm title={t("keep.deleteTitle")} yes={t("keep.deleteButton")} onNo={() => setDeleting(null)} onYes={() => remove(deleting)}>
          <p>{t("spam.deleteBody")}</p>
        </Confirm>
      )}
    </div>
  );
}
