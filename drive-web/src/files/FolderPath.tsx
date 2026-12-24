// Where the folder being shown is: its own name, pressed for its menu, after
// the folders it is in. Three steps at most: with more above it, or no room for
// them, all but the one it is in go behind three dots; with as little room as a
// phone's, every one of them does.
import { useLayoutEffect, useRef, useState, type DragEvent, type ReactElement, type RefObject } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { FOLDER, type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { PageMenu } from "../Menu";
import { folderPath, go } from "../router";
import { pointOf } from "../shell/pointOf";
import { useDrive } from "../state";

type Step = { key: string; name: string; to: string; icon: ReactElement; folder?: DriveFile };

/** The room a step of the path needs to say its name, and below what room for all of it the path shows its last alone. */
const STEP = 130;
const ALONE = 300;

/** How wide the title the path stands in is, by its own place, not the window: the details beside the list take from it too. */
function useRoom(path: RefObject<HTMLElement | null>): number {
  const [room, setRoom] = useState(window.innerWidth);
  useLayoutEffect(() => {
    const title = path.current?.parentElement;
    if (!title) return;
    const measure = () => setRoom(title.clientWidth);
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(title);
    return () => watch.disconnect();
  }, [path]);
  return room;
}

/** A trail that starts outside one's My Drive, in what others shared: it is led by Shared with me, and no place in the tree is current. */
export const receivedTrail = (trail: DriveFile[], rootId: string): boolean =>
  trail.length > 0 && trail[0].parents?.[0] !== rootId && !trail[0].ownedByMe;

export function FolderPath({ trail, inDrive, app = false, dropOn, onMenu, onShare }: {
  trail: DriveFile[]; /** Its shared drive leads the trail. */ inDrive: boolean; /** An installed app's place leads it, under App files. */ app?: boolean;
  dropOn: (folder: DriveFile) => { onDragOver: (event: DragEvent) => void; onDrop: (event: DragEvent) => void };
  onMenu: (folder: DriveFile, x: number, y: number) => void; onShare: (folder: DriveFile) => void;
}) {
  const { about } = useDrive();
  const path = useRef<HTMLElement>(null);
  const room = useRoom(path);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const last = trail[trail.length - 1];
  // A folder in the trash, put there while it was open too, is shown in it.
  const binned = trail.findIndex((folder) => folder.trashed);
  const received = receivedTrail(trail, about.rootFolderId);
  const above = [
    ...(binned >= 0 ? [{ key: "trash", name: t("nav.trash"), to: "/drive/trash", icon: <Icon name="trash" size={20} /> }] : inDrive ? []
      : app ? [{ key: "apps", name: t("nav.appFiles"), to: "/drive/apps", icon: <Icon name="apps" size={20} /> }] : received
      ? [{ key: "shared", name: t("nav.sharedWithMe"), to: "/drive/shared-with-me", icon: <Icon name="people" size={20} /> }]
      : [{ key: "mine", name: t("nav.myDrive"), to: "/drive/my-drive", icon: <Icon name="drive" size={20} />, folder: { id: about.rootFolderId, name: t("nav.myDrive"), mimeType: FOLDER } }]),
    ...trail.slice(Math.max(binned, 0), -1).map((folder, index) => ({
      key: folder.id, name: folder.name, to: folderPath(folder.id, about.rootFolderId), folder,
      icon: inDrive && binned < 0 && index === 0 ? <Icon name="sharedDrive" size={20} />
        : <KindIcon kind="folder" size={20} color={folder.folderColorRgb} shared={folder.shared} limited={folder.inheritedPermissionsDisabled} />,
    })),
  ] as Step[];
  const put = room < ALONE ? above.length : above.length > 2 || room < STEP * (above.length + 1) ? above.length - 1 : 0;
  return (
    <nav ref={path} className="breadcrumb" aria-label={t("path.label")}>
      {put > 0 && (
        <button
          className="icon-button crumb-more" aria-label={t("path.show")} aria-haspopup="menu"
          onClick={(event) => {
            const box = event.currentTarget.getBoundingClientRect();
            setMenu({ x: startOf(box), y: box.bottom });
          }}
        >
          <Icon name="dots" size={20} />
        </button>
      )}
      {above.slice(put).map((step, index) => (
        <span key={step.key} className="crumb-part">
          {(put > 0 || index > 0) && <Icon name="right" size={18} />}
          <button className={`crumb${put > 0 || index > 0 ? "" : " lead"}`} onClick={() => go(step.to)} {...(step.folder ? dropOn(step.folder) : {})}>
            <span className="crumb-name">{step.name}</span>
          </button>
        </span>
      ))}
      <span key={last.id} className="crumb-part now">
        <Icon name="right" size={18} />
        <button className="crumb current" aria-haspopup="menu" onClick={(event) => (({ x, y }) => onMenu(last, x, y))(pointOf(event))}>
          <span className="crumb-name">{last.name}</span> <Icon name="drop" size={24} />
        </button>
        <WhoseMark folder={last} onShare={() => onShare(last)} />
      </span>
      {menu && (
        <PageMenu
          {...menu} className="item-menu" label={t("path.show")} onClose={() => setMenu(null)}
          items={above.slice(0, put).map((step) => ({ label: step.name, icon: step.icon, onSelect: () => go(step.to) }))}
        />
      )}
    </nav>
  );
}

/** After a folder's name in the head: that it is shared, or its access limited; pressed, its sharing. */
function WhoseMark({ folder, onShare }: { folder: DriveFile; onShare: () => void }) {
  const limited = folder.inheritedPermissionsDisabled === true;
  if (!limited && (!folder.shared || folder.driveId)) return null;
  const said = t(limited ? "row.limited" : "row.share");
  return (
    <button className="icon-button small crumb-mark" aria-label={said} data-tip={said} onClick={onShare}>
      <Icon name={limited ? "noEntry" : "people"} size={18} />
    </button>
  );
}
