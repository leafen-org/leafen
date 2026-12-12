// The app's words in the person's language, from Leafen's catalogs
// (appScreens, which Leafen hands its own apps as context.words;
// screen-words.js), in the shape this screen reads them in: the words that
// take values, the lists, and the tables keyed by what the worker or a
// stored value says.
import { shapedWords } from "./screen-words.js";

const SHAPE = {
  "functions": {
    "prepared": [
      "email",
      "until"
    ],
    "made": [
      "email",
      "date",
      "count"
    ],
    "seen": [
      "when"
    ],
    "members": [
      "count"
    ],
    "waiting": [
      "count"
    ],
    "unlink": [
      "name"
    ],
    "webVaultNotice": [
      "version"
    ],
    "overviewItems": [
      "count"
    ]
  },
  "lists": [
    "roles",
    "steps",
    "signupSteps"
  ],
  "keys": {
    "reasons": {
      "give an email address": "give-an-email-address",
      "your vault is ready; log in to it from your Bitwarden app": "your-vault-is-ready-log-in-to-it-from-your-bitwa",
      "that email has a vault here; choose another": "that-email-has-a-vault-here-choose-another",
      "that email is someone else's in Leafen; use your own": "that-email-is-someone-else-s-in-leafen-use-your",
      "you have no vault here": "you-have-no-vault-here",
      "open the Vault app in an organization": "open-the-vault-app-in-an-organization",
      "only the organization's owners and people admins see its shared vaults": "only-the-organization-s-owners-and-people-admins",
      "make your vault from your Bitwarden app first": "make-your-vault-from-your-bitwarden-app-first",
      "that shared vault isn't here": "that-shared-vault-isn-t-here",
      "only the shared vault's owners and administrators link groups": "only-the-shared-vault-s-owners-and-administrator",
      "that group isn't linked to the shared vault": "that-group-isn-t-linked-to-the-shared-vault",
      "the vault isn't set up in this organization": "the-vault-isn-t-set-up-in-this-organization",
      "too many people to follow while someone waits; the schedule follows them": "too-many-people-to-follow-while-someone-waits-th",
      "the organization's groups couldn't be read": "the-organization-s-groups-couldn-t-be-read",
      "the groups' people couldn't be read": "the-groups-people-couldn-t-be-read",
      "the app's people couldn't be read": "the-app-s-people-couldn-t-be-read"
    }
  }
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
