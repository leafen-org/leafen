// The left side's folders: My Drive and Shared drives open with their arrows to
// the folders in them, and each folder to its own, read as it opens.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";
import { useEffect, useState, type DragEvent } from "react";
import { api, FOLDER, quoted } from "../api";
import { knowDrives, shownDrives } from "../drives/drivesShown";
import { useActions } from "../files/actions";
import { droppedFiles } from "../files/dropped";
import { DRAG_TYPE } from "../files/FileTable";
import { ListEnd, usePages } from "../files/pages";
import { listedItems } from "../files/shown";
import { t } from "../i18n";
import { Icon, KindIcon, type IconName } from "../icons";
import { folderPath, go } from "../router";
import { useDrive } from "../state";

/** What is open in the tree, kept while the app is. */
const opened = new Set<string>();

type Branch = { id: string; name: string; path: string; icon: { name: IconName } | { color?: string; shared?: boolean }; inside: "folders" | "drives" };

/** A branch of the tree: its line, and under it, once it is opened, what is in it. */
export function NavBranch({ branch, depth = 0, current, ends = false }: { branch: Branch; depth?: number; current: boolean; /** The last of its part of the menu, which a gap follows. */ ends?: boolean }) {
  const [open, setOpen] = useState(() => opened.has(branch.id));
  const drop = useDropInto(branch);
  const toggle = (next = !open) => {
    if (next) opened.add(branch.id);
    else opened.delete(branch.id);
    setOpen(next);
  };
  return (
    <li role="none" className={ends ? "part-end" : undefined}>
      <div className={`nav-item nav-branch${current ? " current" : ""}${drop.over ? " drop-target" : ""}`} style={{ ["--depth" as string]: depth }} {...drop.on}>
        <button className={`nav-arrow${open ? " open" : ""}`} title={t(open ? "nav.collapse" : "nav.expand", { name: fileNameInLine(branch.name) })} aria-hidden tabIndex={-1} onClick={() => toggle()}>
          <Icon name="right" size={12} />
        </button>
        <button
          className="nav-go"
          role="treeitem"
          tabIndex={-1}
          aria-level={depth + 1}
          aria-selected={current}
          aria-current={current ? "page" : undefined}
          aria-expanded={open}
          data-tip={branch.name}
          onClick={() => go(branch.path)}
          onKeyDown={(event) => {
            if ((event.key === aheadKey() && !open) || (event.key === backKey() && open)) {
              event.stopPropagation();
              event.preventDefault();
              toggle(event.key === aheadKey());
            }
          }}
        >
          {"name" in branch.icon ? <Icon name={branch.icon.name} /> : <KindIcon kind="folder" color={branch.icon.color} shared={branch.icon.shared} />}
          <span className="nav-name">{branch.name}</span>
        </button>
      </div>
      {open && <Inside branch={branch} depth={depth + 1} />}
    </li>
  );
}

/** What is dropped on a folder of the tree goes into it: items of a list move there, files of the computer go up. */
function useDropInto(branch: Branch) {
  const { fail, uploadFiles } = useDrive();
  const actions = useActions();
  const [over, setOver] = useState(false);
  const takes = (event: DragEvent) => branch.inside === "folders" && (event.dataTransfer.types.includes(DRAG_TYPE) || event.dataTransfer.types.includes("Files"));
  return {
    over,
    on: {
      onDragOver: (event: DragEvent) => {
        if (!takes(event)) return;
        event.preventDefault();
        setOver(true);
      },
      onDragLeave: (event: DragEvent) => !event.currentTarget.contains(event.relatedTarget as Node | null) && setOver(false),
      onDrop: (event: DragEvent) => {
        setOver(false);
        if (!takes(event)) return;
        event.preventDefault();
        const ids = event.dataTransfer.getData(DRAG_TYPE);
        if (!ids) return void droppedFiles(event.dataTransfer).then((sent) => uploadFiles(sent, branch.id), fail);
        // As the list they are dragged from shows them, so they leave it at once.
        const dragged = (JSON.parse(ids) as string[]).filter((id) => id !== branch.id), listed = listedItems(dragged);
        Promise.all(dragged.map((id) => listed.get(id) ?? api.get(id)))
          .then((files) => (files.length ? actions.moveTo(files, { id: branch.id, name: branch.name, mimeType: FOLDER }) : undefined))
          .catch(fail);
      },
    },
  };
}

function Inside({ branch, depth }: { branch: Branch; depth: number }) {
  return branch.inside === "drives" ? <DrivesInside depth={depth} /> : <FoldersInside branch={branch} depth={depth} />;
}

const shownDrivesWith = { keep: shownDrives.kept, edits: shownDrives.edits };
const NOT_HIDDEN = "hidden = false";
const readDrives = (token?: string) => api.drives(NOT_HIDDEN, token).then((answer) => ({ items: answer.drives, next: answer.nextPageToken }));
function DrivesInside({ depth }: { depth: number }) {
  const { tick, aside, fail, about } = useDrive();
  const { items, more } = usePages(readDrives, NOT_HIDDEN, `${tick} ${aside}`, fail, shownDrivesWith);
  useEffect(() => void (items && knowDrives(items)), [items]);
  // One hidden leaves the tree at once.
  const branches = items?.filter((drive) => !drive.hidden).map((drive): Branch =>
    ({ id: drive.id, name: drive.name, path: folderPath(drive.id, about.rootFolderId), icon: { name: "sharedDrive" }, inside: "folders" }));
  return <Branches depth={depth} more={more} items={branches} />;
}

function FoldersInside({ branch, depth }: { branch: Branch; depth: number }) {
  const { tick, aside, fail, about } = useDrive();
  const { items, more } = usePages<Branch>(
    (token) =>
      api.list(`${quoted(branch.id)} in parents and mimeType = ${quoted(FOLDER)} and trashed = false`, "name", token).then((answer) => ({
        items: answer.files.map((folder) => ({
          id: folder.id, name: folder.name, path: folderPath(folder.id, about.rootFolderId),
          icon: { color: folder.folderColorRgb, shared: folder.shared }, inside: "folders" as const,
        })),
        next: answer.nextPageToken,
      })),
    branch.id, `${tick} ${aside}`, fail,
  );
  return <Branches depth={depth} more={more} items={items} />;
}

function Branches({ items, more, depth }: { items: Branch[] | null | undefined; more?: () => void; depth: number }) {
  const here = window.location.pathname;
  if (!items?.length) return null;
  return (
    <ul className="nav-list nav-inside" role="group">
      {items.map((inside) => (
        <NavBranch key={inside.id} branch={inside} depth={depth} current={here === inside.path} />
      ))}
      <ListEnd more={more} />
    </ul>
  );
}
