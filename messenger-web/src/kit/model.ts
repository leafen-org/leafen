// Block Kit as an app writes it: blocks, the elements in them people press,
// choose and write in, and what those hold (state), as Slack's apps are told.
import { richBlocks } from "../richtext";
import type { Word } from "../words";

export type Text = { type?: string; text?: string; emoji?: boolean; verbatim?: boolean };
export type Option = { text?: Text; value?: string; description?: Text; url?: string };
export type Group = { label?: Text; options?: Option[] };
export type Ask = { title?: Text; text?: Text; confirm?: Text; deny?: Text; style?: string };
export type Element = {
  type?: string;
  action_id?: string;
  text?: Text;
  value?: string;
  url?: string;
  style?: string;
  confirm?: Ask;
  placeholder?: Text;
  options?: Option[];
  option_groups?: Group[];
  accessibility_label?: string;
  alt_text?: string;
  image_url?: string;
  slack_file?: { id?: string; url?: string };
  min_query_length?: number;
  max_selected_items?: number;
  max_files?: number;
  multiline?: boolean;
  min_length?: number;
  max_length?: number;
  min_value?: string;
  max_value?: string;
  is_decimal_allowed?: boolean;
  default_to_current_conversation?: boolean;
  focus_on_load?: boolean;
  dispatch_action_config?: { trigger_actions_on?: string[] };
  positive_button?: { text?: Text; value?: string };
  negative_button?: { text?: Text; value?: string };
  icon?: string;
  // What a workflow_button starts: an app's link, and what it gives it.
  workflow?: { trigger?: { url?: string; customizable_input_parameters?: { name: string; value: string }[] } };
  [initial: `initial_${string}`]: unknown;
};
export type Block = {
  type?: string;
  block_id?: string;
  text?: Text | string;
  fields?: Text[];
  accessory?: Element;
  elements?: (Element & Text)[];
  element?: Element;
  label?: Text;
  hint?: Text;
  optional?: boolean;
  dispatch_action?: boolean;
  title?: Text;
  alt_text?: string;
  image_url?: string;
  slack_file?: { id?: string; url?: string };
  description?: Text;
  title_url?: string;
  video_url?: string;
  thumbnail_url?: string;
  author_name?: string;
  provider_name?: string;
  rows?: Cell[][];
  column_settings?: ({ align?: string; is_wrapped?: boolean } | null)[];
  expand?: boolean;
  // A meeting held elsewhere.
  call_id?: string;
  // A task an app is at, and a plan of them.
  task_id?: string;
  status?: string;
  details?: unknown;
  output?: unknown;
  sources?: { type?: string; url?: string; text?: string }[];
  tasks?: Block[];
};
export type Cell = { type?: string; text?: string; elements?: unknown };
/** What an element holds, as Slack tells an app: its type, and what is
 * written or chosen in it under the name of its kind. */
export type Held = { type: string; [name: string]: unknown };
export type State = Record<string, Record<string, Held>>;

/** An app's window or home. */
export type View = {
  id: string;
  type: "modal" | "home";
  app_id: string;
  hash?: string;
  root_view_id?: string;
  previous_view_id?: string | null;
  title?: Text;
  submit?: Text | null;
  close?: Text | null;
  blocks?: Block[];
  submit_disabled?: boolean;
};

export const blocksOf = (given: unknown): Block[] => (Array.isArray(given) ? (given.filter((one) => one && typeof one === "object") as Block[]) : []);

/** Whether blocks have more than a message's own rich text. */
export const drawn = (given: unknown): boolean => blocksOf(given).length > richBlocks(given).length;

// The name each kind of element holds its choice under, and what it starts
// with.
const HOLDS: Record<string, [string, string]> = {
  static_select: ["selected_option", "initial_option"],
  external_select: ["selected_option", "initial_option"],
  users_select: ["selected_user", "initial_user"],
  conversations_select: ["selected_conversation", "initial_conversation"],
  channels_select: ["selected_channel", "initial_channel"],
  multi_static_select: ["selected_options", "initial_options"],
  multi_external_select: ["selected_options", "initial_options"],
  multi_users_select: ["selected_users", "initial_users"],
  multi_conversations_select: ["selected_conversations", "initial_conversations"],
  multi_channels_select: ["selected_channels", "initial_channels"],
  radio_buttons: ["selected_option", "initial_option"],
  checkboxes: ["selected_options", "initial_options"],
  datepicker: ["selected_date", "initial_date"],
  timepicker: ["selected_time", "initial_time"],
  datetimepicker: ["selected_date_time", "initial_date_time"],
  plain_text_input: ["value", "initial_value"],
  email_text_input: ["value", "initial_value"],
  url_text_input: ["value", "initial_value"],
  number_input: ["value", "initial_value"],
  rich_text_input: ["rich_text_value", "initial_value"],
  file_input: ["files", "initial_files"],
};

/** The name an element's choice goes by, "" for one that holds nothing. */
export const holds = (element: Element): string => HOLDS[element.type ?? ""]?.[0] ?? "";

const many = (name: string) => name.endsWith("s") && name !== "value";

const elementsOf = (block: Block): Element[] => [...(block.type === "actions" || block.type === "context_actions" ? (block.elements ?? []) : []),
  ...(block.accessory ? [block.accessory] : []), ...(block.element ? [block.element] : [])];

/** What a view's or a message's elements hold as it opens. What was held
 * already stays while its block and action are still there. */
export function startState(blocks: Block[], before: State = {}, here = ""): State {
  const state: State = {};
  for (const block of blocks) {
    for (const element of elementsOf(block)) {
      const [name, first] = HOLDS[element.type ?? ""] ?? [];
      if (!name || !block.block_id || !element.action_id) continue;
      const kept = before[block.block_id]?.[element.action_id];
      let start = element[first as `initial_${string}`] ?? (many(name) ? [] : null);
      if (start === null && element.default_to_current_conversation && here) start = here;
      (state[block.block_id] ??= {})[element.action_id] = kept?.type === element.type ? kept : { type: element.type!, [name]: start };
    }
  }
  return state;
}

const empty = (held: Held | undefined, name: string) => {
  const value = held?.[name];
  return value === null || value === undefined || value === "" || (Array.isArray(value) && value.length === 0);
};

/** Why each input of a window can't be sent in as it stands: by block, the
 * name of the words that say so. */
export function wrongs(blocks: Block[], state: State): Record<string, Word> {
  const wrong: Record<string, Word> = {};
  for (const block of blocks) {
    const element = block.element;
    if (block.type !== "input" || !element || !block.block_id) continue;
    const name = holds(element);
    const held = state[block.block_id]?.[element.action_id ?? ""];
    if (empty(held, name)) {
      if (!block.optional) wrong[block.block_id] = "kitNeeded";
      continue;
    }
    const value = held?.[name];
    if (element.type === "email_text_input" && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(String(value))) wrong[block.block_id] = "kitEmail";
    if (element.type === "url_text_input" && !/^[a-z][a-z0-9+.-]*:\/\/\S+$/i.test(String(value))) wrong[block.block_id] = "kitLink";
    if (element.type === "number_input") {
      const number = Number(value);
      const fits = Number.isFinite(number) && (element.is_decimal_allowed || Number.isInteger(number)) && number >= Number(element.min_value ?? -Infinity) && number <= Number(element.max_value ?? Infinity);
      if (!fits) wrong[block.block_id] = "kitNumber";
    }
    if (typeof value === "string" && element.min_length && value.length < element.min_length) wrong[block.block_id] = "kitShort";
  }
  return wrong;
}
