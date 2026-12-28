// What the app's page and its block share: the words, the theme, an element
// and an amount.
import { context, on } from "./leafen.js";
import { wordsIn } from "./words.js";

export const here = await context;
export const w = await wordsIn(here.language);
document.documentElement.lang = here.language;
document.title = w.title;
const look = ({ theme }) => { if (theme) document.documentElement.dataset.theme = theme; };
look(here);
on("context", look);

export function h(tag, attributes = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attributes)) {
    if (key === "on") for (const [event, handler] of Object.entries(value)) node.addEventListener(event, handler);
    else if (value !== undefined && value !== null && value !== false) node.setAttribute(key, value === true ? "" : String(value));
  }
  node.append(...children.flat().filter((child) => child !== null && child !== undefined && child !== false));
  return node;
}

/** The worker says why in English, for agents too; the screen in the person's words. */
export const reason = (error) => w.reasons[error.message] ?? error.message;

/** An amount in the reader's language, in the currency the request was sent in. */
export function money(value, currency) {
  if (currency === "BTC") return `₿${value.toLocaleString(here.language)}`;
  try {
    if (currency) return new Intl.NumberFormat(here.language, { style: "currency", currency }).format(value);
  } catch { /* a code this browser doesn't know: the number alone */ }
  return value.toLocaleString(here.language);
}
