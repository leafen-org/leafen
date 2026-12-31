import type { Session } from "@/types";
import { useEffect, useState } from "react";
import { lazyScreen } from "@/lib/lazyScreen";

const RevokedWindow = lazyScreen(() => import("./RevokedWindow").then((module) => ({ default: module.RevokedWindow })));

/** The window of what someone here imported and Leafen withdrew since, over the server's apps as its notice opens them: it stands once the address it came by is written over. */
export function RevokedImport({ session, id }: { session: Session; id: string }) {
  const [shown, setShown] = useState(id);
  useEffect(() => { if (id) setShown(id); }, [id]);
  return shown ? <RevokedWindow session={session} id={shown} onClose={() => setShown("")} /> : null;
}
