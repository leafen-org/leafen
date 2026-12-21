// Where a presentation's audience asks, as the original's Q&A page at the
// address on the slides: the presentation and who presents it, a box to ask
// in — by one's name or without it, where one is signed in —, and the
// questions asked, the most liked first, each to like or dislike.
// /office/qa/<code>. A session taking anyone's questions needs no sign-in.
import { useCallback, useEffect, useState } from "react";
import { signInAddress } from "@leafen/shared-web/commonSignIn";
import { giveWordsBack } from "@leafen/shared-web/wordsBack";
import { ask, refused, sessionAt, vote, type Question, type Refused, type Session } from "./audience";
import { t } from "./i18n";
import "./audience.css";

/** How often the questions are asked of. */
const asks = 3000;

export function AudiencePage({ code, signedIn }: { code: string; signedIn: boolean }) {
  const [session, setSession] = useState<Session | null>(null);
  const [missing, setMissing] = useState<"gone" | "signIn" | null>(null);
  const [text, setText] = useState("");
  const [anonymous, setAnonymous] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<"full" | "other" | null>(null);
  // A session its presenter stopped is shown so at once, as the next look would;
  // one that keeps no more questions or votes says so.
  const answered = useCallback((answer: Session | Refused) => {
    if (!refused(answer)) return (setSession(answer), setMissing(null));
    if (answer.status === 401) setMissing("signIn");
    else if (answer.status === 404) setMissing("gone");
    else if (answer.reason === "sessionClosed") setSession((now) => now && { ...now, accepting: false });
    else setFailed(answer.reason === "sessionFull" ? "full" : "other");
  }, []);
  useEffect(() => {
    let gone = false;
    const look = () => void sessionAt(code).then((answer) => !gone && answered(answer));
    look();
    const timer = window.setInterval(look, asks);
    return () => {
      gone = true;
      window.clearInterval(timer);
    };
  }, [code, answered]);
  useEffect(() => {
    if (session) document.title = `${session.title} — ${t("qa.title")}`;
  }, [session]);
  // The question leaves the box as it goes, so the next is written while it does; one not taken comes back to it.
  const send = () => {
    const words = text;
    if (!words.trim() || busy) return;
    setBusy(true);
    const going = ask(code, words, anonymous);
    setText("");
    void going.then((answer) => {
      setBusy(false);
      if (refused(answer)) giveWordsBack(words.trim(), setText);
      answered(answer);
    });
  };
  const voteOn = (one: Question, value: 1 | -1) => void vote(code, one.id, one.myVote === value ? 0 : value).then(answered);
  if (missing === "signIn") {
    return (
      <main className="office-message">
        <p>{t("app.signInNeeded")}</p>
        <a className="pill primary" href={signInAddress(window.location.pathname)}>{t("app.signIn")}</a>
      </main>
    );
  }
  if (missing === "gone") return <main className="office-message"><p>{t("qa.gone")}</p></main>;
  if (!session) return <main className="office-message"><p>{t("app.loading")}</p></main>;
  const open = session.accepting && !session.ended;
  return (
    <main className="audience-page">
      <header>
        <h1>{session.title}</h1>
        <p className="muted">{t("qa.presentedBy", { name: session.presenter })}</p>
      </header>
      {open ? (
        <form className="audience-ask" onSubmit={(event) => (event.preventDefault(), send())}>
          <textarea value={text} maxLength={300} rows={3} placeholder={t("qa.askPlaceholder")} aria-label={t("qa.askPlaceholder")} onChange={(event) => setText(event.target.value)} />
          <div className="audience-ask-foot">
            {signedIn && (
              <label className="check-line"><input type="checkbox" checked={anonymous} onChange={(event) => setAnonymous(event.target.checked)} />{t("qa.askAnonymously")}</label>
            )}
            <span className="muted">{text.length}/300</span>
            <button type="submit" className="pill primary" disabled={!text.trim() || busy}>{t("qa.submit")}</button>
          </div>
        </form>
      ) : (
        <p className="audience-closed">{t("qa.closed")}</p>
      )}
      {failed && <p className="compare-failed" role="alert">{t(failed === "full" ? "qa.full" : "menu.notHere")}</p>}
      {session.questions.length === 0 && <p className="muted">{t("qa.noQuestions")}</p>}
      <ol className="qa-questions">
        {session.questions.map((one) => (
          <li key={one.id} className={one.presented ? "shown" : ""}>
            <p>{one.text}</p>
            <div className="qa-meta">
              <small>{one.askedBy || t("qa.anonymous")}{one.mine ? ` · ${t("qa.yours")}` : ""}</small>
              <button type="button" className="round small" aria-pressed={one.myVote === 1} disabled={!open} aria-label={t("qa.like")} title={t("qa.like")} onClick={() => voteOn(one, 1)}>▲</button>
              <span>{one.likes - one.dislikes}</span>
              <button type="button" className="round small" aria-pressed={one.myVote === -1} disabled={!open} aria-label={t("qa.dislike")} title={t("qa.dislike")} onClick={() => voteOn(one, -1)}>▼</button>
            </div>
          </li>
        ))}
      </ol>
    </main>
  );
}
