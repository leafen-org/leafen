// A file's versions, as the original's "manage versions" window: what is
// kept and for how long, a new version to upload, and each version with its
// time and who put it in — downloaded, kept forever or deleted from its menu.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useCallback, useEffect, useRef, useState } from "react";
import { api, downloadFrom, readAll, type DriveFile, type Revision } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { formatRecent, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";

export function Versions({ file }: { file: DriveFile }) {
  const { closeDialog, fail, refresh } = useDrive();
  const [revisions, setRevisions] = useState<Revision[] | null>(null);
  const [menu, setMenu] = useState<{ items: MenuItem[]; end: number; y: number } | null>(null);
  const [busy, setBusy] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const load = useCallback(
    () => readAll((token) => api.revisions(file.id, token).then((answer) => ({ items: answer.revisions, next: answer.nextPageToken })))
      .then(setRevisions, fail),
    [file.id, fail],
  );
  useEffect(() => void load(), [load]);
  const newest = revisions?.[revisions.length - 1];
  const rowMenu = (revision: Revision): MenuItem[] => {
    const download: MenuItem = {
      label: t("versions.download"),
      icon: "download",
      onSelect: () => void api.contentLink(file.id, revision.id).then((address) => downloadFrom(address, revision.originalFilename || file.name), fail),
    };
    // Keeping one forever and deleting one are for who may delete the file for good, as the original's: its other editors
    // have Download, and Delete greyed. The current version is downloaded, or deleted where there is one before it, which
    // then becomes current; it is kept as the file itself is.
    const keeps = file.capabilities?.canDelete !== false;
    const remove: MenuItem = {
      label: t("versions.delete"), icon: "trash", disabled: !keeps,
      onSelect: () => void api.deleteRevision(file.id, revision.id).then(() => (refresh(), load()), fail),
    };
    if (revision.id === newest?.id) return (revisions?.length ?? 0) > 1 ? [download, remove] : [download];
    return [
      download,
      ...(keeps
        ? [{
          label: t("versions.keepForever"),
          checked: revision.keepForever,
          onSelect: () => void api.keepRevision(file.id, revision.id, !revision.keepForever).then(load, fail),
        }]
        : []),
      remove,
    ];
  };
  const upload = async (content: File | undefined) => {
    if (!content) return;
    setBusy(true);
    try {
      await api.uploadVersion(file.id, content);
      // The window's list shows it at once; the original tells nothing more.
      await load();
      refresh();
    } catch (error) {
      fail(error);
    }
    setBusy(false);
  };
  return (
    // As the original's window: 562 by 532, what is kept and for how long with its gravest words in bold, the upload at its left,
    // and the versions in a box under a line, each its kind, name and the time and person on a smaller line.
    <Dialog
      title={t("versions.title")}
      wide="versions"
      actions={
        <button className="text-button primary" onClick={closeDialog}>
          {t("versions.close")}
        </button>
      }
    >
      <p className="dialog-text versions-said">
        {t("versions.bodyBefore", { name: fileNameInLine(file.name) })}
        <b>{t("versions.keepForever")}</b>
        {t("versions.bodyAfter")}{" "}
        <a href={guideUrl()} target="_blank" rel="noreferrer" aria-label={t("versions.learnMore")}>{t("share.learnMore")}</a>
      </p>
      <input ref={picker} type="file" hidden onChange={(event) => void upload(event.target.files?.[0]).then(() => (event.target.value = ""))} />
      <button className="outline-button versions-upload" disabled={busy || file.capabilities?.canModifyContent === false} onClick={() => picker.current?.click()}>
        <Icon name="upload" size={24} /> {t("versions.upload")}
      </button>
      <div className="version-list">
        {revisions === null && <div className="muted">{t("app.loading")}</div>}
        {[...(revisions ?? [])].map((revision, index) => ({ revision, index })).reverse().map(({ revision, index }) => (
          <div key={revision.id} className="version-row">
            <KindIcon kind={shownKind(file)} size={16} />
            <span className="grow">
              <span className="version-first">
                <span>{revision.id === newest?.id ? t("versions.current") : t("versions.numbered", { count: index + 1 })}</span>
                {revision.name && <strong>{revision.name}</strong>}
                <span className="muted">{revision.originalFilename || file.name}</span>
              </span>
              <span className="version-second">
                <span>{formatRecent(revision.modifiedTime)}</span>
                <span className="muted">{revision.lastModifyingUser?.displayName ?? ""}</span>
                {revision.keepForever && <span className="muted">{t("versions.keepForever")}</span>}
              </span>
            </span>
            {/* Its menu hangs 8 under the button's foot, as the original's. */}
            <button className="icon-button version-more" aria-label={t("row.more")} onClick={(event) => (({ right, bottom }) => setMenu({ items: rowMenu(revision), end: right, y: bottom + 8 }))(event.currentTarget.getBoundingClientRect())}>
              <Icon name="more" size={24} />
            </button>
          </div>
        ))}
      </div>
      {menu && <Menu className="item-menu" items={menu.items} end={menu.end} y={menu.y} onClose={() => setMenu(null)} />}
    </Dialog>
  );
}
