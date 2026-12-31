import { api } from "@/api";
import { bringInErrorCodes, type BringInCreateRequest, type BringInStartRequest } from "@/bringInWire.generated";
import { openServerAdmin } from "@/components/serverAdmin/serverAdminModel";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { BringInFrame } from "./BringInFrame";
import { BringInFileInstead, SHARE_FILE } from "./BringInFilePlace";
import { BringInPaste } from "./BringInPaste";
import { BringInProgress } from "./BringInProgress";
import { BringInWindow } from "./BringInWindow";
import { SharedBrowse } from "./SharedBrowse";
import { BroughtWindow } from "./BroughtWindow";
import { HeldWindow } from "./HeldWindow";
import { LeftOutList } from "./LeftOutList";
import { RevokedWindow } from "./RevokedWindow";
import { SaidLine } from "./SaidLine";
import { NoWorkspaceForFile, sendShareFile } from "./bringInFile";
import { bringInGoesOn, codeOf, notTheirs, pageHere, partsIn, type BringInChosen } from "./bringInModel";
import { useBringIn } from "./useBringIn";
import styles from "./BringIn.module.css";

/** What the window opens at: a link to look at, or one its reader asked to look at already; a file put in; an import under way or done. */
export type BringInAsked = {
  link?: string;
  /** Its reader pressed for it already, so it is read at once; without, it waits in the field. */
  look?: boolean;
  file?: File;
  id?: string;
};

/**
 * Importing what was shared by a link, from the paste to what came in, in one
 * window. Every way in opens this one: the start screen, the import screen
 * and an app's search. Closed on the way, it goes on at the server, and opens
 * again where it stands (`asked.id`).
 */
export function BringInFlow({ session, asked, onOpenApps, onOpenImport, onChanged, onClose, returnFocus }: {
  session: Session;
  asked: BringInAsked;
  /** Goes to where apps are looked for and installed; without it, to the server's administration. */
  onOpenApps?(words: string): void;
  /** Goes to the import screen of the pages' settings; without it, over the current screen. */
  onOpenImport?(): void;
  /** Something of the person's imports changed, for the list behind the window. */
  onChanged?(): void;
  onClose(): void;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("bringIn");
  const administrator = useServerAdministrator(session);
  const [at, setAt] = useState(asked.id ?? "");
  const one = useBringIn(session, at);
  const { bringIn } = one;
  // One opened by its ID was brought in before, not in this window.
  const [opened, setOpened] = useState(Boolean(asked.id));
  const [link, setLink] = useState(asked.link ?? "");
  const [byAddress, setByAddress] = useState(Boolean(asked.link && !asked.look));
  const [refused, setRefused] = useState<ReactNode>(null);
  const [busy, setBusy] = useState(false);
  const [sending, setSending] = useState<number | null>(null);
  const [startFailed, setStartFailed] = useState("");
  // What Leafen reviewed is looked through, and which of it was asked for last.
  const [browsing, setBrowsing] = useState(false);
  const chosen = useRef("");
  // What was asked for last, and as it was chosen: what is shared may have changed by then, and is asked about again.
  const asks = useRef<BringInStartRequest | null>(null);
  const choices = useRef<BringInChosen | null>(null);
  // What its reader pressed for is on its way, with no field to stand in.
  const [pressed, setPressed] = useState(Boolean(asked.look || asked.file));
  const sent = useRef<AbortController | null>(null);
  useEffect(() => () => sent.current?.abort(), []);
  const changed = useRef(onChanged);
  changed.current = onChanged;
  const state = bringIn?.state;
  useEffect(() => { if (state) changed.current?.(); }, [state]);

  const openApps = (words: string) => {
    if (onOpenApps) onOpenApps(words);
    else openServerAdmin({ section: "server-apps" });
    onClose();
  };
  const leads = (text: string, way?: { label: string; go: () => void }) => (
    <>{text}{way ? <> <button type="button" className={styles.inline} onClick={way.go} data-bring-in-leads="">{way.label}</button></> : null}</>
  );
  /** What a link that isn't one of these is, and where it leads instead. */
  const whyNot = (failure: unknown): ReactNode => {
    if (failure instanceof NoWorkspaceForFile) return t("refused.noWorkspace");
    switch (codeOf(failure)) {
      case "LEAFEN_BRING_IN_HERE": {
        const page = pageHere(link);
        return leads(t("refused.here"), page ? { label: t("refused.openHere"), go: () => window.location.assign(page) } : undefined);
      }
      case "LEAFEN_BRING_IN_APP": return administrator ? leads(t("refused.appHere"), { label: t("refused.openApps"), go: () => openApps(link.trim()) }) : t("refused.app");
      case "LEAFEN_BRING_IN_OTHER_TOOL": return leads(t("refused.otherTool"), { label: t("refused.openImport"), go: () => { onClose(); if (onOpenImport) onOpenImport(); else requestSettingsWindow({ section: "import" }); } });
      case "LEAFEN_BRING_IN_NOT_SECURE": return t("refused.notSecure");
      case "LEAFEN_BRING_IN_NO_LINK": return t("refused.noLink");
      case "LEAFEN_BRING_IN_TOO_MANY": return t("refused.tooMany");
      case bringInErrorCodes.notReady: return t("refused.notReady");
      default: return userErrorText(failure, t("refused.failed"));
    }
  };
  async function make(from: () => Promise<BringInCreateRequest>) {
    setBusy(true);
    setRefused(null);
    setByAddress(false);
    try {
      await one.make(await from());
    } catch (failure) {
      if (!sent.current?.signal.aborted) setRefused(whyNot(failure));
    } finally {
      setBusy(false);
      setSending(null);
    }
  }
  const look = (words: string) => { chosen.current = ""; void make(() => Promise.resolve({ link: words.trim() })); };
  const put = (file: File) => {
    if (!file.name.toLowerCase().endsWith(SHARE_FILE)) { setRefused(t("refused.notShare")); return; }
    chosen.current = "";
    const controller = new AbortController();
    sent.current = controller;
    void make(async () => ({ uploadId: await sendShareFile(session, file, setSending, controller.signal) }));
  };
  // What its reader asked for already is read as the window opens, once.
  const begun = useRef(false);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    if (asked.file) put(asked.file);
    else if (asked.link && asked.look) look(asked.link);
  }); // eslint-disable-line react-hooks/exhaustive-deps

  async function start(choice: BringInStartRequest) {
    setBusy(true);
    setStartFailed("");
    asks.current = choice;
    try {
      await one.start(choice);
    } catch (failure) {
      setStartFailed(userErrorText(failure, t("refused.failed")));
    } finally {
      setBusy(false);
    }
  }
  async function openEarlier(id: string) {
    const before = await api.readBringIn(session, id).catch(() => null);
    const opens = before && partsIn(before)[0]?.opens;
    if (opens) window.location.assign(opens);
    else if (before) { one.forget(); setAt(id); }
  }
  /** What Leafen reviewed under the same number, in place of what the link gives now. */
  const bringReviewed = (listed: string) => {
    if (bringIn) drop();
    chosen.current = listed;
    setBrowsing(false);
    choices.current = null;
    setPressed(true);
    void make(() => Promise.resolve({ listed }));
  };
  /** One nothing came in of: it stands in the person's list no more. */
  const drop = () => {
    // quiet: what the server keeps of it after all is a line in the import screen's list.
    if (bringIn) void api.stopBringIn(session, bringIn.id).catch(() => undefined).then(() => changed.current?.());
    one.forget();
    setAt("");
  };
  const another = () => { if (bringIn?.state === "failed" || bringIn?.state === "reading") drop(); else { one.forget(); setAt(""); } setRefused(null); };
  const shared = { session, administrator, onClose, returnFocus };
  const readFailed = one.failed ? userErrorText(one.failed, t("refused.failed")) : "";

  if (!bringIn && browsing) return (
    <SharedBrowse session={session} onBring={(entry) => bringReviewed(entry.id)} onBack={() => setBrowsing(false)} onClose={onClose} returnFocus={returnFocus} />
  );
  if (!bringIn) {
    // Someone else's import is theirs to read; what of it is off is for whoever may edit where it stands.
    if (at && notTheirs(one.failed)) return <HeldWindow session={session} id={at} onClose={onClose} returnFocus={returnFocus} />;
    // One opened by its ID is read first; what was pasted already is on its way.
    const reading = Boolean(at) || (busy && pressed && sending === null);
    return reading && !refused ? (
      <BringInFrame title={t(at ? "entry" : "reading.title")} step="reading" onClose={onClose} returnFocus={returnFocus}
        foot={readFailed ? <button type="button" className={styles.primary} onClick={one.readAgain}>{t("failed.again")}</button> : null}>
        {readFailed ? <p className={styles.failed} role="alert">{readFailed}</p> : <progress className={styles.bar} aria-label={t("reading.title")} />}
      </BringInFrame>
    ) : (
      <BringInFrame title={t("entry")} step="paste" onClose={onClose} returnFocus={returnFocus}>
        <BringInPaste link={link} asked={byAddress} busy={busy} sending={sending} refused={refused}
          onLink={(words) => { setLink(words); setRefused(null); }} onLook={() => look(link)} onFile={put} onBrowse={() => { setRefused(null); setBrowsing(true); }} />
      </BringInFrame>
    );
  }
  if (bringInGoesOn(bringIn.state)) return (
    // One only being read leaves nothing behind: its link stands in the field again.
    <BringInProgress {...shared} bringIn={bringIn} onStop={bringIn.state === "reading" ? () => Promise.resolve(another()) : one.stop}
      failed={readFailed} onAsk={one.askAdministrator} onCame={one.readAgain} onOpenApps={openApps} />
  );
  if (bringIn.state === "asking") return (
    <BringInWindow key={bringIn.id} {...shared} bringIn={bringIn} busy={busy} failed={startFailed} kept={bringIn.before ? choices.current : null}
      onStart={(choice, made) => { choices.current = { ...made, of: bringIn.parts }; void start(choice); }} onReviewed={bringReviewed} onCancel={() => { drop(); onClose(); }}
      onOpenEarlier={(id) => void openEarlier(id)} onCame={one.readAgain} onOpenApps={openApps} onUpdate={() => openServerAdmin({ section: "server-updates" })} />
  );
  // Opened again since Leafen withdrew some of it, that is what is said first.
  if (bringIn.state === "done" && opened && bringIn.parts.some((part) => part.state === "in" && part.reviewed?.revoked)) return (
    <RevokedWindow key={bringIn.id} session={session} id={bringIn.id} onMore={() => setOpened(false)} onClose={onClose} returnFocus={returnFocus} />
  );
  if (bringIn.state === "done") return (
    <BroughtWindow key={bringIn.id} {...shared} bringIn={bringIn} onUndo={one.undo} onAgain={(part) => one.start({ parts: [{ n: part }] })} />
  );
  // It ended with nothing in: why, and what may be done about it.
  const failed = bringIn.state === "failed";
  const stays = bringIn.parts.flatMap((part) => part.leftOut);
  const goOn = failed && bringIn.failure?.code === "LEAFEN_BRING_IN_BROKE_OFF" && bringIn.about;
  // Asked again, an address this server can't go to is refused alike: its file is what comes in.
  const byFile = failed && ([bringInErrorCodes.ownComputer, bringInErrorCodes.noOutside] as string[]).includes(bringIn.failure?.code ?? "");
  const said = (
    <p className={failed ? styles.failed : styles.lead} role={failed ? "alert" : undefined} data-bring-in-failure={bringIn.failure?.code}>
      {failed ? bringIn.failure ? <SaidLine said={bringIn.failure} /> : t("refused.failed") : t(stays.length ? "failed.undoneSome" : bringIn.state === "undone" ? "failed.undoneAbout" : "failed.canceledAbout")}</p>
  );
  return (
    <BringInFrame title={t(failed ? "failed.title" : bringIn.state === "undone" ? "failed.undone" : "failed.canceled")} step={bringIn.state} onClose={onClose} returnFocus={returnFocus} foot={
      <>
        {startFailed ? <p className={styles.failed} role="alert">{startFailed}</p> : null}
        <button type="button" className={styles.secondary} onClick={another} data-bring-in-another="">{t("failed.another")}</button>
        {failed && !byFile && (goOn || chosen.current || link.trim()) ? (
          <button type="button" className={styles.primary} disabled={busy} data-bring-in-retry=""
            onClick={() => { if (goOn) void start(asks.current ?? { parts: bringIn.parts.map((part) => ({ n: part.n })) }); else if (chosen.current) bringReviewed(chosen.current); else { drop(); look(link); } }}>
            {t(goOn ? "failed.goOn" : "failed.again")}</button>
        ) : <button type="button" className={styles.primary} onClick={onClose}>{t("close")}</button>}
      </>
    }>
      {byFile ? <BringInFileInstead busy={busy} onFile={(file) => { drop(); put(file); }}>{said}</BringInFileInstead> : said}
      {stays.length ? (
        <section className={styles.section} data-bring-in-stays="">
          <h3 className={styles.sectionTitle}>{t("failed.stays")}</h3>
          <LeftOutList items={stays} />
        </section>
      ) : null}
    </BringInFrame>
  );
}
