/**
 * Video files by the ending of their name or address — the one list every
 * place that reads a file or a link as a video goes by. A video block plays
 * such a link in its player (one this device can't play says so on its
 * plate, by its ending); a link window or a paste makes a video of it; and a
 * file the browser names no type of (none, or "application/octet-stream")
 * becomes a video block and is kept as the type beside its ending. An ".ogg"
 * is a sound's ending as well: a video block plays it and a plain embed's
 * link window makes a video of it, a paste offers a video or a sound, the
 * video first, and a media block's link window or a file with no type takes
 * it as a sound.
 */
const VIDEO_FILE_TYPES: Readonly<Record<string, string>> = {
  "3g2": "video/3gpp2", "3gp": "video/3gpp", asf: "video/x-ms-asf", avi: "video/x-msvideo", f4v: "video/x-f4v",
  flv: "video/x-flv", m2v: "video/mpeg", m4v: "video/x-m4v", mkv: "video/x-matroska", mov: "video/quicktime",
  mp4: "video/mp4", mpe: "video/mpeg", mpeg: "video/mpeg", mpg: "video/mpeg", ogg: "video/ogg", ogv: "video/ogg",
  qt: "video/quicktime", vob: "video/mpeg", webm: "video/webm", wmv: "video/x-ms-wmv",
};

/** Endings a sound's file has too, where a link or a file with no type is taken as the sound. */
const SOUND_TOO: ReadonlySet<string> = new Set(["ogg"]);

/** A name's or path's ending, lower-cased and without its dot; "" where it has none. */
function fileEnding(path: string) {
  const match = /\.([^./\\]+)$/u.exec(path.trim());
  return match ? match[1].toLowerCase() : "";
}

/** Whether a path or name ends as a video file's does (".ogg" too). */
export function endsAsVideoFile(path: string) {
  return Object.hasOwn(VIDEO_FILE_TYPES, fileEnding(path));
}

/** Whether a path or name ends only as a video file's does: not ".ogg", which a sound's has too. */
export function endsOnlyAsVideoFile(path: string) {
  const ending = fileEnding(path);
  return Object.hasOwn(VIDEO_FILE_TYPES, ending) && !SOUND_TOO.has(ending);
}

/**
 * A file's type as Leafen takes it: the browser's, lower-cased without its
 * parameters, or, where the browser names none, a video's by its name's
 * ending (endsOnlyAsVideoFile) — "" when neither says.
 */
export function fileTypeByNameToo(file: { name: string; type: string }) {
  const given = file.type.split(";", 1)[0]?.trim().toLowerCase() ?? "";
  if (given && given !== "application/octet-stream") return given;
  return endsOnlyAsVideoFile(file.name) ? VIDEO_FILE_TYPES[fileEnding(file.name)] : given;
}

/** The file as it is sent: one the browser names no type of carries its video type (fileTypeByNameToo). */
export function fileTypedByName(file: File) {
  const type = fileTypeByNameToo(file);
  return type && type !== file.type ? new File([file], file.name, { type, lastModified: file.lastModified }) : file;
}
