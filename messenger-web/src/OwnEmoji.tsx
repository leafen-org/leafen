// The workspace's own emoji: read as it opens and as they change, and the
// window that adds one — a picture and the name it goes by, or another name
// for an emoji — with those there are, each taken away by who added it.
import { useEffect, useMemo, useState } from "react";

import { sayDone } from "./act";
import { callMethod, list } from "./api";
import { Confirm, Over } from "./Confirm";
import { EmojiFace } from "./EmojiFace";
import { EmojiPicker } from "./EmojiPicker";
import { loadOwnEmoji } from "./emoji";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { setNameRules, setPublicFiles, setQuick } from "./quick";
import { unheard } from "./unheard";
import { Under } from "./Under";
import { listed } from "./namesSaid";
import { sentences, type Words } from "./words";
import type { OwnEmoji as Own } from "./emojiWire.generated";


export function OwnEmoji({ t, ready, names }: { t: Words; ready: boolean; names: Record<string, string> }) {
  // The way the window opens: with a picture, or naming another emoji.
  const [open, setOpen] = useState<"" | "data" | "alias">("");
  useEffect(() => {
    if (ready) void loadOwnEmoji();
  }, [ready]);
  useLive((event) => {
    if (event.type === "add_emoji") setOpen(event.mode === "alias" ? "alias" : "data");
    if (event.type === "team_pref_change" && event.name === "quick_reactions") setQuick(event.value);
    if (event.type === "team_pref_change" && event.name === "disallow_public_file_urls") setPublicFiles(!event.value);
    if (event.type === "team_pref_change" && typeof event.name === "string") setNameRules({ [event.name]: event.value });
    if (ready && (event.type === "emoji_changed" || unheard(event, /^emoji_changed$/))) void loadOwnEmoji();
  });
  return open ? <AddEmoji t={t} names={names} first={open} onClose={() => setOpen("")} /> : null;
}

const bare = (name: string) => name.trim().replace(/^:|:$/g, "").toLowerCase();

function AddEmoji({ t, names, first, onClose }: { t: Words; names: Record<string, string>; first: "data" | "alias"; onClose: () => void }) {
  const [mode, setMode] = useState(first);
  const [leaving, setLeaving] = useState<Own | null>(null);
  // Opened to give another name to one there is, it is that alone.
  const alias = first === "alias";
  const title = t(alias ? "ownEmojiAliasTitle" : "addEmoji");
  const [picture, setPicture] = useState<File | null>(null);
  const [stands, setStands] = useState("");
  const [picking, setPicking] = useState(false);
  const [name, setName] = useState("");
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const [own, setOwn] = useState<Own[] | null>(null);
  const shown = useMemo(() => (picture ? URL.createObjectURL(picture) : ""), [picture]);
  useEffect(() => () => URL.revokeObjectURL(shown), [shown]);
  const load = async () => {
    const answer = await callMethod("emoji.adminList");
    if (answer.ok) setOwn(list(answer, "emoji") ?? []);
    else setWhy(answer.error);
  };
  useEffect(() => void load(), []);
  useLive((event) => {
    if (event.type === "emoji_changed") void load();
  });
  const ready = bare(name) && (mode === "data" ? picture : stands);
  const add = async () => {
    const form = new FormData();
    form.set("mode", mode);
    form.set("name", bare(name));
    if (mode === "alias") form.set("alias_for", stands);
    else if (picture) form.set("image", picture);
    setGoing(true);
    const answer = await callMethod("emoji.add", form);
    setGoing(false);
    if (!answer.ok) return setWhy(answer.error);
    if (alias) return sayDone(t("ownEmojiAdded", { name: `:${bare(name)}:` })), onClose();
    setWhy("");
    setName("");
    setPicture(null);
    setStands("");
  };
  const remove = async (one: Own) => {
    const answer = await callMethod("emoji.remove", { name: one.name });
    if (!answer.ok) setWhy(answer.error);
  };
  return (
    <Over onClose={onClose}>
      <form className="m-modal m-own-emoji-window" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), ready && void add())}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        {alias ? <p className="m-dim">{t("ownEmojiAliasHelp")}</p> : (
          <div className="m-tabs" role="tablist">
            <button type="button" role="tab" aria-selected={mode === "data"} onClick={() => setMode("data")}>{t("ownEmojiPicture")}</button>
            <button type="button" role="tab" aria-selected={mode === "alias"} onClick={() => setMode("alias")}>{t("ownEmojiAlias")}</button>
          </div>
        )}
        {mode === "data" ? (
          <label className="m-own-emoji-step">
            <span>{t("ownEmojiUpload")}</span>
            <small className="m-dim">{t("ownEmojiUploadHelp")}</small>
            <span className="m-own-emoji-pick">
              {shown ? <img src={shown} alt="" /> : <I.Smile size={28} />}
              <input key={own?.length} type="file" accept="image/png,image/jpeg,image/gif" aria-label={t("ownEmojiUpload")} onChange={(event) => setPicture(event.target.files?.[0] ?? null)} />
            </span>
          </label>
        ) : (
          <div className="m-own-emoji-step">
            <span>{t("ownEmojiWhich")}</span>
            <span className="m-menu-holder">
              <button type="button" className="m-plain" aria-expanded={picking} onClick={() => setPicking(!picking)}>{stands ? <><EmojiFace name={stands} /> :{stands}:</> : <><I.Smile size={16} /> {t("chooseEmoji")}</>}</button>
              {picking && (
                <Under plain label={t("ownEmojiWhich")} onClose={() => setPicking(false)}>
                  <EmojiPicker t={t} onClose={() => setPicking(false)} onPick={(picked) => (setPicking(false), setStands(picked.split("::")[0]!))} />
                </Under>
              )}
            </span>
          </div>
        )}
        <label className="m-own-emoji-step">
          <span>{t("ownEmojiName")}</span>
          <small className="m-dim">{t("ownEmojiNameHelp")}</small>
          <input value={name} maxLength={102} placeholder=":party_cat:" onChange={(event) => setName(event.target.value)} />
        </label>
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t(alias ? "cancel" : "close")}</button>
          <button type="submit" className="m-green" disabled={!ready || going}>{t("ownEmojiKeep")}</button>
        </div>
        {!alias && own && own.length > 0 && (
          <section className="m-own-emoji-list" aria-label={t("catOwn")}>
            <h3>{t("catOwn")} ({own.length})</h3>
            {own.map((one) => (
              <div key={one.name}>
                <span className="m-own-emoji-face"><EmojiFace name={one.name} /></span>
                <span>:{one.name}:{one.alias_for && <small className="m-dim"> {t("ownEmojiStands", { name: `:${one.alias_for}:` })}</small>}</span>
                <small className="m-dim">{names[one.user_id]}</small>
                {one.can_delete && <button type="button" className="m-icon-button" aria-label={t("removeOne", { name: `:${one.name}:` })} onClick={() => setLeaving(one)}><I.Trash size={16} /></button>}
              </div>
            ))}
          </section>
        )}
      </form>
      {leaving && <RemoveEmoji t={t} one={leaving} own={own ?? []} onClose={() => setLeaving(null)} onYes={() => (setLeaving(null), void remove(leaving))} />}
    </Over>
  );
}

/** Whether one is to go: a picture is gone for good, another name only names nothing any more. */
export function RemoveEmoji({ t, one, own, onClose, onYes }: { t: Words; one: Own; own: Own[]; onClose: () => void; onYes: () => void }) {
  const name = `:${one.name}:`;
  // The other names it goes by go with it.
  const names = own.filter((other) => other.alias_for === one.name).map((other) => `:${other.name}:`);
  const help = sentences(t, [t(one.alias_for ? "ownEmojiRemoveAlias" : "ownEmojiRemoveHelp", { name }), names.length > 0 && t("ownEmojiRemoveNames", { names: listed(names) })]);
  return <Confirm t={t} danger title={t("ownEmojiRemoveAsk", { name })} help={help} yes={t("ownEmojiRemoveYes")} onClose={onClose} onYes={onYes} />;
}
