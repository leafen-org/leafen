import type { BringInPart, Contents } from "@/bringInWire.generated";
import { formatFileSize } from "@/components/database/files";
import { ChatBubblesIcon, FileText, FolderIcon, GridIcon, PagesStackIcon, ShieldCheckIcon, SlidersIcon } from "@/icons/leafen";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { tellsApart } from "../../../../shared-web/src/takeLinkTells";
import { mayTakePart, partTitle, riskyFilesOf, type BringInPartRead } from "./bringInModel";
import { SaidLine } from "./SaidLine";
import styles from "./BringIn.module.css";

/** What each kind is called, and its mark. */
export const KINDS: Readonly<Record<string, { name: string; mark: ReactNode }>> = {
  "pages.page": { name: "page", mark: <FileText size="regular" /> },
  "pages.workspace": { name: "workspace", mark: <PagesStackIcon size="regular" /> },
  "messenger.channel": { name: "channel", mark: <ChatBubblesIcon size="regular" /> },
  "drive.files": { name: "files", mark: <FolderIcon size="regular" /> },
  "apps.app": { name: "app", mark: <GridIcon size="regular" /> },
  "apps.setup": { name: "setup", mark: <SlidersIcon size="regular" /> },
};
/** The count a kind has of itself, one of which its name says already. */
const ITSELF: Readonly<Record<string, string>> = { channel: "channels", app: "apps", setup: "setups" };
/** The kinds whose counts begin with what they are. */
const COUNTS_ITSELF = new Set(["page", "files"]);
export const NEW_KIND = { name: "other", mark: <GridIcon size="regular" /> };
/** The counts this screen has words for. */
export const COUNTED: ReadonlySet<string> = new Set(["pages", "databases", "rows", "files", "folders", "canvases", "lists", "items", "links", "workflows", "tabs", "channels", "documents", "sheets", "slides", "templates", "automations", "teamspaces", "apps", "setups"]);

/** How many of what a part holds, as its service or its file counts them. */
export function useHoldsWords() {
  const { t } = useTranslation("bringIn");
  return (holds: Contents, itself?: string) => listed((holds.counts ?? []).filter(({ of, n }) => n > 0 && !tellsApart.has(of) && !(n === 1 && of === itself))
    .map(({ of, n }) => t(`counts.${COUNTED.has(of) ? of : "other"}`, { count: n })));
}

/** That Leafen reviewed a part, by its own count of the bytes that came. Pressed, it says what that means, which is no promise of safety. */
export function ReviewedMark({ part }: { part: BringInPart }) {
  const { t } = useTranslation("bringIn");
  const [told, setTold] = useState(false);
  const { reviewed } = part;
  if (!reviewed || reviewed.revoked) return null;
  return (
    <>
      <button type="button" className={styles.reviewed} aria-expanded={told} onClick={() => setTold((now) => !now)} data-bring-in-reviewed="">
        <ShieldCheckIcon size="small" aria-hidden="true" />{t("reviewed.mark")}
        <small {...ownWords()}>{t("reviewed.by", { maker: reviewed.maker, version: reviewed.version })}</small>
      </button>
      {told ? <p className={styles.note} data-bring-in-reviewed-about="">{t("reviewed.about")}</p> : null}
    </>
  );
}

/**
 * One thing in what was shared: what it is and holds, chosen or not where
 * there are several, the files in it that could run on someone's computer —
 * left out unless each is chosen — and what stands under it (`children`):
 * where it goes, what it waits for.
 */
export function BringInPartRow({ part, alone, chosen, taken, onChoose, onTake, children }: {
  part: BringInPartRead;
  /** The only one: nothing to choose. */
  alone: boolean;
  chosen: boolean;
  /** The risky files chosen to come too, by their IDs. */
  taken: ReadonlySet<string>;
  onChoose(chosen: boolean): void;
  onTake(taken: ReadonlySet<string>): void;
  children?: ReactNode;
}) {
  const { t } = useTranslation("bringIn");
  const holdsWords = useHoldsWords();
  const [risksShown, setRisksShown] = useState(false);
  const risky = riskyFilesOf(part.holds);
  const may = mayTakePart(part);
  const { name, mark } = KINDS[part.kind] ?? NEW_KIND;
  const kind = t(`kinds.${name}`), holds = holdsWords(part.holds, ITSELF[name]);
  const about = (
    <>
      <span className={styles.partMark} aria-hidden="true">{mark}</span>
      <span className={styles.partWords}>
        <strong {...ownWords()}>{partTitle(part)}</strong>
        <small>{[COUNTS_ITSELF.has(name) && holds ? "" : kind, holds].filter(Boolean).join(" · ")}
          {may && !part.reviewed ? <> · <span data-bring-in-unreviewed="">{t("reviewed.unmarked")}</span></> : null}</small>
      </span>
    </>
  );
  return (
    <li className={styles.part} data-off={may ? undefined : ""} data-bring-in-part={part.n}>
      {alone ? <div className={styles.partLine}>{about}</div> : (
        <label className={styles.partLine}>
          <input type="checkbox" checked={chosen && may} disabled={!may} onChange={(event) => onChoose(event.target.checked)} />
          {about}
        </label>
      )}
      <div className={styles.partBody} data-under-box={alone ? undefined : ""}>
        <ReviewedMark part={part} />
        {part.state === "unknown" && part.failure ? <p className={styles.warn} data-bring-in-unknown=""><SaidLine said={part.failure} /></p> : null}
        {chosen && may && risky.length ? (
          <div className={styles.risky} data-bring-in-risky={risky.length}>
            <p>{t(taken.size ? "ask.riskyTaken" : "ask.risky", { count: taken.size || risky.length })}{" "}
              <button type="button" className={styles.inline} aria-expanded={risksShown} onClick={() => setRisksShown((shown) => !shown)} data-bring-in-risky-show="">
                {t(risksShown ? "ask.riskyHide" : "ask.riskyChoose")}</button></p>
            {risksShown ? <ul>{risky.map((file) => (
              <li key={file.id}><label>
                <input type="checkbox" checked={taken.has(file.id)} data-bring-in-risky-file={file.id}
                  onChange={(event) => { const next = new Set(taken); if (event.target.checked) next.add(file.id); else next.delete(file.id); onTake(next); }} />
                <span {...ownWords()}>{file.name}</span><small>{t(`risk.${file.why}`)} · {formatFileSize(file.bytes)}</small>
              </label></li>
            ))}</ul> : null}
          </div>
        ) : null}
        {chosen && may ? children : null}
      </div>
    </li>
  );
}
