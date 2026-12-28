// What kind of thing a drive's file is, by its type, and what the mark of
// each kind says on its color: the drive's lists, and every service that
// shows a drive's file by its card, mark it alike.

export type DriveKind =
  | "folder" | "shortcut" | "word" | "excel" | "csv" | "tsv" | "powerpoint" | "hangul" | "pdf" | "image" | "video" | "audio" | "archive" | "text" | "file";

/** The types the drive's own things have, folders and shortcuts, as the Drive API names them. */
export const DRIVE_FOLDER = "application/vnd.google-apps.folder";
export const DRIVE_SHORTCUT = "application/vnd.google-apps.shortcut";

const byType: [RegExp, DriveKind][] = [
  [/wordprocessingml|ms-?word|opendocument\.text/, "word"],
  [/spreadsheetml|ms-excel|opendocument\.spreadsheet/, "excel"],
  [/^text\/csv/, "csv"],
  [/^text\/tab-separated-values/, "tsv"],
  [/presentationml|ms-powerpoint|opendocument\.presentation/, "powerpoint"],
  [/hwp/, "hangul"],
  [/^application\/pdf$/, "pdf"],
  [/^image\//, "image"],
  [/^video\//, "video"],
  [/^audio\//, "audio"],
  [/zip|x-7z|x-rar|x-tar|gzip/, "archive"],
  [/^text\/|json$|xml$|markdown/, "text"],
];

/** What kind of item a file is, for its mark and its type's name. */
export function driveKindOf(mimeType: string): DriveKind {
  if (mimeType === DRIVE_FOLDER) return "folder";
  if (mimeType === DRIVE_SHORTCUT) return "shortcut";
  for (const [pattern, kind] of byType) if (pattern.test(mimeType)) return kind;
  return "file";
}

/** What a kind's mark says; "" for one drawn, a folder's and a file's of no kind known. */
export const DRIVE_KIND_LETTERS: Record<DriveKind, string> = {
  folder: "",
  shortcut: "↗",
  word: "W",
  excel: "X",
  csv: "CSV",
  tsv: "CSV",
  powerpoint: "P",
  hangul: "한",
  pdf: "PDF",
  image: "▣",
  video: "▶",
  audio: "♪",
  archive: "Z",
  text: "T",
  file: "",
};

/** How large a mark's letters are beside the mark: several stand smaller. */
export const driveLetterSize = (letters: string, size: number) => size * (letters.length > 1 ? 0.3 : 0.55);

/** A folder's mark, drawn in a square of 24. */
export const DRIVE_FOLDER_SHAPE = "M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2h8.5A1.5 1.5 0 0 1 21 8.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5z";
