import { type CSSProperties, type MutableRefObject, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useProductPages } from "@/components/product/productPagesContext";
import { randomUUID } from "@/lib/browserCrypto";
import { appScreenContext } from "@/lib/leafenAppWords";
import { serverPath } from "@/lib/serverOrigin";
import { retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import type { Session } from "@/types";
import type { AppFileSaveTarget } from "./appFileSave";
import { appBridgeRefusal, appFrameTheme, bridgeAppFrame, type AppFrameAnswer } from "./appFrameBridge";
import { AppFrameBox } from "./AppFrameBox";
import { AppFrameStopped } from "./AppFrameStopped";
import styles from "./AppPlaceFrame.module.css";
import { serviceFileCalls } from "./serviceFileCalls";
import { readServiceFileOpeners } from "./serviceFileOpeners";
import { useAppFrameReveal } from "./useAppFrameReveal";
import { readEngineFile } from "../../../../shared-web/src/engineFiles";
import { handFiles } from "../../../../shared-web/src/frameFiles";

// A service's screen opened on a page's file — the office's editors — in
// the file's window, in a frame with no origin of its own as an app's is: it
// loads its own files from the service and reaches nothing of the person's
// but the file it opened, whose calls the window answers (serviceFileCalls).
// It holds no session or token of its own: a service is no app, installed
// for no one, so nothing is opened for it on the server. The large files it
// opens with, an editor's engine and its fonts, this page reads for it and
// hands over (shared-web frameFiles.ts): the browser keeps nothing such a
// frame reads past the one opening.
//
// A screen that didn't come is opened again as an app's is
// (useAppFrameReveal): its page says it is there, and which of its scripts
// and styles aren't (leafen-drive engine_screens.go). One the server hasn't at
// its address any more, brought up to date since the page read it, opens at
// the one it has now.

export function ServiceFileFrame({ session, service, screen, slug, title, style, fileId, context, extra, port, fileSave, onShown }: {
  session: Session;
  /** The service whose screen it is (the office). */
  service: string;
  /** Where the screen is for the person, on the server, as the page's list has it. */
  screen: string;
  /** The screen's slug, which names the words it is handed (appScreens). */
  slug: string;
  title: string;
  style?: CSSProperties;
  /** The file in view, the one file its calls reach. */
  fileId: () => string;
  /** What the window tells the screen of the file beside its own context. */
  context: () => Record<string, unknown>;
  extra?: AppFrameAnswer;
  port: MutableRefObject<MessagePort | null>;
  fileSave?: MutableRefObject<AppFileSaveTarget | null>;
  /** Called as the frame shows the screen. */
  onShown?: (frame: HTMLIFrameElement) => void;
}) {
  const { t, i18n } = useTranslation("common");
  const pages = useProductPages();
  const frameRef = useRef<HTMLIFrameElement>(null);
  const [{ nonce, at }, setOpening] = useState(() => ({ nonce: randomUUID(), at: screen }));
  const [flooded, setFlooded] = useState(false), [away, setAway] = useState(false);
  const loads = useRef(0);
  const since = useRef(performance.now());
  const latest = useRef({ context, extra, fileId, session });
  latest.current = { context, extra, fileId, session };
  const asks = useRef(0);
  useEffect(() => () => { asks.current += 1; }, []);
  const again = async () => {
    const ask = asks.current += 1;
    const now = await readServiceFileOpeners(session, true).then((all) => all.find((one) => one.slug === slug && one.service?.name === service)?.service?.screen, () => undefined);
    if (ask !== asks.current) return;
    since.current = performance.now();
    setAway(false);
    setOpening(({ at }) => ({ nonce: randomUUID(), at: now ?? at }));
  };
  const { frameStyle, waiting, onChannelReady, onChannelOpened, onFrameLoad } = useAppFrameReveal(nonce, {
    of: `${service}/${slug}`, frame: frameRef, address: serverPath(at), again: () => void again(), away: () => setAway(true),
  });
  const [tries] = useState(triesInRow), reopens = useRef(again);
  reopens.current = again;
  useEffect(() => (away ? retryWhenServerMayAnswer(() => void reopens.current(), tries) : undefined), [away, tries]);
  const shownRef = useRef(onShown);
  shownRef.current = onShown;
  useEffect(() => { if (!waiting && frameRef.current) shownRef.current?.(frameRef.current); }, [waiting, nonce]);
  // Heard from the moment the frame is put in the page: one kept on this device is there, and has said its words, before a later effect runs.
  useLayoutEffect(() => {
    loads.current = 0;
    const answer = serviceFileCalls({
      service, token: () => latest.current.session.token, fileId: () => latest.current.fileId(), fileSave, t,
      notice: (message) => pages?.onStatus?.(message, "default"), frame: () => frameRef.current,
      extra: (method, params) => {
        const own = latest.current.extra;
        if (!own) throw appBridgeRefusal("unknownCall");
        return own(method, params);
      },
    });
    return bridgeAppFrame({
      frame: frameRef, nonce, port, answer, onReady: onChannelReady, onHello: onChannelOpened, onFlood: () => setFlooded(true),
      context: () => ({ locale: i18n.language, theme: appFrameTheme(), path: "", app: { slug, version: "" }, place: "fileOpener", handsFiles: true,
        ...appScreenContext({ slug, builtin: true }), ...latest.current.context() }),
    });
    // The channel lives as long as this frame.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nonce]);
  useEffect(() => {
    const given = (event: MessageEvent) => {
      const asked = event.data as { type?: unknown; nonce?: unknown; under?: unknown } | null;
      if (event.source !== frameRef.current?.contentWindow || asked?.type !== "leafen:files" || asked.nonce !== nonce || !event.ports[0]) return;
      // The screen's own folder, or one in it, for a frame the screen has in turn.
      const own = new URL(".", new URL(serverPath(at), window.location.href)).href;
      const folder = new URL(typeof asked.under === "string" ? asked.under : "", own).href;
      if (!folder.startsWith(own) || !folder.endsWith("/")) return;
      handFiles(event.ports[0], folder, (address, again) => readEngineFile(address, again ? { cache: "reload" } : {}));
    };
    window.addEventListener("message", given);
    return () => window.removeEventListener("message", given);
  }, [at, nonce]);
  if (flooded) {
    return (
      <div className={styles.stoppedBox} style={style}>
        <AppFrameStopped why="flooded" onReopen={() => { setFlooded(false); setOpening({ nonce: randomUUID(), at }); }} />
      </div>
    );
  }
  if (away) {
    return (
      <div className={styles.state} style={style} role="status" data-app-place-state="unreachable" data-place="fileOpener">
        <span>{t("appHost.unreachable")}</span>
        <button type="button" className={styles.action} onClick={() => void again()} data-app-place-retry>{t("appHost.retry")}</button>
      </div>
    );
  }
  return (
    <AppFrameBox waiting={waiting} since={since.current} label={t("appPlace.serviceLoading")} lineClassName={styles.state} style={style}>
      <iframe
        key={nonce}
        ref={frameRef}
        className={styles.frame}
        style={frameStyle}
        title={title}
        src={`${serverPath(at)}#leafen=${nonce}`}
        data-work-frame=""
        sandbox="allow-scripts allow-forms"
        referrerPolicy="no-referrer"
        // One document, one hello: a frame that loads another page loses its channel.
        onLoad={() => {
          onFrameLoad();
          loads.current += 1;
          if (loads.current > 1) { port.current?.close(); port.current = null; }
        }}
        data-app-place-frame="fileOpener"
        data-service-frame=""
      />
    </AppFrameBox>
  );
}
