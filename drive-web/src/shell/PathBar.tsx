// Where what is picked is, along the foot of the lists that aren't a
// folder's — Home, Recent, Starred, Shared with me, a search, Storage — as
// the original's: from My Drive or the shared drive down, each folder a
// button that opens it, and at its end the item, or how many of one folder
// are picked.
import { useEffect, useState } from "react";
import { api, FOLDER, FOLDER_DEPTH, type DriveFile } from "../api";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { folderPath, go } from "../router";
import { useDrive } from "../state";

type Top = "mine" | "drives" | "shared";

export function PathBar() {
  const { focused, picked: all, place, about } = useDrive();
  const [path, setPath] = useState<{ id: string; top: Top; folders: DriveFile[] } | null>(null);
  const root = about.rootFolderId;
  const together = all.length > 1 && all.every((file) => file.parents?.[0] === all[0].parents?.[0]);
  const picked = place ? null : (focused ?? (together ? all[0] : null));
  useEffect(() => {
    if (!picked) return;
    let live = true;
    (async () => {
      const folders: DriveFile[] = [];
      let up = picked.parents?.[0];
      while (up && up !== root && folders.length <= FOLDER_DEPTH) {
        const folder: DriveFile | null = await api.get(up).catch(() => null);
        if (!folder) break;
        folders.unshift(folder);
        up = folder.parents?.[0];
      }
      // One's own item in a folder one doesn't see shows no folder: My Drive lists it, as it does what is at its top.
      const mine = up === root || (!up && !picked.driveId && !!(folders[0] ?? picked).ownedByMe);
      if (live) setPath({ id: picked.id, top: mine ? "mine" : picked.driveId ? "drives" : "shared", folders });
    })();
    return () => {
      live = false;
    };
  }, [picked, root]);
  if (!picked || path?.id !== picked.id) return null;
  const top = { mine: ["drive", "nav.myDrive", "/drive/my-drive"], drives: ["sharedDrive", "nav.sharedDrives", "/drive/shared-drives"], shared: ["people", "nav.sharedWithMe", "/drive/shared-with-me"] } as const;
  const [icon, name, address] = top[path.top];
  return (
    <nav className="path-bar" aria-label={t("path.label")}>
      <button className="path-step" onClick={() => go(address)}>
        <Icon name={icon} size={18} /> <span className="file-name">{t(name)}</span>
      </button>
      {(together ? path.folders : [...path.folders, picked]).map((step) => (
        <span key={step.id} className="path-part">
          <Icon name="right" size={18} />
          <button className="path-step" disabled={step.mimeType !== FOLDER} onClick={() => go(folderPath(step.id, root))}>
            {step.driveId === step.id ? <Icon name="sharedDrive" size={18} /> : <KindIcon kind={shownKind(step)} color={step.folderColorRgb} shared={step.shared} />}
            <span className="file-name">{step.name}</span>
          </button>
        </span>
      ))}
      {together && (
        <span className="path-part">
          <Icon name="right" size={18} />
          <span className="path-step path-count">{t("selection.count", { count: all.length })}</span>
        </span>
      )}
    </nav>
  );
}
