// A presentation's audience questions on its slides while it plays, as the
// original's: with a session taking questions, a band along the top of the
// slide says where to ask, and the question the presenter shows stands over
// the slide. Its editor tells the presenter view (PresenterView.tsx) which
// slide is shown and its notes, and hears which session is on.
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { presenting, sessionAt, refused, type Session, type Told } from "./audience";
import { t } from "./i18n";
import "./audience.css";

type Control = { execute: (command: string, params?: object) => Promise<unknown>; uiInspect?: () => Promise<unknown> };

/** How often the slide is looked at while the show plays, and the session asked of. */
const looks = 500;
const asks = 2000;

export function AudienceShow({ control, fileId }: { control: Control; fileId: string }) {
  const [session, setSession] = useState<Session | null>(null);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    const channel = presenting(fileId);
    // Looked at only once a presenter view has said it is there.
    let timer = 0;
    let shownSlide = -1;
    const tell = async (always = false) => {
      const seen = (await control.uiInspect?.().catch(() => null)) as { showing?: { slide?: number; ended?: boolean } | null } | null;
      const showing = seen?.showing && !seen.showing.ended ? seen.showing : null;
      setPlaying(Boolean(showing));
      const slide = showing?.slide ?? 0;
      if (!always && slide === shownSlide) return;
      shownSlide = slide;
      const { slides = [] } = ((await control.execute("document.inspect").catch(() => null)) ?? {}) as { slides?: unknown[] };
      const one = (await control.execute("slide.inspect", { index: slide }).catch(() => null)) as { notes?: string } | null;
      channel.postMessage({ slide, total: slides.length, notes: one?.notes ?? "" } satisfies Told);
    };
    channel.onmessage = (event: MessageEvent<Told>) => {
      if ("session" in event.data) setSession(event.data.session);
      if ("ask" in event.data) void tell(true);
      if (!timer) timer = window.setInterval(() => void tell(), looks);
    };
    return () => {
      window.clearInterval(timer);
      channel.close();
    };
  }, [control, fileId]);
  // The question shown, as the presenter changes it, from the session itself.
  useEffect(() => {
    if (!session || !playing) return;
    let gone = false;
    const timer = window.setInterval(() => void sessionAt(session.code).then((now) => !gone && !refused(now) && setSession(now)), asks);
    return () => {
      gone = true;
      window.clearInterval(timer);
    };
  }, [session?.code, playing]);
  const stage = document.querySelector<HTMLElement>(".office-stage");
  if (!stage || !playing || !session || session.ended) return null;
  const shown = session.questions.find((one) => one.presented);
  return createPortal(
    <div className="audience-show" aria-live="polite">
      {session.accepting && <div className="audience-band">{t("qa.askAt", { link: session.link.replace(/^https?:\/\//u, "") })}</div>}
      {shown && (
        <div className="audience-shown">
          <p>{shown.text}</p>
          <small>{shown.askedBy || t("qa.anonymous")}</small>
        </div>
      )}
    </div>,
    stage,
  );
}
