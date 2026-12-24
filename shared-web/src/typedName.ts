// A name typed to confirm a step that can't be undone — archiving a
// teamspace, deleting a workspace or an account, resetting the server — is
// the name asked for when its letters are, whatever their case and however a
// keyboard types its dashes, quotes and spaces: a name holding an en dash,
// curly quotes or a non-breaking space, which no keyboard types as such, is
// typed with the plain ones; spaces around it or doubled don't count, nor
// invisible joiners. The server checks a name it is sent by the same rule
// (internal/app/typed_name.go).

const invisible = /[\u200B-\u200D\u2060\uFEFF]/gu;
const dashes = /[\u2010-\u2015\u2212\uFE58]/gu;
const singleQuotes = /[\u2018-\u201B]/gu;
const doubleQuotes = /[\u201C-\u201F]/gu;

/** The form a typed name is compared in. */
export function typedNameForm(text: string): string {
  return text.normalize("NFKC").replace(invisible, "").replace(dashes, "-").replace(singleQuotes, "'")
    .replace(doubleQuotes, "\"").replace(/\s+/gu, " ").trim().toLowerCase();
}

/** Whether typed is name as a person types it; never for an empty name. */
export function typedNameMatches(typed: string, name: string): boolean {
  const asked = typedNameForm(name);
  return asked !== "" && typedNameForm(typed) === asked;
}
