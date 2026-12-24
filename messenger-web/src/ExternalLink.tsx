// A file's link for anyone: the file's ⋮ "외부 링크 생성..." makes it at once
// and shows it in a window — "이 파일로 연결되는 공개 링크", the link, 철회 and
// 완료 —, and once made the same item reads "외부 링크 보기..." and shows it
// again. 철회, the uploader's alone, asks first ("공개 파일 링크 철회") and
// takes it away; made again, it is a new link. The server keeps who may
// (files.sharedPublicURL): one it refuses says why.
import { useEffect, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { Confirm, Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import type { FileObject } from "./filesWire.generated";
import * as I from "./icons";
import type { Word, Words } from "./words";

// Why a link wasn't made, in this window's own words.
const REFUSED: Record<string, Word> = {
  no_permission: "publicLinkNotYours",
  not_allowed: "publicLinkOff",
  public_file_type_not_allowed: "publicLinkKind",
};

/** A file's link for anyone as its object says it, "" for none. */
export function publicLinkOf(raw: Pick<FileObject, "public_url_shared" | "permalink_public">): string {
  return raw.public_url_shared === true && typeof raw.permalink_public === "string" ? raw.permalink_public : "";
}

export function ExternalLink(props: {
  t: Words;
  file: { id: string; user: string; link: string };
  me: string;
  onLink: (link: string) => void;
  onClose: () => void;
}) {
  const { t, file } = props;
  const [link, setLink] = useState(file.link);
  const [why, setWhy] = useState("");
  const [revoking, setRevoking] = useState(false);
  useEffect(() => {
    if (file.link) return;
    let alive = true;
    void callMethod("files.sharedPublicURL", { file: file.id }).then((answer) => {
      if (!alive) return;
      const made = answer.ok ? publicLinkOf(answer.file ?? {}) : "";
      if (!answer.ok || !made) return setWhy(answer.ok ? "network" : answer.error);
      setLink(made);
      props.onLink(made);
    });
    return () => {
      alive = false;
    };
  }, [file.id]);
  if (revoking) {
    return (
      <Confirm
        t={t}
        title={t("revokePublicLinkTitle")}
        help={t("revokePublicLinkHelp")}
        yes={t("revokePublicLinkYes")}
        danger
        onClose={props.onClose}
        onYes={() =>
          void act("files.revokePublicURL", { file: file.id }).then((went) => {
            if (went) props.onLink("");
            props.onClose();
          })
        }
      >
        <p>{t("revokePublicLinkAsk")}</p>
      </Confirm>
    );
  }
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-public-link" role="dialog" aria-label={t("publicLinkTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("publicLinkTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {why ? (
          <p className="m-field-error" role="alert">{REFUSED[why] ? t(REFUSED[why]) : whyWords(t, why)}</p>
        ) : link ? (
          <p>
            <a href={link} target="_blank" rel="noreferrer">{link}</a>
          </p>
        ) : (
          <p aria-busy="true" />
        )}
        <div className="m-modal-buttons">
          {link && file.user === props.me && (
            <button type="button" className="m-plain" onClick={() => setRevoking(true)}>{t("revokePublicLink")}</button>
          )}
          <button type="button" className="m-green" onClick={props.onClose}>{t("doneWord")}</button>
        </div>
      </div>
    </Over>
  );
}
