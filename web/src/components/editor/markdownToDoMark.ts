// A pasted line's to-do mark.

// A list item line's words, its mark and the spaces after it off.
export const itemWordsOf = (line: string) => line.replace(/^(?:[-+*]|\d{1,9}[.)])[ \t]+/u, "");

/**
 * Words starting with "[ ]" or "[x]" — never "[X]" — are a to-do's. Spaces
 * after the mark end it; anything else, or nothing, leaves it in the words
 * ("[ ]" is a to-do "[ ]", "[x]a" a done one "[x]a", "[ ]⇥a" a to-do "[ ]⇥a").
 */
function wordsToDoMark(words: string) {
  const mark = /^\[([ x])\]( +(?=\S))?/u.exec(words);
  return mark ? { checked: mark[1] === "x", words: mark[2] ? words.slice(mark[0].length) : words } : null;
}

/**
 * A list item line's to-do mark: the item's words, under any list mark,
 * starting with one
 * ("- [X] a" is a bulleted "[X] a", "1. [x]a" a done to-do "[x]a").
 */
export const toDoMark = (line: string) => wordsToDoMark(itemWordsOf(line));

/**
 * A line's to-do mark with no list mark before it, which makes the line a
 * to-do as a list mark would (plain text pasted): "[ ] a" is a to-do "a",
 * "[x] b" a done one,
 * "[ ]c" a to-do "[ ]c", "  [ ] d" a to-do "d"; "[X] e" and "[] f" stay
 * words, "[x](…)" a link. Right under a list item's or a to-do's words the
 * line goes on them, its mark dropped ("1. a⏎[ ] b" is "a⏎b", "[ ] a⏎[ ] b"
 * a to-do "a⏎b", "1. a⏎[ ]b" "a⏎[ ]b"); under a paragraph's or a quote's it
 * goes on them as written ("p⏎[ ] q"), and a quote's words keep it ("> [ ] q").
 * One line pasted alone stays words ("[ ] a"), as a list mark does there.
 */
export const bareToDoMark = (line: string) => wordsToDoMark(line);
