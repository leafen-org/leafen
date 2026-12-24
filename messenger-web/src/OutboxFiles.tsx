// The files a draft or a scheduled message goes with, under its words on the
// page of drafts and sent: a small square each, a picture itself, a canvas or a
// list by its mark, any other by its kind.
import { kindOf, markOf } from "./fileKinds";
import { GivenFace } from "./GivenFace";
import { pictureHere } from "./useAttachments";
import type { WaitingFile } from "./waitingFiles";

export function OutboxFiles({ files }: { files: WaitingFile[] }) {
  if (files.length === 0) return null;
  return (
    <span className="m-outbox-files">
      {files.map((one) => {
        const name = one.title || one.name, picture = one.mimetype?.startsWith("image/") ? one.url : pictureHere(one.id);
        return (
          <span key={one.id} role="img" aria-label={name} title={name}>
            {one.given ? <GivenFace kind={one.given} /> : picture ? <img className="m-file-mark" src={picture} alt="" /> : <span className="m-file-mark" data-kind={kindOf(one)}>{markOf(one.name)}</span>}
          </span>
        );
      })}
    </span>
  );
}
