// The drive's menus: their lines, by what each is for, and how each menu
// parts them. The order of the kinds, and what listing by it does, is every
// menu's of Leafen (shared-web's menuOrder): an item's menu, several items',
// a folder's, a shortcut's, a shared drive's, a preview's File menu, the bar
// over a list, New and the places at the left all ask here, so the same thing
// is in the same place in each. A line added to any of them is first given
// its place in LINES: another name doesn't compile.
import { listInParts, menusOf, type ListPart, type MenuLineOf, type MenuLines, type MenuPart } from "@leafen/shared-web/menuOrder";
import type { MenuItem } from "./Menu";

/** Every line of the drive's menus, by what it is for, in the order they are listed. */
const LINES = {
  /** Handing it on, taking it with one, and opening it elsewhere. */
  share: ["members", "email-members", "share", "copy-link", "download", "open-with", "approvals", "ask-access"],
  /** Finding it again and choosing what is seen. */
  pick: ["star"],
  /** How it looks. */
  look: ["theme"],
  /** Changing it. */
  edit: ["rename", "label", "drive-labels", "drive-settings", "captions"],
  /** Making more of it, and moving it. */
  grow: ["upload-file", "upload-folder", "new-folder", "word", "excel", "powerpoint", "hangul", "more-kinds", "copy", "move", "shortcut", "organize"],
  /** Looking into it. */
  watch: ["info", "restrictions", "drive-trash"],
  /** Guarding it, and keeping it at hand. */
  keep: ["offline", "restore", "block"],
  /** What is seldom needed. */
  rare: ["print", "import", "more"],
  /** Putting it away: off a list, out of its folder, then thrown away. */
  clear: ["not-helpful", "remove-from-view", "hide-drive", "remove-from-workspace", "trash", "delete"],
} as const satisfies MenuLines;

/** A line of a menu, by the name its row has in every menu. */
export type DriveLine = MenuLineOf<typeof LINES>;

/** How each menu parts its lines; one a menu doesn't name goes by its kind. */
const LAYOUTS = {
  /** A file's, or several items': what comes only for some files stands at its part's end, so the lines over it keep their places. */
  file: [
    { kinds: ["share", "pick"] },
    { kinds: ["look", "edit"] },
    { lines: ["copy", "organize", "offline"], kinds: ["grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** A folder's: the file's, without what a folder hasn't. */
  folder: [
    { kinds: ["share", "pick"] },
    { kinds: ["look", "edit", "grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** What a shortcut points to, the first part of its menu. */
  target: [{ kinds: ["share", "pick", "look", "edit", "grow", "watch", "keep", "rare", "clear"] }],
  /** The shortcut itself, under it. */
  shortcut: [
    { lines: ["rename", "organize", "copy", "info"], kinds: ["share", "pick", "look", "edit", "grow", "watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** One in the trash. */
  trashed: [
    { kinds: ["share", "pick"] },
    { kinds: ["look", "edit", "grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** A preview's File menu. */
  preview: [
    { kinds: ["share"] },
    { kinds: ["look", "edit"] },
    { kinds: ["grow", "pick"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** The bar over a list for what is picked in it, after how many: moving and putting away stand apart, being easily mistaken for each other. */
  bar: [
    { kinds: ["share"] },
    { kinds: ["pick", "look", "edit", "grow", "watch", "keep"] },
    { kinds: ["clear"] },
    { kinds: ["rare"] },
  ],
  /** New: bringing in what one has, making a file, then bringing in what another drive holds. */
  new: [
    { lines: ["upload-file", "upload-folder", "new-folder"] },
    { lines: ["word", "excel", "powerpoint", "hangul", "more-kinds"], kinds: ["grow"] },
    { lines: ["import"], kinds: ["share", "pick", "look", "edit", "watch", "keep", "rare", "clear"] },
  ],
  /** A shared drive's: its people first, as it is a place many use; hiding it, for oneself alone, before deleting it for everyone. */
  drive: [
    { kinds: ["share"] },
    { lines: ["info", "drive-trash"], kinds: ["watch"] },
    { kinds: ["pick", "look", "edit", "grow", "keep", "rare"] },
    { lines: ["hide-drive"] },
    { kinds: ["clear"] },
  ],
} as const satisfies Record<string, readonly MenuPart<DriveLine>[]>;

/** A menu of the drive by its layout; "plain" parts every kind. */
export type DriveMenuName = keyof typeof LAYOUTS | "plain";

const menus = menusOf(LINES, LAYOUTS);
/** A menu's rows in the order and parts it lists them (shared-web's menuOrder). */
export const arrangeMenu = menus.arrange;
/** The same rows in one list. */
export const menuOrdered = menus.ordered;

/** An item of a menu with the name of its line; nothing where the menu has no such line now. */
export type LinedItem = readonly [line: DriveLine, item: MenuItem] | false | null | undefined;

/** A menu's items in the order it lists them, a line between its parts. */
export function menuInOrder(menu: DriveMenuName, items: readonly LinedItem[]): MenuItem[] {
  const shown = items.filter((item) => item !== false && item !== null && item !== undefined);
  return parted(arrangeMenu(menu, shown, ([line]) => line).map((part) => part.rows.map(([, item]) => item)));
}

/** Parts of a menu with a line between each two, one with nothing in it left out. */
export function parted(parts: readonly (readonly MenuItem[])[]): MenuItem[] {
  return parts.filter((part) => part.length > 0).flatMap((part, at) => (at > 0 ? ["separator" as const, ...part] : [...part]));
}

/** The places at the left: where things are kept, lists that pick among them, what was put away, then how much room they take. */
const PLACE_PARTS = [
  { items: ["home", "my-drive", "shared-drives", "shared-with-me", "app-files"] },
  { items: ["recent", "starred", "activity", "workspaces"] },
  { items: ["spam", "trash"] },
  { items: ["storage"] },
] as const satisfies readonly ListPart<string>[];
export type PlaceName = (typeof PLACE_PARTS)[number]["items"][number];
export const placesInParts = <Row>(rows: readonly Row[], placeOf: (row: Row) => PlaceName) => listInParts<Row, PlaceName>(PLACE_PARTS, rows, placeOf);

/** The kinds of file to narrow a list by: what holds others, documents, what is looked at or listened to, then archives. */
const KIND_PARTS = [
  { items: ["folder", "shortcut"] },
  { items: ["hangul", "word", "excel", "powerpoint", "pdf", "markdown", "html"] },
  { items: ["image", "video", "audio"] },
  { items: ["archive"] },
] as const satisfies readonly ListPart<string>[];
export type ListedKind = (typeof KIND_PARTS)[number]["items"][number];
export const kindsInParts = (kinds: readonly ListedKind[]) => listInParts<ListedKind, ListedKind>(KIND_PARTS, kinds, (kind) => kind).map((part) => part.rows);

/** What a list goes by: its times first, as a list is mostly sorted anew to find what is recent, the list's own time before them. */
const SORT_PARTS = [
  { items: ["relevance", "sharedWithMeTime", "trashedTime", "modifiedTime", "modifiedByMeTime", "viewedByMeTime", "name"] },
] as const satisfies readonly ListPart<string>[];
export type SortName = (typeof SORT_PARTS)[number]["items"][number];
export const sortsInOrder = <Key extends SortName>(keys: readonly Key[]): Key[] => listInParts<Key, SortName>(SORT_PARTS, keys, (key) => key).flatMap((part) => part.rows);

/** What else a person's role menu holds under the roles: handing their invitation on and when their access ends, then what isn't easily taken back. */
const ACCESS_PARTS = [
  { items: ["copy-invitation", "expiry"] },
  { items: ["transfer", "remove"] },
] as const satisfies readonly ListPart<string>[];
export type AccessLine = (typeof ACCESS_PARTS)[number]["items"][number];
export const accessInParts = <Row>(rows: readonly Row[], lineOf: (row: Row) => AccessLine) => listInParts<Row, AccessLine>(ACCESS_PARTS, rows, lineOf);
