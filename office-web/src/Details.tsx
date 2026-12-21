// What the drive knows of the file, as the original's editors say it: where
// it is, whose it is, who changed it last and when — today by the time alone —,
// and when it was made, in the original's small round window titled by its kind.
import { useEffect, useState } from "react";
import { CloseIcon, FolderIcon } from "@leafen/shared-web/icons";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { shownFileName } from "@leafen/shared-web/fileNames";
import { answer } from "./api";
import "./details.css";
import { t, type MessageKey } from "./i18n";
import type { HomeKind } from "./kinds";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import type { FileResource } from "./filesWire.generated";

type Person = { displayName?: string; emailAddress?: string };
type Facts = { parents?: string[]; driveId?: string; owners?: Person[]; modifiedTime: string; createdTime: string; lastModifyingUser?: Person };

const fields = "parents,driveId,owners(displayName,emailAddress),modifiedTime,createdTime,lastModifyingUser(displayName,emailAddress)";

const titles: Partial<Record<HomeKind, MessageKey>> = { spreadsheets: "details.titleSheet", presentation: "details.titleDeck" };

export function Details({ fileId, home, session, language, onClose }: { fileId: string; home: HomeKind | null; session: Session; language: string; onClose: () => void }) {
  const [facts, setFacts] = useState<Facts | null>(null);
  const [folder, setFolder] = useState<{ id: string; name: string } | null>(null);
  useEffect(() => {
    let live = true;
    const file = (id: string, wanted: string) => fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}?supportsAllDrives=true&fields=${wanted}`);
    (async () => {
      const known = await answer<Facts>(await file(fileId, fields));
      const parent = known.parents?.[0];
      // The folder of a file shared with someone who can't see it isn't told.
      const named = parent ? await file(parent, "id,name,parents") : null;
      if (!live) return;
      setFacts(known);
      if (!named?.ok) return;
      const { id, name, parents } = (await named.json()) as Pick<FileResource, "id" | "name" | "parents">;
      // The person's own top folder, which the drive's API calls by its English name.
      setFolder({ id, name: parents?.length || known.driveId ? shownFileName(name) : t("home.myDrive") });
    })().catch(() => live && onClose());
    return () => {
      live = false;
    };
  }, [fileId, onClose]);
  const day = (time: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium" }).format(new Date(time));
  // A change made today by its time, as the original's: "나의 오전 5:41".
  const when = (time: string) => (new Date(time).toDateString() === new Date().toDateString()
    ? new Intl.DateTimeFormat(language, { timeStyle: "short" }).format(new Date(time)) : day(time));
  const who = (person?: Person) => (person?.emailAddress === session.user.email ? t("home.ownerMe") : person?.displayName || person?.emailAddress || "—");
  return (
    <div className="scrim" onClick={onClose}>
      <div className="dialog details" role="dialog" aria-modal="true" aria-labelledby="details-title" onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && onClose()}>
        <div className="details-head">
          <h2 id="details-title">{t((home && titles[home]) || "details.title")}</h2>
          <button className="round" autoFocus aria-label={t("comments.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        {!facts ? <p className="muted">{t("app.loading")}</p> : (
          <dl>
            <dt>{t("details.place")}</dt>
            <dd>
              {folder ? (
                <button className="details-folder" onClick={() => openOwnPlace(`/drive/folders/${encodeURIComponent(folder.id)}`)}>
                  <FolderIcon size={16} />
                  {folder.name}
                </button>
              ) : "—"}
            </dd>
            <dt>{t("details.owner")}</dt>
            <dd>{facts.driveId ? t("details.drive") : who(facts.owners?.[0])}</dd>
            <dt>{t("details.changed")}</dt>
            <dd>{facts.lastModifyingUser ? t("details.by", { when: when(facts.modifiedTime), who: who(facts.lastModifyingUser) }) : when(facts.modifiedTime)}</dd>
            <dt>{t("details.made")}</dt>
            <dd>{day(facts.createdTime)}</dd>
          </dl>
        )}
      </div>
    </div>
  );
}
