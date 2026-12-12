import { useEffect, useState } from "react";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { phoneScreen } from "@/lib/screenKind";
import { PageCoverUnsplash } from "../page/PageCoverUnsplash";
import emptyStyles from "./BlockEmptyPopover.module.css";
import phoneStyles from "./BlockEmptyPhoneSheet.module.css";

/**
 * Whether an image's window offers Unsplash: only
 * on a server whose operator gave it an Unsplash key, as the cover picker
 * does: the operator opts in, and there is no central key.
 */
export function useUnsplashEnabled(image: boolean) {
  const [enabled, setEnabled] = useState(false);
  useEffect(() => {
    if (!image) return;
    let cancelled = false;
    void fetchRuntimeConfig().then(({ config }) => { if (!cancelled) setEnabled(config.unsplashCoverEnabled === true); });
    return () => { cancelled = true; };
  }, [image]);
  return enabled;
}

/**
 * An image window's Unsplash tab, empty block and replacement alike: the
 * cover's Unsplash search, the picked photo's address, its credit in it, going
 * to `onPick` (CoverCredit names its photographer and Unsplash on it). On a
 * phone's sheet its search is the sheet's row.
 */
export function BlockUnsplashPane({ onPick }: { onPick(url: string): boolean }) {
  return (
    <div className={emptyStyles.unsplash} data-block-empty-pane="unsplash" data-sheet={phoneScreen() ? "true" : undefined}>
      <PageCoverUnsplash currentCover="" busy={false} sheet={phoneScreen() ? { row: phoneStyles.row, field: phoneStyles.field } : undefined}
        onApplyCover={async (cover) => onPick(cover)} />
    </div>
  );
}
