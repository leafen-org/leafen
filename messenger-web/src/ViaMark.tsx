// The mark of a message an app wrote for a person, beside their name: the
// app's picture and a word for it, its name said over it; a press opens what
// the app is, where its bot is here.
import { useContext } from "react";

import * as I from "./icons";
import { PeopleContext, type User } from "./usePeople";
import type { Words } from "./words";

/** Each app's bot, by the app, kept while the people read stay the same. */
const bots = new WeakMap<Record<string, User>, Map<string, string>>();
function botOf(users: Record<string, User>, app: string): string | undefined {
  let known = bots.get(users);
  if (!known) {
    known = new Map(Object.values(users).flatMap((one) => (one.is_bot && one.profile?.api_app_id ? [[one.profile.api_app_id, one.id] as const] : [])));
    bots.set(users, known);
  }
  return known.get(app);
}

export function ViaMark({ t, name, app }: { t: Words; name: string; app?: string }) {
  const people = useContext(PeopleContext);
  const bot = app && botOf(people.users, app);
  const photo = bot && people.photos[bot];
  const said = t("sentVia", { app: name });
  const inside = (
    <>
      {photo ? <img src={photo} width={15} height={15} alt="" /> : <I.Apps size={11} />}
      <span aria-hidden="true">{t("sentViaWord")}</span>
    </>
  );
  return bot && people.open
    ? <button type="button" className="m-via-mark" title={said} aria-label={said} onClick={() => people.open?.(bot)}>{inside}</button>
    : <span className="m-via-mark" role="img" title={said} aria-label={said}>{inside}</span>;
}
