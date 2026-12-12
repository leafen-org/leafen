// The character pattern below (CHARACTER and the ranges and groups it is
// built of) is taken from lodash-es 4.18.1 (https://github.com/lodash/lodash,
// _unicodeToArray.js: its reUnicode), under its license:
//
// Copyright OpenJS Foundation and other contributors <https://openjsf.org/>
//
// Based on Underscore.js, copyright Jeremy Ashkenas,
// DocumentCloud and Investigative Reporters & Editors <http://underscorejs.org/>
//
// Permission is hereby granted, free of charge, to any person obtaining
// a copy of this software and associated documentation files (the
// "Software"), to deal in the Software without restriction, including
// without limitation the rights to use, copy, modify, merge, publish,
// distribute, sublicense, and/or sell copies of the Software, and to
// permit persons to whom the Software is furnished to do so, subject to
// the following conditions:
//
// The above copyright notice and this permission notice shall be
// included in all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
// EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
// MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
// NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE
// LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION
// OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION
// WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
//
// The third-party notices list it too (web/notices/THIRD-PARTY-NOTICES.txt).

import { MAX_FORMULA_VALUE_TEXT } from "./formulaSyntax";

// Formulas count text by characters as lodash does: a character is
// a character of the Basic Multilingual Plane with one combining mark, an
// astral character, or a pair of regional indicators (a flag), then an
// optional variation selector and one more combining mark or skin tone, and
// any characters a zero-width joiner joins to it, each with its own; a skin
// tone before another stands alone. length(), padStart() and padEnd() count
// so, and other text functions count UTF-16 units. The server counts the
// same way (database_formula_characters.go).

const COMBINING = "[\\u0300-\\u036f\\ufe20-\\ufe2f\\u20d0-\\u20ff]";
const SKIN_TONE = "\\ud83c[\\udffb-\\udfff]";
const MODIFIER = `(?:${COMBINING}|${SKIN_TONE})?`;
const VARIATION = "[\\ufe0e\\ufe0f]?";
const BASIC = "[^\\ud800-\\udfff]";
const FLAG = "(?:\\ud83c[\\udde6-\\uddff]){2}";
const ASTRAL = "[\\ud800-\\udbff][\\udc00-\\udfff]";
const JOINED = `(?:\\u200d(?:${BASIC}|${FLAG}|${ASTRAL})${VARIATION}${MODIFIER})*`;
const CHARACTER = new RegExp(
  `${SKIN_TONE}(?=${SKIN_TONE})|(?:${BASIC}${COMBINING}?|${COMBINING}|${FLAG}|${ASTRAL}|[\\ud800-\\udfff])${VARIATION}${MODIFIER}${JOINED}`,
  "g",
);

// formulaCharacters splits text into the characters formulas count.
export function formulaCharacters(text: string): string[] {
  return text.match(CHARACTER) ?? [];
}

// formulaPadding is what padStart and padEnd add to reach a count of
// characters: the fill repeated and cut to whole characters of the repeated
// text.
export function formulaPadding(missing: number, fill: string) {
  const copies = Math.ceil(missing / formulaCharacters(fill).length);
  // All but the last copy are padding, so a longer repeat is too long text.
  if (fill.length * (copies - 1) > MAX_FORMULA_VALUE_TEXT) throw new Error("Formula text is too long");
  return formulaCharacters(fill.repeat(copies)).slice(0, missing).join("");
}
