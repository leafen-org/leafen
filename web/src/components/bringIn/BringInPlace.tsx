import { api } from "@/api";
import type { Place } from "@/bringInWire.generated";
import { ChevronDown } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { BringInPick } from "./BringInPick";
import styles from "./BringIn.module.css";

const SEARCH_WAIT_MS = 200;

/** Where a part goes: the likeliest place at first, another found by its name. */
export function BringInPlace({ session, id, part, place, label, onChoose }: {
  session: Session; id: string; part: number; place: Place | null; label: string; onChoose(place: Place): void;
}) {
  const { t } = useTranslation("bringIn");
  const [field, setField] = useState<HTMLElement | null>(null);
  const [words, setWords] = useState("");
  const [found, setFound] = useState<{ places: Place[]; failed: boolean } | null>(null);
  const open = Boolean(field);
  useEffect(() => {
    if (!open) return undefined;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      api.bringInPlaces(session, id, part, words.trim(), { signal: controller.signal }).then(
        ({ places }) => setFound({ places, failed: false }),
        () => { if (!controller.signal.aborted) setFound({ places: [], failed: true }); });
    }, words ? SEARCH_WAIT_MS : 0);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [id, open, part, session, words]);
  const close = () => { setField(null); setWords(""); };
  return (
    <>
      <button type="button" className={styles.pick} aria-haspopup="dialog" aria-label={`${label}: ${place?.name ?? t("ask.placeNowhere")}`} data-bring-in-place={part}
        onClick={(event) => setField(event.currentTarget)}>
        <span {...ownWords()}>{place?.name ?? t("ask.placeNowhere")}</span>
        {place?.within ? <small {...ownWords()}>{place.within}</small> : null}
        <ChevronDown size="micro" aria-hidden="true" />
      </button>
      {field && found ? (
        <BringInPick field={field} rows={found.places} chosen={place?.id ?? ""} label={label} search={t("ask.placeSearch")}
          none={t(found.failed ? "ask.placeFailed" : "ask.placeNone")} words={words} onWords={setWords} onClose={close}
          onChoose={(row) => { const chosen = found.places.find((each) => each.id === row.id); if (chosen) onChoose(chosen); close(); }} />
      ) : null}
    </>
  );
}
