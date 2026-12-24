// The name something an app made itself, a text or bytes, is kept under from
// its screen (save): nothing that runs as it is opened, and under a name that
// says what it is. Bytes say so by how they begin, so a name that ends as
// another kind does, or as none, gets their ending, as the server names one of
// the app's files (internal/platform/file_save_names.go); a text could be any
// of the texts, so its name has to say which.
type Begins = (bytes: Uint8Array) => boolean;

/** The kinds that are kept, by the name's ending, with how each begins where it is no text. */
const kinds: Record<string, Begins | "text"> = {
  csv: "text", tsv: "text", txt: "text", md: "text", json: "text", ics: "text",
  pdf: begins("%PDF-"), png: begins("\x89PNG\r\n\x1a\n"), jpg: begins("\xff\xd8\xff"), jpeg: begins("\xff\xd8\xff"),
  webp: (bytes) => begins("RIFF")(bytes) && begins("WEBP")(bytes.subarray(8)),
  zip: zipped, xlsx: zipped, docx: zipped, pptx: zipped,
};
function begins(text: string): Begins {
  return (bytes) => [...text].every((letter, at) => bytes[at] === letter.charCodeAt(0));
}
/** A zip's first file, or the end of one with none. */
function zipped(bytes: Uint8Array): boolean {
  return begins("PK\x03\x04")(bytes) || begins("PK\x05\x06")(bytes);
}
const office: Record<string, string> = {
  "application/vnd.openxmlformats-officedocument.wordprocessingml.document": "docx",
  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "xlsx",
  "application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
  "application/zip": "zip",
};

/** Endings of files that run, or run something, as they are opened: the server's runningKinds. */
const running = new Set(`exe msi msix msixbundle appx appxbundle bat cmd com scr pif cpl msc msp mst ps1 psm1 vb vbs vbe js jse mjs ws wsf wsh sct hta jar jnlp lnk url scf reg inf
  apk app command workflow scpt dmg pkg iso img vhd vhdx deb rpm appimage run sh bash zsh desktop chm gadget application
  docm dotm xlsm xltm xlam xll pptm potm ppam ppsm sldm
  html htm xhtml xht shtml mht mhtml webarchive svg svgz xml xsl xslt swf`.split(/\s+/u));
/** Endings of safe kinds a name may have come by beside those kept here. */
const others = new Set("jpe jfif gif heic heif avif bmp tif tiff doc xls ppt hwp hwpx odt ods odp rtf log mp3 m4a wav ogg opus flac aac webm mp4 m4v mov avi mkv 3gp".split(" "));

const ending = (name: string) => (name.includes(".") ? name.slice(name.lastIndexOf(".") + 1).toLowerCase() : "");
const texts = Object.keys(kinds).filter((each) => kinds[each] === "text");

/** A name with no folder in it and nothing that isn't seen. */
export const named = (name: unknown): name is string => typeof name === "string" && /^(?:[^\\/:*?"<>|\p{Cc}\p{Cf}]|[\u200c\u200d]){1,255}$/u.test(name) && !name.startsWith(".") && name.trim() !== "";

/**
 * The name something an app made is kept under, where the app calls it `name`;
 * or why it isn't kept: "kind", or the endings one of which its name would
 * have to have.
 */
export async function keptUnder(made: Blob, name: string): Promise<{ as: string } | { endings: string[] } | "kind"> {
  const said = ending(name), first = new Uint8Array(await made.slice(0, 16).arrayBuffer());
  const starts = Object.hasOwn(kinds, said) ? kinds[said] : undefined;
  if (starts === "text" || starts?.(first)) return { as: name };
  if (running.has(said)) return "kind";
  const known = Object.keys(kinds).filter((each) => { const kind = kinds[each]; return kind !== "text" && kind(first); });
  if (known.length) {
    // A zip may be an office file: it is what the app says it is, or one of them.
    const is = known.includes("zip") ? office[made.type] : known[0];
    if (!is) return { endings: known };
    const front = starts || others.has(said) ? name.slice(0, name.lastIndexOf(".")) : name;
    return { as: known.includes(ending(front)) ? front : `${front}.${is}` };
  }
  // What follows the dot in a date or a number is no ending.
  const ends = /^(?=.*[a-z])[a-z0-9]{1,10}$/u.test(said);
  return !ends && /^(?:$|text\/|application\/json)/u.test(made.type) ? { endings: texts } : "kind";
}
