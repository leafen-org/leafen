import { menusOf, type MenuLineOf, type MenuLines, type MenuPart } from "../../../shared-web/src/menuOrder";

// The pages' menus: their lines, by what each is for, and how each menu parts
// them. The order of the kinds, and what listing by it does, is every menu's
// of Leafen (shared-web's menuOrder): a page's menu, its sidebar row's, a
// database row's, a block's, a column's and a phone's sheets all ask here, so
// the same thing is in the same place in each. A line added to any of them is
// first given its place in LINES: another name doesn't compile.

/** Every line of the pages' menus, by what it is for, in the order they are listed. */
const LINES = {
  /** Handing it on, and talking about it. */
  share: ["invite", "share", "comment", "copy-source", "link", "copy-link", "copy-links", "contents", "copy-code", "copy-image", "download", "save-copy-to-drive",
    "send", "suggest", "present", "export", "import", "save-as", "view-link"],
  /** Finding it again, choosing what is seen, and where it opens. */
  pick: ["favorite", "filter", "sort", "group", "subGroup", "calculate", "hide", "freeze", "openIn", "open-page", "new-tab", "open-tab", "full", "open-full",
    "side", "side-peek", "open-side", "openWith", "full-screen", "view-original", "open-link", "all-documents", "archived",
    "to-sidebar", "teamspace", "sort-by", "open-in", "open-place", "views"],
  /** How it looks. */
  look: ["fonts", "theme", "fullWidth", "head", "layout", "customize", "showTitle", "titleIcons", "mapHeight", "chart", "visibility", "wrap", "statusDisplay",
    "pageIcons", "fullUrl", "conditionalColor", "subitems",
    "tabs-as", "title-shown", "relation-display", "limit", "show-icons",
    "fit-width", "header-row", "header-column", "align", "direction", "code-wrap"],
  /** Changing it. */
  edit: ["undo", "redo", "turn-database", "table-database", "to-table", "turn", "turn-mention", "color", "listFormat", "clickEffect", "crop", "imageLink", "altText", "icon", "edit-icon",
    "rename", "edit", "type", "properties", "replace", "caption", "language", "code-format", "merge-csv", "unsync-all", "synced", "wiki", "convert-menu",
    "edit-properties", "convert-type", "more-settings", "source", "data-sources",
    "repeat", "default", "templates", "merge", "unmerge", "join", "request", "join-as-owner", "become-owner", "settings"],
  /** Making more of it, and moving it. */
  grow: ["insert-left", "insert-right", "insert-below", "duplicate", "duplicate-menu", "duplicate-empty", "duplicate-private", "move", "move-top", "move-left", "move-right", "move-row",
    "add", "add-to-layout", "new-teamspace", "move-up", "move-down"],
  /** Following it. */
  watch: ["notify", "history", "analytics", "read-log"],
  /** Guarding it, and keeping it at hand. */
  keep: ["lock", "access", "offline"],
  /** What is seldom needed. */
  rare: ["connections", "automations", "structure", "more", "apps", "developer", "customize-sidebar"],
  /** Putting it away: off a list, archived, then thrown away. */
  clear: ["clear-contents", "remove-recent", "remove", "leave", "archive", "trash", "delete"],
} as const satisfies MenuLines;

/** A line of a menu, by the name its row has in every menu. */
export type MenuLine = MenuLineOf<typeof LINES>;

/** How each menu parts its lines; one a menu doesn't name goes by its kind. What apps add stands apart from Leafen's own. */
const LAYOUTS = {
  /** A page's "…" and a database page's. */
  page: [
    { kinds: ["share"] },
    { kinds: ["pick", "look", "edit", "grow"] },
    { kinds: ["watch", "keep"] },
    { kinds: ["rare"] },
    { lines: ["apps"] },
    { lines: ["developer"] },
    { kinds: ["clear"] },
  ],
  /** The list its "더 보기" opens. */
  pageMore: [
    { kinds: ["share"] },
    { kinds: ["pick", "look", "edit", "grow"] },
    { kinds: ["watch", "keep"] },
    { kinds: ["rare", "clear"] },
  ],
  /** A row's "…" in the sidebar, and a database row's in its view. */
  row: [
    { kinds: ["share"] },
    { kinds: ["pick"] },
    { kinds: ["look", "edit"] },
    { kinds: ["grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { lines: ["apps"] },
    { kinds: ["clear"] },
  ],
  /** A section's or a shortcut's "…" in the sidebar, and a teamspace's: what it shows and how, all together. */
  section: [
    { kinds: ["share"] },
    { kinds: ["pick", "look", "edit"] },
    { kinds: ["grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** A page's sheet on a phone, which lists what "더 보기" holds after the rest. */
  pageSheet: [
    { kinds: ["share"] },
    { kinds: ["pick"] },
    { lines: ["fonts"] },
    { kinds: ["look", "edit", "grow"] },
    { kinds: ["watch", "keep"] },
    { lines: ["export", "import", "wiki", "offline"], kinds: ["rare"] },
    { kinds: ["clear"] },
  ],
  /** A block's menu: what it turns into and its color stay first, where the hand looks for them. */
  block: [
    { lines: ["turn-database", "table-database", "to-table", "turn", "turn-mention", "color"], kinds: ["edit", "look"] },
    { kinds: ["share"] },
    { kinds: ["pick"] },
    { kinds: ["grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** A column's menu: what changes in this view alone apart from what changes in every view of the database. */
  column: [
    { title: "thisView", kinds: ["pick"], lines: ["filter", "sort", "group", "calculate", "hide", "freeze", "wrap", "statusDisplay", "pageIcons"] },
    { title: "everyView", lines: ["fullUrl", "edit", "type", "insert-left", "insert-right", "duplicate", "access"],
      kinds: ["share", "look", "edit", "grow", "watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** A property's on a database page: how it shows there before the layout every page has. */
  property: [
    { kinds: ["share"] },
    { lines: ["relation-display", "visibility", "customize"], kinds: ["pick", "look", "edit"] },
    { kinds: ["grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
  /** A view's settings, its panel, popover and phone's sheet: as a column's menu, what changes in this view alone first. */
  viewSettings: [
    { title: "thisView", kinds: ["share", "look"], lines: ["filter", "sort", "group", "subGroup", "layout", "showTitle", "titleIcons", "mapHeight", "chart",
      "visibility", "conditionalColor", "subitems", "open-page", "save-as", "view-link"] },
    { title: "everyView", kinds: ["pick", "edit", "grow", "watch", "keep", "rare", "clear"],
      lines: ["edit-properties", "archived", "automations", "structure", "convert-type", "more-settings", "source", "data-sources", "lock"] },
  ],
  /** What its "구조와 원본" holds: the database's structure and where its rows come from. */
  viewStructure: [
    { lines: ["convert-type", "more-settings", "source", "data-sources", "lock"], kinds: ["share", "pick", "look", "edit", "grow", "watch", "keep", "rare", "clear"] },
  ],
} as const satisfies Record<string, readonly MenuPart<MenuLine>[]>;

const menus = menusOf(LINES, LAYOUTS);
/** A menu's rows in the order and parts it lists them (shared-web's menuOrder). */
export const arrangeMenu = menus.arrange;
/** The same rows in one list. */
export const menuOrdered = menus.ordered;
/** The same, each row told by `mark` whether a line goes before it: the first row of every part but the menu's first. */
export function menuParted<Row>(menu: MenuLayoutName, rows: readonly Row[], lineOf: (row: Row) => MenuLine, mark: (row: Row, starts: boolean) => Row): Row[] {
  return arrangeMenu(menu, rows, lineOf).flatMap((part, at) => part.rows.map((row, index) => mark(row, at > 0 && index === 0)));
}
/** A menu of the pages by its layout; "plain" parts every kind. */
export type MenuLayoutName = keyof typeof LAYOUTS | "plain";
