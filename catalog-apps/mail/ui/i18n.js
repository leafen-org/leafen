// The app's words in the person's language, from Leafen's catalogs
// (appScreens, which Leafen hands its own apps as context.words;
// screen-words.js), in the shape this screen reads them in: the words that
// take values, the lists, and the tables keyed by what the worker or a
// stored value says.
import { shapedWords } from "./screen-words.js";

const SHAPE = {
  "functions": {
    "tooLong": [
      "limit"
    ],
    "nearlyLong": [
      "kb",
      "limit"
    ],
    "total": [
      "count"
    ],
    "toWho": [
      "names"
    ],
    "unopenable": [
      "count"
    ]
  },
  "lists": [],
  "keys": {}
};

/** The screen's words for the context Leafen gave it. */
export function wordsFor(context) {
  return shapedWords(context, SHAPE);
}

export function applyTheme(app) {
  document.documentElement.dataset.theme = app.context.theme;
  app.onTheme((theme) => { document.documentElement.dataset.theme = theme; });
}

export function element(tag, attributes = {}, ...children) {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(attributes)) {
    if (name === "on") for (const [event, handler] of Object.entries(value)) node.addEventListener(event, handler);
    else if (value !== undefined && value !== null && value !== false) node.setAttribute(name, value === true ? "" : String(value));
  }
  node.append(...children.flat().filter((child) => child !== null && child !== undefined && child !== false));
  return node;
}
