// A file's tools on hover, as Slack's wherever a file stands — in a message
// and in a conversation's "파일 및 링크": 다운로드 and ⋮ — 원시 파일 보기 ↗,
// 외부 링크 생성... (or 보기..., once made — ExternalLink.tsx) where the
// workspace lets files be shared publicly, and, the uploader's own, 파일 삭제
// (asked first). The windows stand apart from the tools, which show only
// while the file is under the pointer.
import { useState, type ReactNode } from "react";

import { act } from "./act";
import { Confirm } from "./Confirm";
import { ExternalLink } from "./ExternalLink";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { usePublicFiles } from "./quick";
import type { Words } from "./words";

export function useFileTools(t: Words, me: string): { tools: (file: ShownFile) => ReactNode; windows: ReactNode } {
  const [menu, setMenu] = useState("");
  const [deleting, setDeleting] = useState<ShownFile | null>(null);
  // A file whose link for anyone is shown, and the links made or taken away
  // here since the files were read.
  const [linking, setLinking] = useState<ShownFile | null>(null);
  const [links, setLinks] = useState<Record<string, string>>({});
  const linkOf = (file: ShownFile) => links[file.id] ?? file.link;
  const publicFiles = usePublicFiles();
  const tools = (file: ShownFile) => (
    <span className="m-file-tools">
      <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>
      <span className="m-menu-holder">
        <button
          type="button"
          className="m-icon-button"
          aria-label={t("moreActions")}
          title={t("moreActions")}
          aria-expanded={menu === file.id}
          onClick={() => setMenu(menu === file.id ? "" : file.id)}
        >
          <I.Kebab size={16} />
        </button>
        {menu === file.id && (
          <>
            <div className="m-menu-catch" role="presentation" onClick={() => setMenu("")} />
            <div className="m-menu m-file-menu" role="menu">
              <button type="button" role="menuitem" onClick={() => (setMenu(""), window.open(file.url, "_blank", "noreferrer"))}>
                <span>{t("viewRawFile")}</span>
              </button>
              {(publicFiles || linkOf(file)) && me && file.url && (
                <button type="button" role="menuitem" onClick={() => (setMenu(""), setLinking(file))}>
                  <span>{t(linkOf(file) ? "viewExternalLink" : "createExternalLink")}</span>
                </button>
              )}
              {file.user === me && (
                <>
                  <div className="m-menu-line" role="separator" />
                  <button type="button" role="menuitem" className="m-menu-danger" onClick={() => (setMenu(""), setDeleting(file))}>
                    <span>{t(file.clip ? "deleteClip" : "deleteFile")}</span>
                  </button>
                </>
              )}
            </div>
          </>
        )}
      </span>
    </span>
  );
  const windows = (
    <>
      {deleting && (
        <Confirm
          t={t}
          title={t(deleting.clip ? "deleteClipConfirm" : "deleteFileConfirm")}
          help={t("deleteFileHelp")}
          yes={t("delete")}
          danger
          onClose={() => setDeleting(null)}
          onYes={() => {
            const file = deleting;
            setDeleting(null);
            void act("files.delete", { file: file.id });
          }}
        />
      )}
      {linking && (
        <ExternalLink
          t={t}
          me={me}
          file={{ id: linking.id, user: linking.user, link: linkOf(linking) }}
          onLink={(link) => setLinks((now) => ({ ...now, [linking.id]: link }))}
          onClose={() => setLinking(null)}
        />
      )}
    </>
  );
  return { tools, windows };
}
