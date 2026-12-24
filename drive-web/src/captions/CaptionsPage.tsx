// The page where a film's editors keep its caption tracks, opened in a tab of
// its own: the film on the left, playing with them; on the right its tracks,
// each its language, who added it and when, and a menu to change, download or
// delete it; and the way to add one from a file in the drive or on the
// computer. No captions are made by themselves: Leafen runs no AI of its own.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useEffect, useMemo, useState } from "react";
import { api, type CaptionTrack, type DriveFile } from "../api";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { endOf } from "@leafen/shared-web/readingSides";
import { AccountMenu } from "../shell/AccountMenu";
import { guideUrl } from "../shell/guide";
import { KeyboardBack } from "../shell/keyboardPlace";
import { language, t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu } from "../Menu";
import { MediaView } from "../preview/MediaView";
import { useDrive } from "../state";
import { CaptionPicker, type PickedCaption } from "./CaptionPicker";
import { languageName } from "./tracks";
import "../preview/styles";
import "./captions.css";

/** The languages a track may be in, as BCP 47 names them; listed by their names in the screens' language. */
const LANGUAGES = (
  "aa ab af ak am an ar as av ay az ba be bg bi bm bn bo br bs ca ce ch co cr cs cu cv cy da de de-AT de-CH dv dz ee el en eo es es-419 es-ES " +
  "et eu fa ff fi fil fj fo fr fy ga gd gl gn gu gv ha he hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks " +
  "ku kv kw ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny oc oj om or os pa pi pl ps pt-BR pt-PT qu " +
  "rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr sr-Latn ss st su sv sw ta te tg th ti tk tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh " +
  "yi yo za zh-Hans zh-Hant zu"
).split(" ");

/** A track being added, with its file picked, or changed, which keeps its file and may be turned off. */
type Draft = { track?: CaptionTrack; file?: PickedCaption; language: string; name: string; enabled: boolean };

/** What a track is called in its row and the question before deleting it: its language, then its title. */
const trackName = (track: CaptionTrack) => `${languageName(track.language)}${track.name ? ` - ${track.name}` : ""}`;

/** Korean's object particle after a word: 을 after a final consonant, 를 after a vowel. */
const objectParticle = (word: string) => {
  const last = [...word].reverse().find((letter) => letter >= "가" && letter <= "힣");
  return last && (last.charCodeAt(0) - 0xac00) % 28 ? "을" : "를";
};

export function CaptionsPage({ id, session }: { id: string; session: Session }) {
  const { fail, notify } = useDrive();
  const [film, setFilm] = useState<DriveFile | null>(null);
  const [tracks, setTracks] = useState<CaptionTrack[] | null>(null);
  const [stamp, setStamp] = useState(0);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [picking, setPicking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [menu, setMenu] = useState<{ track: CaptionTrack; end: number; y: number } | null>(null);
  const [asking, setAsking] = useState<CaptionTrack | null>(null);
  useEffect(() => void api.get(id).then(setFilm, fail), [id, fail]);
  // The film's own tracks may still be being read as it is opened: they are asked for again.
  useEffect(() => {
    let timer = 0;
    api.captions(id).then(({ captions, reading }) => (setTracks(captions), reading && (timer = window.setTimeout(() => setStamp((was) => was + 1), 1000))), fail);
    return () => window.clearTimeout(timer);
  }, [id, stamp, fail]);
  useEffect(() => {
    if (film) document.title = `${film.name} - ${t("captions.title")} - ${t("app.name")}`;
  }, [film]);
  const languages = useMemo(() => {
    const named = LANGUAGES.map((tag) => ({ tag, name: languageName(tag) })).filter(({ tag, name }) => name.toLowerCase() !== tag.toLowerCase());
    return named.sort((a, b) => a.name.localeCompare(b.name, language()));
  }, []);
  const ownLanguage = languages.find(({ tag }) => tag === language().split("-")[0])?.tag ?? "en";
  const dated = (when: string) => new Intl.DateTimeFormat(language(), { year: "numeric", month: "numeric", day: "numeric" }).format(new Date(when));
  const picked = (file: PickedCaption) => (setPicking(false), setDraft((was) => (was ? { ...was, file } : { file, language: ownLanguage, name: "", enabled: true })));
  const save = async () => {
    if (!draft || busy) return;
    const file = draft.file?.sourceFileId ? { sourceFileId: draft.file.sourceFileId } : draft.file ? { content: draft.file.content, fileName: draft.file.name } : {};
    setBusy(true);
    try {
      if (draft.track) await api.changeCaption(id, draft.track.id, { language: draft.language, name: draft.name, enabled: draft.enabled });
      else await api.addCaption(id, { language: draft.language, name: draft.name, ...file });
      notify(draft.track ? t("captions.changed") : t("captions.uploaded", { name: fileNameInLine(draft.file?.name ?? "") }));
      setDraft(null);
      setStamp((was) => was + 1);
    } catch (error) {
      fail(error);
    } finally {
      setBusy(false);
    }
  };
  const download = async (track: CaptionTrack) => {
    try {
      const file = await api.captionFile(id, track.id, false);
      const link = document.createElement("a");
      link.href = URL.createObjectURL(file);
      link.download = track.fileName || `${languageName(track.language)}.${track.format}`;
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    } catch (error) {
      fail(error);
    }
  };
  const remove = async (track: CaptionTrack) => {
    setAsking(null);
    try {
      await api.removeCaption(id, track.id);
      notify(t("captions.deleted"));
      setStamp((was) => was + 1);
    } catch (error) {
      fail(error);
    }
  };
  // A new track's form begins with its file; a track changed keeps its file and says whether it is on. The question
  // before deleting: its particle as the name ends, or both where a title follows.
  const question = !asking ? "" : t("captions.deleteAsk", { name: trackName(asking), particle: asking.name ? "을(를)" : objectParticle(languageName(asking.language)) });
  const form = draft && (
    <div className="captions-form">
      {!draft.track && (
        <label className="captions-field picked">
          <span>{t("captions.file")}</span>
          <span className="captions-file">
            <input readOnly value={draft.file?.name ?? ""} aria-label={t("captions.file")} />
            <button className="text-button" onClick={() => setPicking(true)}>{t("captions.change")}</button>
          </span>
        </label>
      )}
      <label className="captions-field">
        <span>{t("captions.language")}</span>
        <select value={draft.language} onChange={(event) => setDraft({ ...draft, language: event.target.value })}>
          {languages.map(({ tag, name }) => <option key={tag} value={tag}>{name}</option>)}
        </select>
      </label>
      <label className="captions-field">
        <input value={draft.name} maxLength={100} placeholder={t("captions.trackTitle")} aria-label={t("captions.trackTitle")}
          onChange={(event) => setDraft({ ...draft, name: event.target.value })} />
        <span className="captions-count">{t("captions.count", { count: [...draft.name].length })}</span>
      </label>
      {draft.track && (
        <label className="captions-on">
          <input type="checkbox" checked={draft.enabled} onChange={(event) => setDraft({ ...draft, enabled: event.target.checked })} />
          {t("captions.enabled")}
        </label>
      )}
      <div className="captions-form-actions">
        <button className="text-button" onClick={() => setDraft(null)}>{t("dialog.cancel")}</button>
        <button className="pill-button primary" disabled={busy || (!draft.track && !draft.file)} onClick={() => void save()}>
          {t(draft.track ? "captions.save" : "captions.upload")}
        </button>
      </div>
    </div>
  );
  return (
    <div className="captions-page">
      <section className="captions-film captions-dark">
        <header className="captions-head">
          <KindIcon kind="video" size={24} />
          <h1>{film?.name ?? ""}</h1>
          <span className="grow" />
          <AccountMenu session={session} />
        </header>
        {film && (
          <div className="captions-player">
            <MediaView file={film} zoom={100} sound={false} stamp={stamp} still onDrawn={() => undefined} onFailed={() => undefined} />
          </div>
        )}
      </section>
      <aside className="captions-side captions-dark" aria-label={t("captions.title")}>
        <div className="captions-side-head">
          <h2>{t("captions.title")}</h2>
          <a className="icon-button" href={guideUrl("captions-transcript-and-chapters")} target="_blank" rel="noreferrer" aria-label={t("captions.help")}><Icon name="help" size={20} /></a>
        </div>
        {/* The row that adds a track stays; the new track's form opens under it. */}
        <button className="captions-add" onClick={() => (setDraft(null), setPicking(true))}>
          <span className="captions-plus" aria-hidden><Icon name="plus" size={12} /></span>
          {t("captions.add")}
        </button>
        {draft && !draft.track && form}
        <div className="captions-list">
          {tracks?.length === 0 && !draft && <p className="captions-none">{t("captions.none")}</p>}
          {tracks?.map((track) => draft?.track?.id === track.id ? <div key={track.id}>{form}</div> : (
            <div key={track.id} className={`captions-track${track.enabled ? "" : " off"}`}>
              <div className="grow">
                <b>{track.enabled ? trackName(track) : t("captions.trackOff", { track: trackName(track) })}</b>
                <span>{track.author.displayName} - {dated(track.createdTime)}</span>
              </div>
              <button className="icon-button" aria-label={t("row.more")} aria-haspopup="menu" onClick={(event) => {
                const box = event.currentTarget.getBoundingClientRect();
                setMenu({ track, end: endOf(box), y: box.bottom });
              }}>
                <Icon name="more" size={20} />
              </button>
            </div>
          ))}
        </div>
      </aside>
      {/* The track's menu is light on the dark page. */}
      {menu && (
        <Menu end={menu.end} y={menu.y} onClose={() => setMenu(null)} label={t("row.more")} className="captions-menu"
          items={[
            { label: t("comment.edit"), onSelect: () => setDraft({ track: menu.track, language: menu.track.language, name: menu.track.name, enabled: menu.track.enabled }) },
            { label: t("menu.download"), onSelect: () => void download(menu.track) },
            { label: t("captions.delete"), onSelect: () => setAsking(menu.track) },
          ]} />
      )}
      {picking && <CaptionPicker onPick={picked} onClose={() => setPicking(false)} />}
      {asking && (
        <div className="scrim over captions-dark" onMouseDown={(event) => event.target === event.currentTarget && setAsking(null)}
          onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), setAsking(null))}>
          <div className="captions-ask" role="alertdialog" aria-label={question}>
            <KeyboardBack />
            <p>{question}</p>
            <div className="dialog-actions">
              <button className="text-button" onClick={() => setAsking(null)}>{t("dialog.cancel")}</button>
              <button className="text-button" autoFocus onClick={() => void remove(asking)}>{t("captions.delete")}</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
