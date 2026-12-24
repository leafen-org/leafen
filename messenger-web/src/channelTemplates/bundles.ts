// The bundles a channel starts from ("#채널에 템플릿 추가"), in their order:
// each a canvas (two lists for customer support, a list alone for deals) and
// workflows, made in the channel at once. Here is what each is made of; what
// each says — its canvases' writing, its lists' columns, choices and first
// items, its workflows' words — is the messenger's own, in
// words/<language>.json by the same keys.

export type Column = {
  key: string;
  // A list column's type (listdoc), its choices' values and colors for a select.
  type: "text" | "rich_text" | "select" | "user" | "date" | "number" | "rating" | "message" | "channel" | "phone" | "email";
  choices?: [string, string][];
  // What a rating is drawn with, a star where it says nothing; and whether whom a person's column names is told.
  emoji?: string;
  tells?: true;
};
// The views a list has beside all its items: a table or a board, grouped by
// one of its columns (group), sorted by one most first (sort), of the items
// one says so of (only: a choice, a rating, or "viewer", whoever looks at
// it), named by its words' views[key], else by the column it is grouped by;
// the one it opens on (opens), if not all its items.
export type ViewSpec = { key?: string; type: "table" | "board"; group?: string; sort?: string; only?: [string, string]; opens?: true };
export type ListSpec = { key: string; columns: Column[]; tasks?: boolean; views?: ViewSpec[] };
// A workflow, by what it does:
// - notice: a list's item changes in a column (to one choice, given equals) → a message in the channel;
// - welcome: someone joins the channel → a message to them;
// - weekly: on a weekday at a time → a message in the channel;
// - join: from its link → whoever pressed it joins the channel;
// - form: from its link → a form of the list's columns asked → an item in the list,
//   its choices set as set says and its person (who) the one who answered; with
//   post, the answers go to the channel first and the item keeps that message there;
// - emoji: a reaction in the channel to a message an item keeps (by) → that item's column set to a choice.
export type Flow =
  | { key: string; kind: "notice"; list: string; column: string; equals?: string }
  | { key: string; kind: "welcome" }
  | { key: string; kind: "weekly"; day: string; at: string }
  | { key: string; kind: "join" }
  | { key: string; kind: "form"; list: string; asks: string[]; set?: Record<string, string>; who?: string; post?: string }
  | { key: string; kind: "emoji"; list: string; emoji: string; column: string; set: string; by: string };
export type Bundle = { key: string; canvases: string[]; lists: ListSpec[]; flows: Flow[]; more?: true };

const STATUS: [string, string][] = [["todo", "gray"], ["doing", "blue"], ["blocked", "red"], ["done", "green"]];
const PRIORITY: [string, string][] = [["high", "red"], ["middle", "yellow"], ["low", "gray"]];
const EFFORT: [string, string][] = [["small", "purple"], ["medium", "orange"], ["large", "blue"]];
const text = (key: string): Column => ({ key, type: "text" });
const notes = (key = "notes"): Column => ({ key, type: "rich_text" });
const person = (key: string): Column => ({ key, type: "user" });
const day = (key: string): Column => ({ key, type: "date" });
const status = (choices = STATUS, key = "status"): Column => ({ key, type: "select", choices });
// A list of work: what, its status, how much it matters, what of it, who and by when.
const tracker = (key: string): ListSpec => ({
  key,
  columns: [text("task"), status(), { key: "priority", type: "rating" }, notes(), person("owner"), day("due")],
});
const tasks = (key: string): ListSpec => ({ key, columns: [text("task"), status(), person("owner"), day("due")] });
// What is asked and answered: kept with the message it was asked in.
const questions = (key: string, answered: [string, string][]): ListSpec => ({
  key,
  columns: [text("question"), status(answered), person("asker"), { key: "message", type: "message" }, notes("answer")],
});
const notice = (list: string, key = "notice"): Flow => ({ key, kind: "notice", list, column: "status" });
const welcome: Flow = { key: "welcome", kind: "welcome" };

export const BUNDLES: Bundle[] = [
  { key: "project", canvases: ["overview"], lists: [tracker("tracker")], flows: [notice("tracker"), welcome] },
  {
    key: "help",
    canvases: ["guide"],
    lists: [{ key: "requests", views: [{ type: "board", group: "status", opens: true }], columns: [text("request"), status([["new", "purple"], ...STATUS]), { key: "priority", type: "select", choices: PRIORITY }, person("asker"), notes("details"), person("owner")] }],
    flows: [{ key: "form", kind: "form", list: "requests", asks: ["request", "priority", "details"], set: { status: "new" }, who: "asker" }],
  },
  {
    key: "team",
    canvases: ["resources"],
    // Projects by how much each matters (★ to ★★★), most first.
    lists: [{
      key: "priorities",
      tasks: true,
      views: [
        { key: "mine", type: "table", only: ["owner", "viewer"] },
        { key: "byOwner", type: "board", group: "owner" },
        { key: "byPriority", type: "table", group: "priority", sort: "priority", opens: true },
      ],
      columns: [text("project"), person("owner"), { key: "priority", type: "rating" }, { key: "effort", type: "select", choices: EFFORT }, status(), { key: "channel", type: "channel" }, day("due")],
    }],
    flows: [welcome, { key: "icebreaker", kind: "weekly", day: "mon", at: "10:00" }],
  },
  {
    key: "feedback",
    canvases: ["guide"],
    lists: [{ key: "feedback", columns: [text("feedback"), { key: "kind", type: "select", choices: [["idea", "purple"], ["problem", "red"], ["praise", "green"]] }, status([["new", "purple"], ["reviewing", "blue"], ["planned", "yellow"], ["closed", "gray"]]), person("sender"), notes("details")] }],
    flows: [{ key: "form", kind: "form", list: "feedback", asks: ["feedback", "kind", "details"], set: { status: "new" }, who: "sender" }, notice("feedback")],
  },
  {
    key: "onboarding",
    canvases: ["guide"],
    lists: [{ key: "todos", tasks: true, columns: [text("task"), notes()] }],
    flows: [{ key: "join", kind: "join" }],
  },
  {
    key: "coaching",
    canvases: ["resources"],
    lists: [{ key: "okrs", columns: [text("goal"), notes("results"), status([["todo", "gray"], ["track", "green"], ["risk", "orange"], ["done", "blue"]]), day("due")] }],
    flows: [{ key: "reminder", kind: "weekly", day: "mon", at: "09:00" }],
  },
  {
    key: "deals",
    canvases: [],
    // Deals by their stage, the largest first.
    lists: [{
      key: "deals",
      views: [
        { key: "mine", type: "table", group: "status", sort: "amount", only: ["owner", "viewer"] },
        { key: "newLeads", type: "table", group: "status", only: ["status", "lead"] },
        { key: "top", type: "table", only: ["priority", "3"] },
        { key: "pipeline", type: "table", group: "status", sort: "amount", opens: true },
      ],
      columns: [
        text("deal"), { key: "amount", type: "number" }, { key: "priority", type: "rating", emoji: ":fire:" },
        status([["lead", "gray"], ["talks", "blue"], ["proposal", "yellow"], ["won", "green"], ["lost", "red"]]), { key: "channel", type: "channel" },
        text("next"), text("contact"), { key: "phone", type: "phone" }, { key: "email", type: "email" }, { key: "owner", type: "user", tells: true },
      ],
    }],
    flows: [{ key: "won", kind: "notice", list: "deals", column: "status", equals: "won" }],
  },
  {
    key: "support",
    canvases: ["guide"],
    lists: [
      { key: "feedback", columns: [text("feedback"), { key: "kind", type: "select", choices: [["idea", "purple"], ["problem", "red"], ["praise", "green"]] }, status([["new", "purple"], ["reviewing", "blue"], ["planned", "yellow"], ["closed", "gray"]]), person("sender"), notes("details")] },
      tasks("tasks"),
    ],
    flows: [{ key: "form", kind: "form", list: "feedback", asks: ["feedback", "kind", "details"], set: { status: "new" }, who: "sender" }, notice("tasks")],
    more: true,
  },
  { key: "partner", canvases: ["documents"], lists: [tracker("tracker")], flows: [notice("tracker")], more: true },
  { key: "event", canvases: ["overview"], lists: [tasks("tasks")], flows: [notice("tasks")], more: true },
  {
    key: "expert",
    canvases: ["experts"],
    lists: [questions("questions", [["new", "purple"], ["reviewing", "blue"], ["answered", "green"]])],
    flows: [
      { key: "form", kind: "form", list: "questions", asks: ["question"], set: { status: "new" }, who: "asker", post: "message" },
      { key: "review", kind: "emoji", list: "questions", emoji: "eyes", column: "status", set: "reviewing", by: "message" },
      { key: "answer", kind: "emoji", list: "questions", emoji: "white_check_mark", column: "status", set: "answered", by: "message" },
    ],
    more: true,
  },
  {
    key: "marketing",
    canvases: ["overview"],
    lists: [{ key: "campaign", columns: [text("task"), { key: "where", type: "select", choices: [["email", "blue"], ["social", "pink"], ["web", "cyan"], ["event", "orange"]] }, status(), person("owner"), day("due")] }],
    flows: [welcome],
    more: true,
  },
  {
    key: "enablement",
    canvases: ["hub"],
    lists: [{ key: "tips", columns: [text("tip"), { key: "topic", type: "select", choices: [["prospecting", "blue"], ["demo", "purple"], ["closing", "green"], ["tools", "gray"]] }, person("sender"), notes("details")] }],
    flows: [{ key: "form", kind: "form", list: "tips", asks: ["tip", "topic", "details"], who: "sender" }, welcome],
    more: true,
  },
  {
    key: "bugs",
    canvases: ["guide"],
    lists: [{
      key: "bugs",
      views: [{ type: "board", group: "status", opens: true }],
      columns: [text("bug"), { key: "priority", type: "select", choices: PRIORITY }, status([["new", "purple"], ["triaged", "yellow"], ["fixing", "blue"], ["fixed", "green"]]), person("reporter"), notes("steps")],
    }],
    flows: [{ key: "form", kind: "form", list: "bugs", asks: ["bug", "priority", "steps"], set: { status: "new" }, who: "reporter" }, notice("bugs")],
    more: true,
  },
  {
    key: "brand",
    canvases: ["guidelines"],
    lists: [{ key: "topics", columns: [text("topic"), person("asker"), day("date"), status([["requested", "purple"], ["scheduled", "blue"], ["done", "green"]])] }],
    flows: [{ key: "form", kind: "form", list: "topics", asks: ["topic", "date"], set: { status: "requested" }, who: "asker" }, { key: "reminder", kind: "weekly", day: "mon", at: "09:00" }],
    more: true,
  },
  {
    key: "benefits",
    canvases: ["guide"],
    lists: [questions("questions", [["new", "purple"], ["answered", "green"]])],
    flows: [
      { key: "form", kind: "form", list: "questions", asks: ["question"], set: { status: "new" }, who: "asker", post: "message" },
      { key: "answer", kind: "emoji", list: "questions", emoji: "white_check_mark", column: "status", set: "answered", by: "message" },
    ],
    more: true,
  },
  {
    key: "timeoff",
    canvases: ["guide"],
    lists: [{ key: "requests", columns: [text("request"), person("asker"), day("start"), day("end"), status([["requested", "purple"], ["approved", "green"], ["declined", "red"]])] }],
    flows: [{ key: "form", kind: "form", list: "requests", asks: ["request", "start", "end"], set: { status: "requested" }, who: "asker" }, notice("requests")],
    more: true,
  },
];
