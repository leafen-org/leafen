// The card an item's icon shows when pointed at: up and to the right of the
// icon, its bottom at the icon's middle (under it where there is no room
// above), the item's kind, name and a star; a file's picture (in a list) and
// whether it changed since the person last looked; a folder's date and the way
// to it. It stays while pointed at, so its star and its path can be used.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { fromStart } from "@leafen/shared-web/readingSides";
import { api, FOLDER, type DriveFile } from "../api";
import { kindName, shownKind } from "../format";
import { language, t } from "../i18n";

import { Icon, KindIcon } from "../icons";
import { folderPath, go } from "../router";
import { useDrive } from "../state";
import { Thumbnail } from "./Thumbnail";
import "./hovercard.css";

/** The names of the folders the cards have walked through, by ID, kept while the page is open. */
const folders = new Map<string, DriveFile>();

/** Where an item is: the folders from the top of its drive down to the one it is in. */
function usePath(file: DriveFile): DriveFile[] | null {
  const { about } = useDrive();
  const [path, setPath] = useState<DriveFile[] | null>(null);
  useEffect(() => {
    let live = true;
    void (async () => {
      const found: DriveFile[] = [];
      let id = file.parents?.[0];
      for (let step = 0; id && step < 30; step++) {
        const folder = folders.get(id) ?? (await api.get(id).catch(() => null));
        if (!folder) break;
        folders.set(id, folder);
        found.unshift(folder);
        if (folder.id === about.rootFolderId || (folder.driveId && folder.id === folder.driveId)) break;
        id = folder.parents?.[0];
      }
      if (live) setPath(found);
    })();
    return () => {
      live = false;
    };
  }, [file.id, file.parents, about.rootFolderId]);
  return path;
}

const longDay = (iso: string | undefined) =>
  iso ? new Date(iso).toLocaleDateString(language(), { year: "numeric", month: "long", day: "numeric" }) : "";

export function HoverCard({ file, at, keyed, pictured, onStar, onClose, onEnter, onLeave }: {
  file: DriveFile;
  /** The middle of the icon it belongs to. */
  at: { x: number; y: number };
  /** Opened from the keyboard (⌥→): the keyboard goes into it, and Esc closes it. */
  keyed?: boolean;
  /** Whether it shows a file's picture: not in the grid, whose tile shows it already. */
  pictured?: boolean;
  onStar: () => void; onClose: () => void; onEnter: () => void; onLeave: () => void;
}) {
  const { about } = useDrive();
  const box = useRef<HTMLDivElement>(null);
  const [top, setTop] = useState(at.y);
  const folder = file.mimeType === FOLDER;
  const path = usePath(file);
  useLayoutEffect(() => {
    const height = box.current?.offsetHeight ?? 0;
    setTop(at.y - height < 64 ? at.y + 14 : at.y - height);
  }, [at.y, path, file.id]);
  useEffect(() => {
    if (keyed) box.current?.focus();
  }, [keyed, file.id]);
  // Changed since the person last looked: by someone else, after their last look.
  const changed = Boolean(file.viewedByMeTime && file.modifiedTime && file.modifiedTime > file.viewedByMeTime && !file.lastModifyingUser?.me);
  const picture = pictured && !folder && (file.hasThumbnail || file.mimeType.startsWith("image/"));
  return (
    <div ref={box} className="hover-card" style={{ insetInlineStart: fromStart(at.x) + 24, top }} role={keyed ? "dialog" : "tooltip"} tabIndex={-1}
      aria-label={`${kindName(shownKind(file))}, ${file.name}.`} onMouseEnter={onEnter} onMouseLeave={onLeave}
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
      <div className="hover-card-head">
        <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} limited={file.inheritedPermissionsDisabled}
          shortcut={file.mimeType.endsWith(".shortcut")} />
        <span className="hover-card-name" tabIndex={keyed ? 0 : -1}>{file.name}</span>
        <button className="icon-button small" aria-label={t(file.starred ? "menu.removeStar" : "menu.addStar")} onClick={onStar}>
          <Icon name="star" size={18} filled={file.starred} />
        </button>
      </div>
      {picture && (
        <div className="hover-card-picture">
          <Thumbnail file={file} size={64} />
        </div>
      )}
      <div className="hover-card-line">
        <Icon name="clock" size={14} />
        <span>{folder || changed ? t("card.modifiedOn", { when: longDay(file.modifiedTime) }) : t("card.noChanges")}</span>
      </div>
      {folder && path && path.length > 0 && (
        <div className="hover-card-line">
          <Icon name={path[0].driveId ? "sharedDrive" : "drive"} size={14} />
          <span className="hover-card-path">
            {path.map((step, index) => (
              <span key={step.id}>
                {index > 0 && <Icon name="right" size={12} />}
                <a href={folderPath(step.id, about.rootFolderId)} onClick={(event) => (event.preventDefault(), go(folderPath(step.id, about.rootFolderId)))}>
                  {step.id === about.rootFolderId ? t("nav.myDrive") : step.name}
                </a>
              </span>
            ))}
          </span>
        </div>
      )}
    </div>
  );
}
