import type { Session } from "@/types";
import { useEffect, useState } from "react";
import { registerBroughtWindow } from "@/lib/broughtWindow";
import { lazyScreen } from "@/lib/lazyScreen";

const BringInFlow = lazyScreen(() => import("./BringInFlow").then((module) => ({ default: module.BringInFlow })));

/** Opens the window of an import from what is pressed on a page: "see what else came with it" (HeldAsk.tsx). A thing names the part it came with, "<import>:<part>". */
export function BroughtWindowHost({ session }: { session: Session }) {
  const [shown, setShown] = useState("");
  useEffect(() => registerBroughtWindow((of) => setShown(of.split(":")[0] ?? "")), []);
  return shown ? <BringInFlow session={session} asked={{ id: shown }} onClose={() => setShown("")} /> : null;
}
