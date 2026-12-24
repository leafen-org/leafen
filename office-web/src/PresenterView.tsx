// A presentation's presenter view, a window beside the slideshow: its Audience
// tools — a Q&A session started for anyone with its address or for the
// organization's people, taking questions or not, the questions as they come
// with their votes, one shown on the slides at a time — and the notes of the
// slide shown, which its editor tells (AudienceShow.tsx).
// /office/presentation/d/<file>/present.
import { useEffect, useRef, useState } from "react";
import { CaretDownIcon, CopyIcon } from "@leafen/shared-web/icons";
import { copyText } from "@leafen/shared-web/copyText";
import { changeSession, presenting, refused, sessionAt, sessionsOf, startSession, type Refused, type Session, type Told } from "./audience";
import { t } from "./i18n";
import "./audience.css";

/** How often the session is asked of while the view is open. */
const asks = 2000;

export function PresenterView({ fileId }: { fileId: string }) {
  const [tab, setTab] = useState<"audience" | "notes">("audience");
  const [session, setSession] = useState<Session | null>(null);
  const [slide, setSlide] = useState<{ slide: number; total: number; notes: string } | null>(null);
  const [choosing, setChoosing] = useState(false);
  const [failed, setFailed] = useState(false);
  const channel = useRef<BroadcastChannel | null>(null);
  useEffect(() => void (document.title = t("qa.presenterView")), []);
  useEffect(() => {
    const told = presenting(fileId);
    channel.current = told;
    told.onmessage = (event: MessageEvent<Told>) => "slide" in event.data && setSlide(event.data);
    told.postMessage({ ask: "slide" } satisfies Told);
    // A session of the person's still open on this presentation goes on.
    void sessionsOf(fileId).then((answer) => {
      const open = refused(answer) ? undefined : answer.sessions.find((one) => one.mine && !one.ended);
      if (open) setSession(open);
    });
    return () => told.close();
  }, [fileId]);
  useEffect(() => {
    channel.current?.postMessage({ session } satisfies Told);
    if (!session || session.ended) return;
    let gone = false;
    const timer = window.setInterval(() => void sessionAt(session.code).then((now) => !gone && !refused(now) && setSession(now)), asks);
    return () => {
      gone = true;
      window.clearInterval(timer);
    };
  }, [session]);
  const answered = (answer: Session | Refused) => (refused(answer) ? setFailed(true) : (setFailed(false), setSession(answer)));
  const start = (audience: Session["audience"]) => {
    setChoosing(false);
    void startSession(fileId, audience).then(answered);
  };
  // Shown at once, the server's answer after; refused, what it says goes back.
  const change = (what: Parameters<typeof changeSession>[2]) => {
    if (!session) return;
    const before = session;
    setSession({
      ...session, accepting: what.accepting ?? session.accepting,
      questions: what.presented === undefined ? session.questions : session.questions.map((one) => ({ ...one, presented: one.id === what.presented })),
    });
    void changeSession(fileId, session.id, what).then((answer) => (refused(answer) ? (setFailed(true), setSession(before)) : answered(answer)));
  };
  const live = session && !session.ended ? session : null;
  return (
    <main className="presenter">
      <nav className="presenter-tabs" role="tablist">
        <button type="button" role="tab" aria-selected={tab === "audience"} onClick={() => setTab("audience")}>{t("qa.audienceTools")}</button>
        <button type="button" role="tab" aria-selected={tab === "notes"} onClick={() => setTab("notes")}>{t("qa.speakerNotes")}</button>
      </nav>
      {tab === "notes" ? (
        <section className="presenter-notes" role="tabpanel">
          {slide && <p className="presenter-slide">{t("qa.slideOf", { n: slide.slide + 1, total: slide.total })}</p>}
          <p className={slide?.notes ? "" : "muted"}>{slide?.notes || t("qa.noNotes")}</p>
        </section>
      ) : (
        <section className="presenter-audience" role="tabpanel">
          <div className="presenter-start">
            <button type="button" className="pill primary" aria-haspopup="menu" aria-expanded={choosing} onClick={() => setChoosing(!choosing)}>
              {t("qa.start")}<CaretDownIcon size={16} />
            </button>
            {choosing && (
              <div className="presenter-menu" role="menu">
                <button type="button" role="menuitem" onClick={() => start("anyone")}>{t("qa.fromAnyone")}</button>
                <button type="button" role="menuitem" onClick={() => start("organization")}>{t("qa.fromOrganization")}</button>
              </div>
            )}
            {live && (
              <label className="check-line presenter-taking">
                <input type="checkbox" className="switch" checked={live.accepting} onChange={(event) => change({ accepting: event.target.checked })} />
                {t(live.accepting ? "qa.accepting" : "qa.notAccepting")}
              </label>
            )}
          </div>
          {failed && <p className="compare-failed" role="alert">{t("menu.notHere")}</p>}
          {!live ? <p className="muted presenter-none">{t("qa.noSession")}</p> : (
            <>
              <div className="presenter-link">
                <span>{t("qa.askAt", { link: live.link.replace(/^https?:\/\//u, "") })}</span>
                <button type="button" className="round small" aria-label={t("qa.copyLink")} title={t("qa.copyLink")} onClick={() => void copyText(live.link)}><CopyIcon size={18} /></button>
              </div>
              {live.questions.length === 0 && <p className="muted presenter-none">{t("qa.noQuestions")}</p>}
              <ol className="qa-questions">
                {live.questions.map((one) => (
                  <li key={one.id} className={one.presented ? "shown" : ""}>
                    <p data-own-words>{one.text}</p>
                    <div className="qa-meta">
                      <small>{one.askedBy || t("qa.anonymous")}</small>
                      <small aria-label={t("qa.voted", { likes: t("qa.likes", { count: one.likes }), dislikes: t("qa.dislikes", { count: one.dislikes }) })}>▲ {one.likes} · ▼ {one.dislikes}</small>
                      <button type="button" className="pill" onClick={() => change({ presented: one.presented ? "" : one.id })}>
                        {t(one.presented ? "qa.hide" : "qa.present")}
                      </button>
                    </div>
                  </li>
                ))}
              </ol>
            </>
          )}
        </section>
      )}
    </main>
  );
}
