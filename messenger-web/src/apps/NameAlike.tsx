// A line under an app's name where another app of the workspace has the same
// one, or one that looks the same: people tell apps apart by it. It only says
// so; the app is made or saved with the name all the same.
import { useEffect, useState } from "react";
import { nameShape } from "@leafen/shared-web/nameShape";

import { callMethod, list } from "../api";
import * as I from "../icons";
import type { Words } from "../words";

export function NameAlike({ t, name, team, app }: {
  t: Words;
  name: string;
  /** The workspace the app is made in, where it isn't the one shown. */
  team?: string;
  /** The app the name is of, once there is one. */
  app?: string;
}) {
  const [names, setNames] = useState<{ id: string; name: string }[]>([]);
  useEffect(() => {
    let left = false;
    void callMethod("apps.list", team ? { team_id: team } : {}).then((answer) => {
      // quiet: a hint; unread, the name is taken as it is.
      if (!left && answer.ok) setNames((list(answer, "apps") ?? []).map((one) => ({ id: one.id, name: one.name })));
    });
    return () => { left = true; };
  }, [team]);
  const shape = nameShape(name);
  const alike = shape ? names.find((one) => one.id !== app && nameShape(one.name) === shape) : undefined;
  if (!alike) return null;
  return <small className="m-app-alike" role="status"><I.Warning size={14} /> {t("appNameAlike", { name: alike.name })}</small>;
}
