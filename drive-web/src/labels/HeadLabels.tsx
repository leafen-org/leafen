// The labels beside the name at the head of the preview and of the details: a
// press tells what the first is, on a card with a way to all of them where
// they are changed. In the preview the card hangs under them; in the details,
// at the window's end, it stands before them over the list and points at them.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";
import type { DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { goBack, placeNow } from "../shell/keyboardPlace";
import { FileLabels, paintOf } from "./chips";
import { badgeField, shownOf, useLabels, wordOf } from "./labelsApi";

/** onAll: to all of them; `before`: the card stands before them, at the head of the details. */
export function HeadLabels({ file, onAll, before = false }: { file: DriveFile; onAll: () => void; before?: boolean }) {
  const [open, setOpen] = useState(false);
  const first = shownOf(file.labelInfo?.labels, useLabels())[0];
  const card = useRef<HTMLSpanElement>(null);
  const mark = useRef<HTMLSpanElement>(null);
  const place = usePlaceBefore(mark, card, open && before);
  useEffect(() => setOpen(false), [file.id]);
  // As it is drawn away, before the preview around it looks who has the keyboard.
  useLayoutEffect(() => {
    if (!open) return;
    const held = placeNow();
    card.current?.querySelector<HTMLElement>(before ? ".label-about-all" : "button")?.focus({ preventScroll: true });
    const away = (event: MouseEvent) => event.target instanceof Node && !card.current?.contains(event.target) && setOpen(false);
    const key = (event: KeyboardEvent) => event.key === "Escape" && (event.stopImmediatePropagation(), setOpen(false));
    window.addEventListener("mousedown", away, true);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("mousedown", away, true);
      window.removeEventListener("keydown", key, true);
      window.setTimeout(() => goBack(held));
    };
  }, [open, before]);
  const all = () => (setOpen(false), onAll());
  const { title } = first?.label.properties ?? {};
  const about = open && first && (
    <span className={`label-about-card${before ? " before" : ""}${place?.under ? " under" : ""}`} role="dialog" aria-label={title} ref={card} style={place?.style}>
      <header>
        <Icon name="tag" size={before ? 24 : 18} />
        {/* Before them a badge goes by its field's name, a label with none by its own under this line. */}
        <span>{before ? first.choice && badgeField(first.label)?.properties.displayName : title}</span>
        <button type="button" className="icon-button small" aria-label={t("details.close")} onClick={() => setOpen(false)}>
          <Icon name="close" size={before ? 22 : 18} />
        </button>
      </header>
      {(before || first.choice) && (
        <strong style={first.choice?.properties.badgeConfig && before ? { ["--badge" as string]: paintOf(first.choice.properties.badgeConfig.color).background } : undefined}>{wordOf(first)}</strong>
      )}
      {first.choice?.properties.description && <p data-own-words>{first.choice.properties.description}</p>}
      {first.label.learnMoreUri && (
        <a className="text-link" href={first.label.learnMoreUri} target="_blank" rel="noopener noreferrer">
          {t("labels.learnMore")}
        </a>
      )}
      <button type="button" className={`label-about-all ${before ? "pill-button primary" : "text-button"}`} onClick={all}>
        {t("labels.view")}
      </button>
    </span>
  );
  return (
    <FileLabels file={file} words onPress={(one) => (one || before ? setOpen(true) : all())}>
      <span ref={mark} hidden />
      {before ? about && createPortal(about, document.body) : about}
    </FileLabels>
  );
}

/** Where the card stands before the labels: its middle at theirs, 20 from them — or under them, in a window with no room before them. */
function usePlaceBefore(mark: React.RefObject<HTMLElement | null>, card: React.RefObject<HTMLElement | null>, open: boolean): { style: CSSProperties; under: boolean } | undefined {
  const [place, setPlace] = useState<{ style: CSSProperties; under: boolean }>();
  useLayoutEffect(() => {
    if (!open) return setPlace(undefined);
    const follow = () => {
      const labels = mark.current?.parentElement?.getBoundingClientRect();
      const { offsetWidth: width = 0, offsetHeight: height = 0 } = card.current ?? {};
      if (!labels) return;
      const start = sidesOf(labels).start - 20 - width;
      const middle = labels.top + labels.height / 2;
      const top = Math.max(8, Math.min(middle - height / 2, window.innerHeight - 8 - height));
      setPlace(start >= 8 ? { under: false, style: { insetInlineStart: start, top, ["--points-at" as string]: `${middle - top}px` } }
        : { under: true, style: { insetInlineStart: Math.max(8, Math.min(sidesOf(labels).start, window.innerWidth - 8 - width)), top: labels.bottom + 8 } });
    };
    follow();
    window.addEventListener("resize", follow);
    return () => window.removeEventListener("resize", follow);
  }, [open, mark, card]);
  return place;
}
