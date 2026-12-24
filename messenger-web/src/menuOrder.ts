// The messenger's menus: their lines by what each is for, and how each menu
// parts them. The order of the kinds, and what listing by it does, is every
// menu's of Leafen (shared-web's menuOrder), so the same thing is in the same
// place in each: a conversation's ⋮ and its sidebar row's, a message's, a
// file's, a canvas's and a list's all ask here. A line added to any of them
// is first given its place in LINES: another name doesn't compile.
//
// Under them, what is no list of things to do but of places or tools to
// choose from — the rail, the sidebar, the rows of buttons, a channel's
// details — in the parts and the order it shows them.
import { menusOf, type ListPart, type MenuLineOf, type MenuLines, type MenuPart } from "@leafen/shared-web/menuOrder";

/** Every line of the messenger's menus, by what it is for, in the order they are listed. */
const LINES = {
  /** Handing it on, and talking about it. */
  share: ["react", "reply", "message", "share", "copy-link", "copy", "copy-text", "copy-image", "copy-name", "copy-shown-name", "copy-id",
    "to-channel", "comment", "download", "print", "invite", "agent"],
  /** Finding it again, choosing what is seen, and where it opens. */
  pick: ["mark", "open", "details", "open-in", "corner", "new-tab", "home", "split", "people", "thread", "profile", "search", "files",
    "remind", "save", "todo", "add-to-section", "star", "move", "move-new", "vip",
    "filter", "sort", "rows", "group", "freeze", "hide-field", "threads", "default-view", "pin-view", "preferences", "tools", "start-screen", "account"],
  /** How it looks. */
  look: ["cover", "still", "wrap", "show-as", "callout", "status", "away"],
  /** Changing it. */
  edit: ["edit", "settings", "manage", "rename", "topic", "copy-cell", "paste-cell", "field", "tasks", "conceal", "feature"],
  /** Making more of it, moving it, and setting something going with it. */
  grow: ["template", "workflow", "start", "duplicate", "make-new", "files-in-out", "insert", "move-among", "organize", "code-channel", "connect-apps", "call",
    "add-to-folder", "add-as-tab", "channel", "browse", "recent", "new-section"],
  /** Following it: what is told of it, and what it did. */
  watch: ["notify", "tells", "notify-more", "follow", "mute", "pause", "reminder", "versions", "history", "log", "answers"],
  /** Guarding it: who may use it. */
  keep: ["permissions", "passkey"],
  /** What is seldom needed. */
  rare: ["external-link", "automations", "accessibility", "archived", "phone", "app"],
  /** Putting it away: off a list, archived, then thrown away. */
  clear: ["hide", "close", "leave", "clear", "unpublish", "archive", "remove", "delete", "sign-out"],
} as const satisfies MenuLines;

/** A line of a menu, by the name its row has in every menu. */
export type MenuLine = MenuLineOf<typeof LINES>;

/** The parts that say what they are, by their words' keys. */
type Title = "menuMyList" | "menuKeepMine" | "menuPutInChat" | "notifications";

/** How each menu parts its lines; one a menu doesn't name goes by its kind. */
const LAYOUTS = {
  /** A message's ⋮: editing it first, where its writer's hand goes; what the simplified layout folds in over it. */
  message: [
    { lines: ["react", "reply", "todo", "share"] },
    { lines: ["edit"] },
    { lines: ["copy-link", "copy-text", "to-channel"] },
    { lines: ["mark", "remind", "save", "clear", "follow"] },
    { lines: ["organize", "code-channel", "connect-apps"] },
    { kinds: ["clear"] },
  ],
  /** A conversation's ⋮ in its header: what changes it for everyone apart from the reader's own list. */
  conversation: [
    { lines: ["details", "copy", "split", "profile", "search"] },
    { lines: ["call"] },
    { lines: ["settings", "template", "workflow"] },
    { title: "menuMyList", lines: ["star", "move", "vip"] },
    { title: "notifications", lines: ["notify", "notify-more"] },
    { kinds: ["clear"] },
  ],
  /** A sidebar row's: marking it read first, what one opens it for most. */
  row: [
    { lines: ["mark"] },
    { lines: ["details", "copy", "split"] },
    { lines: ["rename"] },
    { lines: ["star", "move", "move-new", "vip"] },
    { title: "notifications", lines: ["notify", "notify-more"] },
    { lines: ["mute"] },
    { kinds: ["clear"] },
  ],
  /** A sidebar section's ⋮: handing it on, what it shows, itself, what is made in it. */
  section: [
    { lines: ["mark"] },
    { lines: ["share"] },
    { lines: ["search", "filter", "sort", "rows"] },
    { lines: ["manage", "rename"] },
    { lines: ["message", "recent", "code-channel", "channel", "browse", "new-section"] },
    { lines: ["mute"] },
    { kinds: ["clear"] },
  ],
  /** A file's ⋮: what the reader alone keeps apart from where everyone sees it. */
  file: [
    { lines: ["thread", "copy-link", "new-tab", "corner", "details", "edit"] },
    { title: "menuKeepMine", lines: ["save", "todo", "add-to-section"] },
    { title: "menuPutInChat", lines: ["add-to-folder", "move", "add-as-tab"] },
    { lines: ["external-link"] },
    { kinds: ["clear"] },
  ],
  /** The menus that hand a file on too — a right-click's, a video's — and a canvas's and a list's, on the same frame. */
  given: [
    { lines: ["react", "comment"] },
    { lines: ["share", "copy-link", "copy-image", "download", "print"] },
    { lines: ["details", "open-in", "corner", "split", "edit", "still"] },
    { title: "menuKeepMine", lines: ["save", "todo", "add-to-section"] },
    { title: "menuPutInChat", lines: ["add-to-folder", "add-as-tab"] },
    { lines: ["show-as", "callout"] },
    { lines: ["threads", "cover", "tasks"] },
    { lines: ["start", "duplicate", "template"] },
    { lines: ["versions", "archived", "automations", "accessibility"] },
    { lines: ["external-link"] },
    { kinds: ["clear"] },
  ],
  /** A tab's of a conversation's own. */
  tab: [
    { lines: ["copy-link", "split"] },
    { lines: ["settings", "rename"] },
    { kinds: ["clear"] },
  ],
  /** A thread's ⋮. */
  thread: [
    { lines: ["copy-link", "split"] },
    { lines: ["call", "code-channel"] },
    { lines: ["follow"] },
  ],
  /** A person's: their name in a message, and their profile's ⋮. */
  person: [
    { lines: ["profile", "message", "share"] },
    { lines: ["copy-name", "copy-shown-name", "copy-link", "copy-id"] },
    { lines: ["files", "vip"] },
    { lines: ["away", "preferences", "account", "passkey"] },
    { kinds: ["clear"] },
  ],
  /** An activity's ⋮ and a to-do's: done with it first, then where it is, then keeping it. */
  activity: [
    { lines: ["mark"] },
    { lines: ["copy-link", "home", "split", "new-tab"] },
    { lines: ["todo", "save", "remind"] },
    { lines: ["mute"] },
    { kinds: ["clear"] },
  ],
  /** What a person's call button opens: beginning one first, what most press it for. */
  calling: [{ lines: ["call", "copy-link"] }],
  /** A past call's ⋮. */
  call: [
    { lines: ["copy-link", "people", "thread", "save"] },
    { lines: ["topic", "call"] },
  ],
  /** A list's item's. */
  item: [
    { lines: ["open", "comment", "copy-link", "share"] },
    { lines: ["copy-cell", "paste-cell", "field"] },
    { lines: ["duplicate", "move-among"] },
    { lines: ["notify", "reminder", "history"] },
    { kinds: ["clear"] },
  ],
  /** A list's field's: what the view shows of it, then the field itself. */
  field: [
    { lines: ["sort", "filter", "group", "freeze", "hide-field", "wrap"] },
    { lines: ["edit", "insert"] },
    { lines: ["notify", "tells"] },
    { kinds: ["clear"] },
  ],
  /** A list's view's. */
  view: [
    { lines: ["copy-link", "default-view", "pin-view"] },
    { lines: ["rename", "duplicate"] },
    { kinds: ["clear"] },
  ],
  /** A workflow's: starting it first, what most open it for. */
  workflow: [
    { lines: ["start"] },
    { lines: ["react", "comment"] },
    { lines: ["copy-link", "share", "copy-id", "details", "vip"] },
    { lines: ["show-as", "callout"] },
    { lines: ["edit", "duplicate", "make-new", "files-in-out", "feature"] },
    { lines: ["permissions", "log", "answers"] },
    { kinds: ["clear"] },
  ],
  /** The menu of the workspace's name: who to work with, how it is set, other devices. */
  workspace: [
    { lines: ["invite", "agent", "browse"] },
    { lines: ["preferences", "tools", "start-screen"] },
    { lines: ["phone", "app"] },
    { kinds: ["clear"] },
  ],
  /** The reader's own picture's: how they show to others, what reaches them, signing out. */
  me: [
    { lines: ["status", "away", "profile"] },
    { lines: ["pause", "preferences", "account"] },
    { kinds: ["clear"] },
  ],
  /** A short menu with no composition of its own. */
  short: [
    { kinds: ["share", "pick"] },
    { kinds: ["look", "edit", "grow"] },
    { kinds: ["watch", "keep", "rare"] },
    { kinds: ["clear"] },
  ],
} as const satisfies Record<string, readonly MenuPart<MenuLine, Title>[]>;

/** A menu of the messenger's by its layout; "plain" parts every kind. */
export type MenuName = keyof typeof LAYOUTS | "plain";

const menus = menusOf(LINES, LAYOUTS);
/** A menu's rows in the order and parts it lists them (shared-web's menuOrder). */
export const arrangeMenu = menus.arrange;

// What is chosen from: places, tools and a window's rows.

const parts = <const Item extends string>(...lists: readonly (readonly Item[])[]): readonly ListPart<Item, never>[] => lists.map((items) => ({ items }));

/** The rail's tabs, as they come before a reader puts them in an order of their own (railTabs.ts). */
export const RAIL = ["home", "dms", "activity", "todos", "files", "tools"] as const;

/** What "+" makes: talking now, where people gather, what is worked on together. */
export const MAKES = parts(["message", "huddle"], ["channel", "invite"], ["canvas", "list", "workflow"]);

/** The sidebar's own rows over its sections: what to read, what to come back to, the rest. */
export const LEADS = ["unreads", "threads", "saved", "drafts", "huddles", "directory", "sessions"] as const;

/** The sidebar's sections: what waits first, the reader's own and the built-in ones, then those that come and go. */
export const SECTIONS = ["vip", "stars", "own", "code", "channels", "direct", "external", "temporary", "apps", "setup"] as const;

/** The sections the sidebar's gear begins for the reader, after one of their own naming. */
export const SUGGESTED = ["team", "daily", "news", "social"] as const;

/** A conversation header's buttons: what one does there, then who is in it. */
export const HEADER = ["huddle", "search", "notify", "members", "apps", "more"] as const;

/** A conversation's tabs after its messages, until its people put them in an order of their own (tabOrder.ts):
 * those every conversation has, then its own; `add` is where a canvas is begun while it has none. */
export const TABS = ["pins", "files", "add", "own", "workflows"] as const;

/** The kinds of file the Files tab narrows its list by, as the drive lists its own: documents, those made here first,
 * what is looked at or listened to, then the rest. */
export const FILE_KINDS = parts(["canvas", "list", "spreadsheets", "presentations", "pdfs", "snippets"], ["images", "videos", "audio"], ["emails"]);

/** A message box's formatting: within a line, whole lines, a longer text. */
export const FORMATS = parts(["bold", "italic", "underline", "strike", "link", "code"], ["bulletedList", "orderedList", "quote", "codeBlock"], ["paragraph", "divider"]);

/** The tools over a message, over a file and under a message box (`own` is what that box adds), before their ⋮ or Send. */
export const MESSAGE_TOOLS = ["react", "reply", "todo", "share"] as const;
export const FILE_TOOLS = ["share", "download", "details", "edit"] as const;
export const BOX_TOOLS = parts(["attach", "format", "emoji", "mention", "own", "slash"], ["video", "audio"]);

/** A channel's details, 정보: what it is, who looks after it and whose it is, where it comes from, leaving it. */
export const ABOUT = parts(["name", "description", "topic"], ["managers", "places", "slack"], ["creator", "id"], ["leave"]);

/** Its 설정, card by card: its name, the rules in it, whom it reaches outside, what it keeps, its members' names, putting it away. */
export const SETTINGS = ["name", "rules", "organizations", "connect", "history", "copies", "away"] as const;
/** The rules in it, a line each. */
export const RULES = ["posting", "guests", "automated", "tabs", "members", "guestActs", "huddle", "suggest"] as const;
