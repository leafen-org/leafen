// The bar at the foot of the page a PDF is signed on: which of its pages is
// read, and their size. The pointer moving, or the pages turned back, brings
// it; it goes as they are read on, or once nothing has moved for a while, and
// stays under the pointer and with the keyboard in it. Where there is no
// pointer to move it stays.
import { useEffect, useState, type RefObject } from "react";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { PageNumber } from "../preview/PageNumber";

/** How long it stays once nothing moves. */
const STAYS = 3600;

export function SignBar({ stage, pages, onGo, onSmaller, onFit, onLarger }: {
  stage: RefObject<HTMLElement | null>; pages: { at: number; count: number }; onGo: (page: number) => void; onSmaller: () => void; onFit: () => void; onLarger: () => void;
}) {
  const [shown, setShown] = useState(true);
  useEffect(() => {
    const box = stage.current;
    let going = 0;
    const hide = () => (window.clearTimeout(going), setShown(false));
    const show = () => {
      window.clearTimeout(going);
      going = window.setTimeout(hide, STAYS);
      setShown(true);
    };
    const turned = (event: WheelEvent) => (event.deltaY > 0 ? hide() : show());
    show();
    window.addEventListener("pointermove", show);
    box?.addEventListener("wheel", turned, { passive: true });
    return () => {
      window.clearTimeout(going);
      window.removeEventListener("pointermove", show);
      box?.removeEventListener("wheel", turned);
    };
  }, [stage]);
  const tool = (label: MessageKey, icon: "minus" | "zoomIn" | "plus", onClick: () => void) => (
    <button className="icon-button on-dark" aria-label={t(label)} title={t(label)} onClick={onClick}><Icon name={icon} size={20} /></button>
  );
  return (
    <div className={`sign-pages${shown ? " shown" : ""}`} role="toolbar" aria-label={t("preview.toolbar")}>
      <span className="sign-page-of">
        {sentencePlaces({ at: <PageNumber pages={pages} onGo={onGo} />, total: <span>{pages.count}</span> }, (places) => t("sign.pageAt", places), (words) => <span>{words.trim()}</span>)}
      </span>
      <i className="pv-rule" />
      {tool("preview.zoomOut", "minus", onSmaller)}
      {tool("preview.zoomFit", "zoomIn", onFit)}
      {tool("preview.zoomIn", "plus", onLarger)}
    </div>
  );
}
