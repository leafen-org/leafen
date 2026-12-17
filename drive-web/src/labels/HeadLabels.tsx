// The labels beside the preview's name: a press on the first tells what it
// is, with a way to all of them in the panel.
import { useEffect, useRef, useState } from "react";
import type { DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { FileLabels } from "./chips";
import { shownOf, useLabels, wordOf } from "./labelsApi";

export function HeadLabels({ file, onPanel }: { file: DriveFile; onPanel: () => void }) {
  const [open, setOpen] = useState(false);
  const first = shownOf(file.labelInfo?.labels, useLabels())[0];
  const card = useRef<HTMLSpanElement>(null);
  useEffect(() => setOpen(false), [file.id]);
  useEffect(() => {
    if (!open) return;
    card.current?.querySelector<HTMLElement>("button")?.focus();
    const away = (event: MouseEvent) => event.target instanceof Node && !card.current?.contains(event.target) && setOpen(false);
    const key = (event: KeyboardEvent) => event.key === "Escape" && (event.stopImmediatePropagation(), setOpen(false));
    window.addEventListener("mousedown", away, true);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("mousedown", away, true);
      window.removeEventListener("keydown", key, true);
    };
  }, [open]);
  const panel = () => (setOpen(false), onPanel());
  return (
    <FileLabels file={file} words onPress={(one) => (one ? setOpen(true) : panel())}>
      {open && first && (
        <span className="label-about-card" role="dialog" aria-label={first.label.properties.title} ref={card}>
          <header>
            <Icon name="tag" size={18} />
            <span>{first.label.properties.title}</span>
            <button type="button" className="icon-button small" aria-label={t("details.close")} onClick={() => setOpen(false)}>
              <Icon name="close" size={18} />
            </button>
          </header>
          {first.choice && <strong>{wordOf(first)}</strong>}
          {(first.choice?.properties.description || first.label.properties.description) && <p>{first.choice?.properties.description || first.label.properties.description}</p>}
          {first.label.learnMoreUri && (
            <a className="text-link" href={first.label.learnMoreUri} target="_blank" rel="noopener noreferrer">
              {t("labels.learnMore")}
            </a>
          )}
          <button type="button" className="text-button" onClick={panel}>
            {t("labels.view")}
          </button>
        </span>
      )}
    </FileLabels>
  );
}
