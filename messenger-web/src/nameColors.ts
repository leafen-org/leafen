// A person's own color, the same to everyone and on every device: their
// name is drawn in it in the compact theme (환경설정 › 메시지 및 미디어), as
// one tells the people of a conversation apart there without their photos.
// Apps and workflows keep the page's words color.
const COLORS = ["red", "orange", "amber", "lime", "green", "teal", "cyan", "blue", "indigo", "violet", "pink", "rose"] as const;
const TOKENS: Record<(typeof COLORS)[number], string> = {
  red: "var(--m-name-red)",
  orange: "var(--m-name-orange)",
  amber: "var(--m-name-amber)",
  lime: "var(--m-name-lime)",
  green: "var(--m-name-green)",
  teal: "var(--m-name-teal)",
  cyan: "var(--m-name-cyan)",
  blue: "var(--m-name-blue)",
  indigo: "var(--m-name-indigo)",
  violet: "var(--m-name-violet)",
  pink: "var(--m-name-pink)",
  rose: "var(--m-name-rose)",
};

/** The color of a person, by their ID. */
export function nameColor(id: string): string {
  let sum = 0;
  for (const char of id) sum = (sum * 31 + char.charCodeAt(0)) >>> 0;
  return TOKENS[COLORS[sum % COLORS.length]!];
}
