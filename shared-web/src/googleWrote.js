// Whether a Word file is as Google Docs wrote it. It says in no place what program made it, and what it says of times
// is otherwise than Word's: made on a server, they are universal times, where Word and the Office Editor here write
// what the clock of the person showed, both with a Z at the end. So it is told by what it alone has: a name for each
// piece it could put back in its own document (goog_rdk), or a saving's number of none for every run — and by the page
// of what program made it, which it hasn't, and any other that saves the file again puts in it with times of its own.

const program = "docProps/app.xml", marks = /\bw:val="goog_rdk_\d|\bw:rsidDel="0{8}"/u;

/** `names` its parts' and `document` its words' part, asked for only where the names leave it open. */
export const googleWrote = async (names, document) => !names.includes(program) && marks.test(await document());
