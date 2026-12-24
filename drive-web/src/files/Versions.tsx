// A file's versions in a window: what is kept and for how long, a new version
// to upload, and each version with its time and who put it in — downloaded,
// kept forever or deleted from its menu, a deletion asked first, since none
// comes back.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { api, downloadFrom, readAll, type DriveFile, type Revision } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { formatRecent, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";
import { useAskedFirst } from "./risky";

export function Versions({ file }: { file: DriveFile }) {
  const { closeDialog, fail, refresh } = useDrive();
  const [revisions, setRevisions] = useState<Revision[] | null>(null);
  const [menu, setMenu] = useState<{ items: MenuItem[]; end: number; y: number } | null>(null);
  // The version whose deletion is being asked: its name in the window, and the button its menu came from.
  const [asking, setAsking] = useState<{ revision: Revision; label: string; from: HTMLElement } | null>(null);
  const [risk, askFirst] = useAskedFirst();
  const [busy, setBusy] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const load = useCallback(
    () => readAll((token) => api.revisions(file.id, token).then((answer) => ({ items: answer.revisions, next: answer.nextPageToken })))
      .then(setRevisions, fail),
    [file.id, fail],
  );
  useEffect(() => void load(), [load]);
  const newest = revisions?.[revisions.length - 1];
  // Deleted, the keyboard goes to the menu button of the version above it.
  const remove = async ({ revision, from }: { revision: Revision; from: HTMLElement }) => {
    const buttons = [...(list.current?.querySelectorAll<HTMLElement>(".version-more") ?? [])];
    const above = Math.max(0, buttons.indexOf(from) - 1);
    await api.deleteRevision(file.id, revision.id);
    setAsking(null);
    refresh();
    await load();
    list.current?.querySelectorAll<HTMLElement>(".version-more")[above]?.focus({ preventScroll: true });
  };
  const rowMenu = (revision: Revision, label: string, from: HTMLElement): MenuItem[] => {
    const download: MenuItem = {
      label: t("versions.download"),
      icon: "download",
      onSelect: () => askFirst([file], () => void api.contentLink(file.id, revision.id).then((address) => downloadFrom(address, revision.originalFilename || file.name), fail)),
    };
    // Keeping one forever and deleting one are for who may delete the file for good: its other editors have Download, and
    // Delete greyed. The current version is downloaded, or deleted where there is one before it, which then becomes
    // current; it is kept as the file itself is.
    const keeps = file.capabilities?.canDelete !== false;
    const removing: MenuItem = { label: t("versions.delete"), icon: "trash", disabled: !keeps, onSelect: () => setAsking({ revision, label, from }) };
    if (revision.id === newest?.id) return (revisions?.length ?? 0) > 1 ? [download, removing] : [download];
    return [
      download,
      ...(keeps
        ? [{
          label: t("versions.keepForever"),
          checked: revision.keepForever,
          onSelect: () => void api.keepRevision(file.id, revision.id, !revision.keepForever).then(load, fail),
        }]
        : []),
      removing,
    ];
  };
  const upload = async (content: File | undefined) => {
    if (!content) return;
    setBusy(true);
    try {
      await api.uploadVersion(file.id, content);
      // The window's list shows it at once; nothing more is told.
      await load();
      refresh();
    } catch (error) {
      fail(error);
    }
    setBusy(false);
  };
  return (
    // The window: 562 by 532, what is kept and for how long with its gravest words in bold, the upload at its left, and the
    // versions in a box under a line, each its kind, name and the time and person on a smaller line.
    <Dialog
      title={t("versions.title")}
      wide="versions"
      onItself
      actions={
        <button className="text-button primary" onClick={closeDialog}>
          {t("versions.close")}
        </button>
      }
    >
      <p className="dialog-text versions-said">
        {sentencePlaces({ keep: <b>{t("versions.keepForever")}</b> }, (at) => t("versions.body", { name: fileNameInLine(file.name), ...at }))}{" "}
        <a href={guideUrl()} target="_blank" rel="noreferrer" aria-label={t("versions.learnMore")}>{t("share.learnMore")}</a>
      </p>
      <input ref={picker} type="file" hidden onChange={(event) => void upload(event.target.files?.[0]).then(() => (event.target.value = ""))} />
      <button className="outline-button versions-upload" disabled={busy || file.capabilities?.canModifyContent === false} onClick={() => picker.current?.click()}>
        <Icon name="upload" size={24} /> {t("versions.upload")}
      </button>
      <div ref={list} className="version-list">
        {revisions === null && <div className="muted">{t("app.loading")}</div>}
        {[...(revisions ?? [])].map((revision, index) => ({ revision, label: revision.id === newest?.id ? t("versions.current") : t("versions.numbered", { count: index + 1 }) })).reverse().map(({ revision, label }) => (
          <div key={revision.id} className="version-row">
            <KindIcon kind={shownKind(file)} size={16} />
            <span className="grow">
              <span className="version-first" id={`version-${revision.id}`}>
                <span>{label}</span>
                {revision.name && <strong>{revision.name}</strong>}
                <span className="muted">{revision.originalFilename || file.name}</span>
              </span>
              <span className="version-second">
                <span>{formatRecent(revision.modifiedTime)}</span>
                <span className="muted">{revision.lastModifyingUser?.displayName ?? ""}</span>
                {revision.keepForever && <span className="muted">{t("versions.keepForever")}</span>}
              </span>
            </span>
            {/* Its menu hangs 8 under the button's foot. */}
            <button
              className="icon-button version-more"
              aria-label={t("row.more")} aria-describedby={`version-${revision.id}`}
              onClick={({ currentTarget }) => {
                const { right, bottom } = currentTarget.getBoundingClientRect();
                setMenu({ items: rowMenu(revision, label, currentTarget), end: right, y: bottom + 8 });
              }}
            >
              <Icon name="more" size={24} />
            </button>
          </div>
        ))}
      </div>
      {menu && <Menu className="item-menu" items={menu.items} end={menu.end} y={menu.y} onClose={() => setMenu(null)} />}
      {asking && (
        <DeleteAsk
          label={asking.label}
          onNo={() => (setAsking(null), asking.from.focus({ preventScroll: true }))}
          onYes={() => remove(asking).catch((error: unknown) => (setAsking(null), fail(error)))}
        />
      )}
      {risk}
    </Dialog>
  );
}

/** The question before a version goes for good, over the versions window, which stays: what goes, that it can't be undone, and
 * its red button holding the keyboard. Cancelled — by its button, Escape or a click beside it — nothing changes. The deletion
 * waits for the server, its button pressed at once. */
function DeleteAsk({ label, onNo, onYes }: { label: string; onNo: () => void; onYes: () => Promise<void> }) {
  const keyboard = useDialogKeyboard();
  const [busy, setBusy] = useState(false);
  return createPortal(
    // Escape stops here, so the window under it stays open.
    <div className="scrim over" onMouseDown={(event) => event.target === event.currentTarget && !busy && onNo()}
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), busy || onNo())}>
      <div className="dialog dialog-fit version-ask" {...keyboard}>
        <div className="dialog-title">{t("keep.deleteTitle")}</div>
        <div className="dialog-body">
          <p className="dialog-text">{t("versions.deleteBody", { version: label })}</p>
          <p className="dialog-text">{t("versions.deleteWarning")}</p>
        </div>
        <div className="dialog-actions">
          <button className="text-button" disabled={busy} onClick={onNo}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary destroy" disabled={busy} onClick={() => (setBusy(true), void onYes())}>
            {t("keep.deleteButton")}
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
