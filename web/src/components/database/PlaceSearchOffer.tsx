import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Search } from "@/icons/leafen";
import { loadSession } from "@/lib/authSessionStore";
import { placeSearchOffered, turnOnPhotonPlaceSearch } from "@/lib/placeSearchTurnOn";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import styles from "./PlacePicker.module.css";

// Search on, its field is drawn within a few frames; one that isn't is waited for no longer.
const FIELD_DRAWN_MS = 1_000;

/**
 * A place window's offer to its server's administrator, where no place search
 * is attached: "장소 검색 켜기", saying the words go to Photon's public server.
 * Nothing leaves the server before it is pressed; pressed, the server's place
 * search is on with Photon (placeSearchTurnOn.ts) and the window's search
 * field appears. No one else sees it: only an administrator can turn search
 * on, and the settings it reads are theirs. Where Photon later refuses or
 * fails, only a search fails — the map and the place's fields work as before.
 * `onAsk` is called in the press itself, for the search field to come; it
 * gives what calls that off, called where search couldn't be turned on, or a
 * moment after it was.
 */
export function PlaceSearchOffer({ onAsk }: { onAsk: () => () => void }) {
  const { t } = useTranslation("propertyCell");
  const [session] = useState(loadSession);
  const administrator = useServerAdministrator(session);
  const [offered, setOffered] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!administrator || !session) return undefined;
    let live = true;
    void placeSearchOffered(session).then((value) => { if (live) setOffered(value); });
    return () => { live = false; };
  }, [administrator, session]);
  if (!offered || !session) return null;
  async function turnOn() {
    if (!session || busy) return;
    const callOff = onAsk();
    setBusy(true);
    setFailed(false);
    try {
      await turnOnPhotonPlaceSearch(session);
      setOffered(false);
      window.setTimeout(callOff, FIELD_DRAWN_MS);
    } catch {
      callOff();
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  // Kept focusable while it is turned on: refused, it has the keys again.
  return (
    <div className={styles.offer}>
      <button type="button" className={styles.result} onClick={() => void turnOn()} aria-disabled={busy || undefined} data-place-search-offer>
        <strong><Search size="small" aria-hidden="true" />{t("placeSearchOffer")}</strong>
        <span>{t("placeSearchOfferNote")}</span>
      </button>
      {failed ? <p className={styles.hint} role="alert">{t("placeSearchOfferFailed")}</p> : null}
    </div>
  );
}
