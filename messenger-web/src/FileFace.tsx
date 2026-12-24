// A file's face where one is picked or asked about: a picture itself, a canvas's or a
// list's mark, any other's by its kind.
import { GIVEN_KINDS, kindOf, markOf } from "./fileKinds";
import { GivenFace } from "./GivenFace";
import type { ShownFile } from "./MessageFiles";

export function FileFace({ file, size }: { file: Pick<ShownFile, "name" | "mimetype" | "url">; size?: number }) {
  const given = GIVEN_KINDS[file.mimetype];
  if (given) return <GivenFace kind={given} size={size} />;
  if (file.mimetype.startsWith("image/") && file.url) return <img className="m-file-mark" src={file.url} alt="" loading="lazy" />;
  return <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>;
}
