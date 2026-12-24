// The window of File › Share › Publish to the web: whether the file is on the
// web, its link and the code that embeds it, and the published content and
// settings — start or stop publishing, only the organization's people,
// published again as the file changes. The drive keeps it, as the Drive API
// keeps it on the file's head revision (published, publishAuto,
// publishedOutsideDomain, publishedLink). A server that can't show the link —
// put back from a backup without the key it is kept encrypted with — says so,
// and the window offers a new one: the one people have opens until then. A
// presentation's link says how it plays too (publishedDeck.ts): how long a
// slide stays, whether it starts as it opens and starts again after its last,
// and the embed's frame one of the sizes offered or the person's own. A
// workbook's says which of its sheets and as what (publishedBook.ts): the list
// picks what the link shows of it, and the settings which sheets are published
// at all, every one it shows or those ticked. What the page leaves out — hidden
// rows and columns, formulas, comments — the server gives to no one who reads
// it there (internal/drive/webcopy), which the window says; and it says how
// many of the pictures the file crops are published whole, as only PNG and JPEG
// pictures are cut to what shows. It makes no page of a Hangul file in the
// older form (.hwp), which the window says too, with the way to one: the file
// as .hwpx. A workbook's link may ask for it as an OpenDocument spreadsheet,
// made in the reader's browser of the published copy as the other files are
// (publishedBook.ts).
import { useEffect, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { copyText } from "@leafen/shared-web/copyText";
import { readsFromRight } from "@leafen/shared-web/readingSides";
import { t, type MessageKey } from "./i18n";
import { refusalOf, saidOf } from "./refusals";
import { askingFor, outputs, sheetsOf, type Output } from "./publishedBook";
import { PublishedSheets } from "./PublishedSheets";
import { usualDelay } from "./publishedDeck";
import { fileHeld } from "./heldBack";
import { fileKeptShut } from "./shutFiles";
import type { LeafenOrganization } from "./aboutWire.generated";
import type { FileCapabilities } from "./filesWire.generated";
import type { Revision, RevisionChange } from "./revisionsWire.generated";
import type { HomeKind } from "./kinds";

/** What the window reads of the file's version (contracts/drive-revisions-wire.json); it changes it as revisions.update asks (RevisionChange). */
type Published = Partial<Pick<Revision, "published" | "publishAuto" | "publishedOutsideDomain" | "publishedLink" | "leafenPublishedSheets" | "leafenPublishedBlanks"
  | "leafenPublishedUncropped" | "leafenPublishedLinkLost">>;

const MADE = "leafenPublishedBlanks,leafenPublishedUncropped";
const FIELDS = `published,publishAuto,publishedOutsideDomain,publishedLink,leafenPublishedSheets,${MADE},leafenPublishedLinkLost`;

const GUIDE = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#publish-to-the-web";

// The window says "document" of every kind, a spreadsheet and a presentation too.
const delays: [number, MessageKey][] = [[1, "publish.everySecond"], [2, "publish.every"], [3, "publish.everyUsual"], [5, "publish.every"], [10, "publish.every"], [15, "publish.every"],
  [30, "publish.every"], [60, "publish.everyMinute"]];
/** The sizes a deck's embed is offered in, its player's bar with them. */
const sizes: Record<"small" | "medium" | "large", [number, number]> = { small: [480, 299], medium: [960, 569], large: [1440, 839] };

export function PublishWindow({ fileId, name, mimeType, kind, onClose }: {
  fileId: string; name: string; mimeType?: string; kind: HomeKind | null; onClose: () => void;
}) {
  const at = `/drive/v3/files/${encodeURIComponent(fileId)}/revisions/head`;
  const [state, setState] = useState<Published | null>(null);
  const [failed, setFailed] = useState("");
  const [tab, setTab] = useState<"link" | "embed">("link");
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState(false);
  const [auto, setAuto] = useState(true);
  const [inside, setInside] = useState(false);
  // Where the organization's settings keep publishing to its people, the window keeps it so.
  const [outside, setOutside] = useState(true);
  // The organization it is kept to, by its name.
  const [organization, setOrganization] = useState("");
  const [busy, setBusy] = useState(false);
  // A Hangul file in the older form has no page on the web: the window says so, and how to have one.
  // Nor has any a password keeps shut: whoever has the link hasn't the password. One its maker keeps from being changed is made into no other form.
  const shut = fileKeptShut();
  const held = fileHeld() !== null;
  const unshown = shut || (kind === "hwp" && (mimeType ? mimeType !== "application/hwp+zip" : !/\.hwpx$/iu.test(name)));
  // How a presentation plays from its link.
  const deck = kind === "presentation";
  const [seconds, setSeconds] = useState(usualDelay / 1000);
  const [starts, setStarts] = useState(false);
  const [loops, setLoops] = useState(false);
  const [size, setSize] = useState<keyof typeof sizes | "own">("medium");
  const [own, setOwn] = useState(sizes.medium);
  // What of a workbook its link shows, and as what: its sheets by the file the drive has, which is what is published.
  const book = kind === "spreadsheets";
  const [sheets, setSheets] = useState<string[]>([]);
  const [sheet, setSheet] = useState<string | null>(null);
  const [output, setOutput] = useState<Output>("html");
  // The sheets published, by name, where not every one the workbook shows is.
  const [whole, setWhole] = useState(true);
  const [picked, setPicked] = useState<string[]>([]);
  const shownSheets = whole ? sheets : picked;
  useEffect(() => {
    if (!book) return;
    let live = true;
    void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?alt=media`)
      .then(async (answer) => (answer.ok ? sheetsOf(new Uint8Array(await answer.arrayBuffer())) : []))
      .then((names) => live && setSheets(names), () => undefined);
    return () => {
      live = false;
    };
  }, [book, fileId]);
  useEffect(() => {
    let live = true;
    void fetchSignedIn("/drive/v3/about?fields=leafenOrganization(name)")
      .then((answer) => (answer.ok ? (answer.json() as Promise<{ leafenOrganization?: Pick<LeafenOrganization, "name"> }>) : null))
      .then((about) => live && setOrganization(about?.leafenOrganization?.name ?? ""))
      .catch(() => undefined);
    void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?fields=capabilities(leafenCanPublishOutside)`)
      .then((answer) => (answer.ok ? (answer.json() as Promise<{ capabilities?: Partial<Pick<FileCapabilities, "leafenCanPublishOutside">> }>) : null))
      // The drive leaves out a capability the person hasn't (omitzero).
      .then((file) => live && file && !file.capabilities?.leafenCanPublishOutside && setOutside(false))
      .catch(() => undefined);
    fetchSignedIn(`${at}?fields=${FIELDS}`).then(async (answer) => {
      if (!answer.ok) throw await refusalOf(answer);
      const now = (await answer.json()) as Published;
      if (!live) return;
      setState(now);
      if (now.published) (setAuto(now.publishAuto !== false), setInside(now.publishedOutsideDomain === false), setPicked(now.leafenPublishedSheets ?? []), setWhole(!now.leafenPublishedSheets?.length));
    }).catch((error: unknown) => live && setFailed(saidOf(error)));
    return () => {
      live = false;
    };
  }, [at, fileId]);
  const change = (wanted: RevisionChange) => {
    setBusy(true);
    void fetchSignedIn(`${at}?fields=${FIELDS}`, {
      method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify(wanted),
    }).then(async (answer) => {
      if (!answer.ok) throw await refusalOf(answer);
      setState((await answer.json()) as Published);
      setFailed("");
    }).catch((error: unknown) => setFailed(saidOf(error))).finally(() => (setBusy(false), setAsking(false)));
  };
  const published = Boolean(state?.published);
  // A page is made as it is published, for its publisher to hear of what it can't show.
  const token = published && !unshown ? /\/p\/([^/?]+)/u.exec(state?.publishedLink ?? "")?.[1] : undefined;
  const sheetsNow = JSON.stringify(state?.leafenPublishedSheets ?? []);
  useEffect(() => {
    if (!token) return;
    let live = true;
    void fetchSignedIn(`/drive/published/${token}/content`, { method: "HEAD" })
      .then(() => fetchSignedIn(`${at}?fields=${MADE}`))
      .then(async (answer) => (answer.ok ? ((await answer.json()) as Published) : {}))
      .then(({ leafenPublishedBlanks = 0, leafenPublishedUncropped = 0 }) => live && setState((was) => was && { ...was, leafenPublishedBlanks, leafenPublishedUncropped }),
        () => undefined);
    return () => {
      live = false;
    };
  }, [token, sheetsNow, at]);
  // Kept to the organization's people: as published, or as it will be.
  const restricted = published ? state?.publishedOutsideDomain === false : inside || !outside;
  const publish = () => change({ published: true, publishAuto: auto, publishedOutsideDomain: !restricted, ...(book ? { leafenPublishedSheets: whole ? [] : picked } : {}) });
  // Every sheet, or some: with none ticked yet nothing is asked of the drive, and what is published stays so.
  const pick = (every: boolean, names: string[]) => {
    setWhole(every);
    setPicked(names);
    if (sheet !== null && !every && !names.includes(sheet)) setSheet(null);
    if (published && (every || names.length)) change({ leafenPublishedSheets: every ? [] : names });
  };
  const link = state?.publishedLink ?? "";
  const withAsked = (asked: Record<string, string>) => {
    const words = new URLSearchParams(asked).toString();
    return words ? `${link}${link.includes("?") ? "&" : "?"}${words}` : link;
  };
  const plays: Record<string, string> = deck ? { start: String(starts), loop: String(loops), delayms: String(seconds * 1000) }
    : book ? askingFor({ sheet, output: tab === "link" ? output : "html" }) : {};
  const [width, height] = size === "own" ? own : sizes[size];
  const shown = tab === "link" ? withAsked(plays)
    : `<iframe src="${withAsked({ ...plays, embedded: "true" })}"${deck ? ` frameborder="0" width="${width}" height="${height}" allowfullscreen="true"` : ""}></iframe>`;
  return (
    <div className="scrim">
      <div className="dialog publish" role="dialog" aria-modal="true" aria-labelledby="publish-title" onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        <h2 id="publish-title">{t("publish.title")}</h2>
        <p>{t(book ? (published ? "publish.isSheet" : "publish.notSheet") : deck ? (published ? "publish.isDeck" : "publish.notDeck") : published ? "publish.isDocument" : "publish.notDocument")}</p>
        <p className="publish-what">
          {t("publish.what")} <a href={GUIDE} target="_blank" rel="noreferrer noopener">{t("published.learnMore")}</a>
        </p>
        {unshown && <p className="publish-note publish-unshown" role="note">{t(shut ? "publish.shut" : held ? "publish.held" : "publish.hwpUnshown")}</p>}
        <div className="publish-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={tab === "link"} onClick={() => setTab("link")}>{t("publish.link")}</button>
          <button type="button" role="tab" aria-selected={tab === "embed"} onClick={() => setTab("embed")}>{t("publish.embed")}</button>
        </div>
        {deck && (
          <div className="publish-plays">
            <div className="publish-picks">
              {tab === "embed" && (
                <label><span>{t("publish.size")}</span>
                  <select value={size} onChange={(event) => setSize(event.target.value as typeof size)}>
                    {(Object.keys(sizes) as (keyof typeof sizes)[]).map((one) => <option key={one} value={one}>{t(`publish.size.${one}`, { width: String(sizes[one][0]), height: String(sizes[one][1]) })}</option>)}
                    <option value="own">{t("publish.size.own")}</option>
                  </select>
                </label>
              )}
              <label><span>{t("publish.advance")}</span>
                <select value={seconds} onChange={(event) => setSeconds(Number(event.target.value))}>
                  {delays.map(([each, label]) => <option key={each} value={each}>{t(label, { seconds: each, count: each })}</option>)}
                </select>
              </label>
            </div>
            {tab === "embed" && size === "own" && (
              <div className="publish-own">
                {([["publish.width", 0], ["publish.height", 1]] as const).map(([label, side]) => (
                  <label key={label}><span>{t(label)}</span>
                    <input type="number" min={100} max={4000} value={own[side]} onChange={(event) => setOwn(side ? [own[0], Number(event.target.value)] : [Number(event.target.value), own[1]])} />
                  </label>
                ))}
              </div>
            )}
            <label className="check-line"><input type="checkbox" checked={starts} onChange={(event) => setStarts(event.target.checked)} />{t("publish.starts")}</label>
            <label className="check-line"><input type="checkbox" checked={loops} onChange={(event) => setLoops(event.target.checked)} />{t("publish.loops")}</label>
          </div>
        )}
        {book && (
          <div className="publish-plays">
            <div className="publish-picks">
              <label>
                <select aria-label={t("publish.range")} value={sheet === null ? "" : `s${sheet}`} onChange={(event) => setSheet(event.target.value ? event.target.value.slice(1) : null)}>
                  <option value="">{t("publish.whole")}</option>
                  {shownSheets.map((name) => <option key={name} value={`s${name}`}>{name}</option>)}
                </select>
              </label>
              {tab === "link" && (
                <label>
                  <select aria-label={t("publish.format")} value={output} onChange={(event) => setOutput(event.target.value as Output)}>
                    {outputs.map((one) => <option key={one} value={one}>{t(`publish.format.${one}`)}</option>)}
                  </select>
                </label>
              )}
            </div>
            <p className="publish-note" role="note">{t("publish.hiddenStays")}</p>
            {Boolean(state?.leafenPublishedBlanks) && <p className="publish-note" role="status">{t("publish.blanks", { count: state?.leafenPublishedBlanks ?? 0 })}</p>}
            {sheet !== null && shownSheets.length > 1 && <p className="publish-note" role="note">{t("publish.othersToo")}</p>}
            <p className="publish-note"><strong>{t("publish.note")}</strong> {t("publish.chartsShow")} <a href={GUIDE} target="_blank" rel="noreferrer noopener">{t("published.learnMore")}</a></p>
          </div>
        )}
        {published && state?.leafenPublishedLinkLost ? (
          <div className="publish-lost">
            <p>{t("publish.lost")}</p>
            <button type="button" className="pill" disabled={busy} onClick={() => change({ published: true, leafenNewPublishedLink: true })}>{t("publish.newLink")}</button>
          </div>
        ) : published ? (
          <div className="publish-shown">
            <input readOnly value={shown} aria-label={t(tab === "link" ? "publish.link" : "publish.embed")} onFocus={(event) => event.target.select()} />
            <button type="button" className="pill" onClick={() => void copyText(shown)}>{t("publish.copy")}</button>
          </div>
        ) : asking ? (
          <div className="publish-ask">
            <p>{t("publish.sure")}</p>
            <div className="dialog-buttons">
              <button type="button" className="pill" onClick={() => setAsking(false)}>{t("home.cancel")}</button>
              <button type="button" className="pill primary" autoFocus disabled={busy} onClick={publish}>{t("publish.go")}</button>
            </div>
          </div>
        ) : (
          <button type="button" className="pill primary publish-go" disabled={!state || busy || !whole && !picked.length} onClick={() => setAsking(true)}>{t("publish.go")}</button>
        )}
        {published && Boolean(state?.leafenPublishedUncropped) && (
          <p className="publish-note publish-uncropped" role="status">
            {t("publish.uncropped", { count: state?.leafenPublishedUncropped ?? 0 })} <a href={GUIDE} target="_blank" rel="noreferrer noopener">{t("published.learnMore")}</a>
          </p>
        )}
        <button type="button" className="publish-more" aria-expanded={open} onClick={() => setOpen(!open)}>
          <span aria-hidden>{open ? "▾" : readsFromRight() ? "◂" : "▸"}</span> {t("publish.settings")}
        </button>
        {open && (
          <div className="publish-settings">
            {book && <PublishedSheets sheets={sheets} whole={whole} picked={picked} busy={busy} onPick={pick} />}
            {!whole && !picked.length && <p className="publish-note" role="note">{t("publish.pickSheets")}</p>}
            <button type="button" className="pill publish-start" disabled={!state || busy || !whole && !picked.length}
              onClick={() => (published ? change({ published: false }) : setAsking(true))}>
              {t(published ? "publish.stop" : "publish.start")}
            </button>
            <label className="check-line">
              <input type="checkbox" checked={restricted} disabled={published || !outside} onChange={(event) => setInside(event.target.checked)} />
              {t("publish.onlyInside")}
            </label>
            {!outside && <p className="publish-inside-only">{t("publish.insideOnly")}</p>}
            <select className="publish-organization" aria-label={t("publish.onlyInside")} value="organization" disabled={published}
              onChange={() => undefined}>
              <option value="organization">{organization || t("publish.organization")}</option>
            </select>
            {/* A presentation's has none: it follows its file. One published before without is let turn it on. */}
            {(!deck || !auto) && <label className="check-line">
              <input type="checkbox" checked={auto} onChange={(event) => (setAuto(event.target.checked), published && change({ published: true, publishAuto: event.target.checked }))} />
              {t("publish.auto")}
            </label>}
          </div>
        )}
        {failed && <p className="field-note" role="alert">{failed}</p>}
        <div className="dialog-buttons">
          <button type="button" className="publish-close" onClick={onClose}>{t("comments.close")}</button>
        </div>
      </div>
    </div>
  );
}
