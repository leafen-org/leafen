// File › Share › Publish to the web, as the original's window: whether the
// file is on the web, its link and the code that embeds it, and the published
// content and settings — start or stop publishing, only the organization's
// people, published again as the file changes. The drive keeps it, as Google's
// Drive API keeps it on the file's head revision (published, publishAuto,
// publishedOutsideDomain, publishedLink).
import { useEffect, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { copyText } from "@leafen/shared-web/copyText";
import { t } from "./i18n";
import { refusalOf, saidOf } from "./refusals";

type Published = { published?: boolean; publishAuto?: boolean; publishedOutsideDomain?: boolean; publishedLink?: string };

const GUIDE = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#publish-to-the-web";

// The window says "document" of every kind, a spreadsheet and a presentation too, as the original's does.
export function PublishWindow({ fileId, onClose }: { fileId: string; onClose: () => void }) {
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
  // The organization it is kept to, by its name, as the original's list names it.
  const [organization, setOrganization] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let live = true;
    void fetchSignedIn("/drive/v3/about?fields=leafenOrganization(name)")
      .then((answer) => (answer.ok ? (answer.json() as Promise<{ leafenOrganization?: { name?: string } }>) : null))
      .then((about) => live && setOrganization(about?.leafenOrganization?.name ?? ""))
      .catch(() => undefined);
    void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?fields=capabilities(leafenCanPublishOutside)`)
      .then((answer) => (answer.ok ? (answer.json() as Promise<{ capabilities?: { leafenCanPublishOutside?: boolean } }>) : null))
      // The drive leaves out a capability the person hasn't (omitzero).
      .then((file) => live && file && !file.capabilities?.leafenCanPublishOutside && setOutside(false))
      .catch(() => undefined);
    fetchSignedIn(`${at}?fields=published,publishAuto,publishedOutsideDomain,publishedLink`).then(async (answer) => {
      if (!answer.ok) throw await refusalOf(answer);
      const now = (await answer.json()) as Published;
      if (!live) return;
      setState(now);
      if (now.published) (setAuto(now.publishAuto !== false), setInside(now.publishedOutsideDomain === false));
    }).catch((error: unknown) => live && setFailed(saidOf(error)));
    return () => {
      live = false;
    };
  }, [at, fileId]);
  const change = (wanted: Published) => {
    setBusy(true);
    void fetchSignedIn(`${at}?fields=published,publishAuto,publishedOutsideDomain,publishedLink`, {
      method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify(wanted),
    }).then(async (answer) => {
      if (!answer.ok) throw await refusalOf(answer);
      setState((await answer.json()) as Published);
      setFailed("");
    }).catch((error: unknown) => setFailed(saidOf(error))).finally(() => (setBusy(false), setAsking(false)));
  };
  const published = Boolean(state?.published);
  // Kept to the organization's people: as published, or as it will be.
  const restricted = published ? state?.publishedOutsideDomain === false : inside || !outside;
  const publish = () => change({ published: true, publishAuto: auto, publishedOutsideDomain: !restricted });
  const link = state?.publishedLink ?? "";
  const shown = tab === "link" ? link : `<iframe src="${link}${link.includes("?") ? "&" : "?"}embedded=true"></iframe>`;
  return (
    <div className="scrim">
      <div className="dialog publish" role="dialog" aria-modal="true" aria-labelledby="publish-title" onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        <h2 id="publish-title">{t("publish.title")}</h2>
        <p>{t(published ? "publish.isDocument" : "publish.notDocument")}</p>
        <p className="publish-what">
          {t("publish.what")} <a href={GUIDE} target="_blank" rel="noreferrer noopener">{t("published.learnMore")}</a>
        </p>
        <div className="publish-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={tab === "link"} onClick={() => setTab("link")}>{t("publish.link")}</button>
          <button type="button" role="tab" aria-selected={tab === "embed"} onClick={() => setTab("embed")}>{t("publish.embed")}</button>
        </div>
        {published ? (
          <div className="publish-shown">
            <input readOnly value={shown} aria-label={t(tab === "link" ? "publish.link" : "publish.embed")} onFocus={(event) => event.target.select()} />
            <button type="button" className="pill" onClick={() => void copyText(shown)}>{t("publish.copy")}</button>
          </div>
        ) : asking ? (
          <div className="publish-ask">
            <p>{t("publish.sure")}</p>
            <div className="dialog-buttons">
              <button type="button" className="pill" onClick={() => setAsking(false)}>{t("home.cancel")}</button>
              <button type="button" className="pill primary" autoFocus disabled={busy} onClick={publish}>{t("ask.done")}</button>
            </div>
          </div>
        ) : (
          <button type="button" className="pill primary publish-go" disabled={!state || busy} onClick={() => setAsking(true)}>{t("publish.go")}</button>
        )}
        <button type="button" className="publish-more" aria-expanded={open} onClick={() => setOpen(!open)}>
          <span aria-hidden>{open ? "▾" : "▸"}</span> {t("publish.settings")}
        </button>
        {open && (
          <div className="publish-settings">
            <button type="button" className="pill publish-start" disabled={!state || busy}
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
            <label className="check-line">
              <input type="checkbox" checked={auto} onChange={(event) => (setAuto(event.target.checked), published && change({ published: true, publishAuto: event.target.checked }))} />
              {t("publish.auto")}
            </label>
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
