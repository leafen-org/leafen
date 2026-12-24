// An item's facts in the details: its kind, its size, where it is, whose it
// is, and when it was changed, opened and made; a shortcut's are its own,
// ending with the item it points to.
import { useEffect, useState } from "react";
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { formatNumericDay as dayOf, formatSize, kindName, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { folderPath, go } from "../router";
import { useOrganization } from "../share/GeneralAccess";
import { useDrive } from "../state";
import { appPlaceOf } from "./appPlaces";
import { useKeeping } from "./keeping";
import { likeFolder } from "./shortcuts";

/** Whether what a file takes is the organization's storage, said so to whoever doesn't own it: a shared drive's, or of someone in the organization. */
const organizations = (file: DriveFile) => Boolean(file.driveId) || !(file.owners?.[0]?.me || file.leafenOwnerOutside);

/** The name of the folder an item is in, "" where the person doesn't see it. */
function useLocation(file: DriveFile): string {
  const { about } = useDrive();
  const [location, setLocation] = useState("");
  const parent = file.parents?.[0];
  useEffect(() => {
    if (!parent) return setLocation("");
    if (parent === about.rootFolderId) return setLocation(t("nav.myDrive"));
    let live = true;
    api.get(parent).then((folder) => live && setLocation(folder.name), () => live && setLocation(""));
    return () => {
      live = false;
    };
  }, [parent, about.rootFolderId]);
  return location;
}

/** `original`: the item a shortcut points to and what its chip does, where the person can open it. */
export function ItemFacts({ file, original }: { file: DriveFile; original?: { name: string; open: () => void } }) {
  const { about } = useDrive();
  const organization = useOrganization();
  const keeping = useKeeping();
  const location = useLocation(file);
  const app = appPlaceOf(file), shortcut = file.mimeType === SHORTCUT;
  const who = app ? undefined : file.driveId ? file.leafenCreator : file.owners?.[0];
  return (
    <dl className="facts">
      <dt>{t("details.type")}</dt>
      <dd>{shortcut ? t("details.shortcutTo", { kind: kindName(shownKind(file)) }) : kindName(shownKind(file))}</dd>
      {file.size !== undefined && !shortcut && (
        <>
          <dt>{t("details.size")}</dt>
          <dd>{formatSize(file.size)}</dd>
          <dt>{t("details.storageUsed")}</dt>
          <dd>{formatSize(file.quotaBytesUsed)}{!app && organizations(file) && ` ${t("details.ownedBy", { owner: organization })}`}</dd>
        </>
      )}
      {/* A picture's width by its height. */}
      {file.imageMediaMetadata?.width !== undefined && file.imageMediaMetadata.height !== undefined && (
        <>
          <dt>{t("details.size")}</dt>
          <dd>{t("details.dimensions", { width: String(file.imageMediaMetadata.width), height: String(file.imageMediaMetadata.height) })}</dd>
        </>
      )}
      {location && (
        <>
          <dt>{t("details.location")}</dt>
          <dd>
            {/* The folder it is in, a chip that goes there. */}
            <button className="detail-place" onClick={() => go(folderPath(file.parents?.[0] ?? about.rootFolderId, about.rootFolderId))}>
              {file.parents?.[0] === about.rootFolderId ? <Icon name="drive" size={18} /> : <KindIcon kind="folder" size={18} />}
              <span>{location}</span>
            </button>
          </dd>
        </>
      )}
      {/* A shared drive's file has no owner: it says who made it, where that is known. */}
      {who && (
        <>
          <dt>{t(file.driveId ? "drives.creator" : "details.owner")}</dt>
          <dd>{who.me ? t("owner.me") : who.displayName || who.emailAddress}</dd>
        </>
      )}
      <dt>{t("details.modified")}</dt>
      <dd className="detail-dated">
        {file.lastModifyingUser ? t(file.lastModifyingUser.me ? "details.modifiedByMe" : "details.modifiedBy", { when: dayOf(file.modifiedTime), who: file.lastModifyingUser.displayName ?? "" }) : dayOf(file.modifiedTime)}
        {/* A file's own versions from beside when it changed. */}
        {!app && file.mimeType !== FOLDER && file.capabilities?.canReadRevisions !== false && !file.mimeType.startsWith("application/vnd.google-apps") && (
          <button className="icon-button small" aria-label={t("menu.versions")} data-tip={t("menu.versions")} onClick={() => keeping.versions(file)}>
            <Icon name="restore" size={18} />
          </button>
        )}
      </dd>
      {file.viewedByMeTime && !shortcut && (
        <>
          <dt>{t("details.opened")}</dt>
          <dd>{t("details.openedByMe", { when: dayOf(file.viewedByMeTime) })}</dd>
        </>
      )}
      <dt>{t("details.created")}</dt>
      <dd>{dayOf(file.createdTime)}</dd>
      {original && (
        <>
          <dt>{t(likeFolder(file) ? "shortcut.originalFolder" : "shortcut.originalFile")}</dt>
          <dd>
            <button className="detail-place" onClick={original.open}>
              <KindIcon kind={shownKind(file)} size={18} />
              <span>{original.name}</span>
            </button>
          </dd>
        </>
      )}
    </dl>
  );
}
