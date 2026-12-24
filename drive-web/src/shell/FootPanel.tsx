// The boxes at the page's foot — what goes up, what comes down, what is brought
// in from another drive — in what they share: a head that names one and folds
// and closes it, the mark of what is done, and the place they stand in, which
// the cards of the same corner (early access, shared-web earlyAccess.css)
// stand over.
import { useLayoutEffect, useRef, type ReactNode } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";

export function PanelHead({ title, small, onFold, onClose, closeSaid }: {
  title: string; small: boolean; onFold: () => void; /** None where nothing in it may be closed yet. */ onClose?: () => void; closeSaid?: string;
}) {
  return (
    <div className="uploads-head">
      <span className="grow">{title}</span>
      <button className="icon-button" aria-label={small ? t("upload.maximize") : t("upload.minimize")} onClick={onFold}>
        <Icon name={small ? "up" : "down"} />
      </button>
      {onClose && (
        <button className="icon-button" aria-label={closeSaid ?? t("upload.close")} onClick={onClose}>
          <Icon name="close" size={22} />
        </button>
      )}
    </div>
  );
}

/** Done: a check in a filled round. */
export const DoneMark = () => <Icon name="checkCircle" size={24} filled />;

/** Where the boxes stand, side by side; as high as they are, the corner's cards are lifted over them. */
export function FootPanels({ children }: { children: ReactNode }) {
  const place = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const box = place.current;
    if (!box) return;
    const { style } = document.body;
    const lift = () => (box.offsetHeight ? style.setProperty("--leafen-early-access-offset", `${box.offsetHeight}px`) : style.removeProperty("--leafen-early-access-offset"));
    const watch = new ResizeObserver(lift);
    watch.observe(box);
    return () => (watch.disconnect(), void style.removeProperty("--leafen-early-access-offset"));
  }, []);
  return <div className="foot-panels" ref={place}>{children}</div>;
}
