import { useMemo, useState } from "react";
import { type SuggestingPlace, useSuggestingPlace } from "../editor/suggestingPlace";
import type { PageSuggestingControl } from "../RowMenu";

/**
 * A database page's suggesting mode, turned on from its … menu by someone
 * who can comment on its body. It turns off when another row's page opens
 * (suggestingPlace.ts).
 */
export function useRowPageSuggesting(rowId: string, place: SuggestingPlace, offered: boolean) {
  const { suggesting, change } = useSuggestingPlace(place, rowId);
  const [bodyCanSuggest, setBodyCanSuggest] = useState(false);
  const available = offered && bodyCanSuggest;
  const active = available && suggesting;
  const control = useMemo<PageSuggestingControl | undefined>(() => (available
    ? { active, onChange: change }
    : undefined), [active, available, change]);
  return { active, control, onBodyCanSuggest: setBodyCanSuggest };
}
