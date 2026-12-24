// An item a history tells of, in a chip on a line of its own: pressed, it
// opens as it does in a list; and at the line's end, while the line is pointed
// at or has the keyboard, a button shows the item where it is.
import { api, FOLDER, type ActivityItem, type DriveFile } from "../api";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { folderPath, go } from "../router";
import { detailsCover, useDrive } from "../state";
import { useActions } from "./actions";
import { listedItems } from "./shown";
import { showInPlace } from "./wayTo";

/** A shared drive's top folder, which its history tells of as the drive. */
export const driveRoot = (item?: ActivityItem) => item?.driveFolder?.type === "SHARED_DRIVE_ROOT";

/** What the chips' presses do; asked for once by the history that shows them. */
export type ChipPresses = { open: (item: ActivityItem) => void; find: (item: ActivityItem) => void };

export function useChipPresses(): ChipPresses {
  const { about, focused, fail, setDetailsOpen } = useDrive();
  const actions = useActions();
  // At once with what the page has of the item; else as soon as the drive says what it is now, or that it is gone.
  const withFacts = (item: ActivityItem, then: (file: DriveFile) => void) => {
    const id = item.name.replace(/^items\//u, "");
    const known = focused?.id === id ? focused : listedItems([id]).get(id);
    if (known) then(known);
    else api.get(id).then(then, fail);
  };
  return {
    open: (item) => (item.mimeType === FOLDER ? go(folderPath(item.name.replace(/^items\//u, ""), about.rootFolderId)) : withFacts(item, actions.open)),
    // Where the pane covers the list, it goes for the item to be seen there.
    find: (item) => withFacts(item, (file) => (void showInPlace(file, about.rootFolderId), detailsCover() && setDetailsOpen(false))),
  };
}

/** `presses` null: the chip only names the item. `findable`: it may be shown where it is, as the folder others are told in, and one deleted for good, may not. */
export function ActivityChip({ item, presses, findable }: { item: ActivityItem; presses: ChipPresses | null; findable: boolean }) {
  const { about } = useDrive();
  const root = item.name === `items/${about.rootFolderId}`;
  const drive = driveRoot(item);
  const folder = item.mimeType === FOLDER;
  const name = root ? t("nav.myDrive") : item.title;
  const words = (
    <>
      {root || drive ? (
        <Icon name={drive ? "sharedDrive" : "drive"} size={16} />
      ) : (
        <KindIcon kind={folder ? "folder" : shownKind({ id: "", name: item.title, mimeType: item.mimeType })} size={16} />
      )}
      <span className="file-name">{name}</span>
    </>
  );
  if (!presses) return <span className="activity-item" title={name}>{words}</span>;
  const find = t(folder ? "menu.showFolderLocation" : "menu.showLocation");
  return (
    <span className="activity-line">
      <button className="activity-item" aria-label={name} onPointerEnter={(event) => sayWhole(event.currentTarget, name)} onClick={() => presses.open(item)}>{words}</button>
      {findable && !root && !drive && (
        <button className="icon-button activity-find" aria-label={find} data-tip={find} data-tip-place="above" onClick={() => presses.find(item)}>
          <Icon name="search" size={18} />
        </button>
      )}
    </span>
  );
}

/** A name cut short in its chip is said whole in a tip; one that shows whole needs none. */
function sayWhole(chip: HTMLElement, name: string) {
  const words = chip.querySelector<HTMLElement>(".file-name");
  if (words && words.scrollWidth > words.clientWidth) chip.dataset.tip = name;
  else delete chip.dataset.tip;
}
