// An app asking to be installed from its own site: what it asks for
// (AllowPage.tsx), and back to the site with the yes or the no.
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import type { Words } from "../words";
import { AllowPage, yesArgs, type Asked, type Channel, type Yes } from "./AllowPage";

export function Allow({ t, search, channels, onClose }: { t: Words; search: string; channels: Channel[]; onClose: () => void }) {
  const [asked, setAsked] = useState<Asked | null>(null);
  const [why, setWhy] = useState("");
  const [app, setApp] = useState("");
  const [going, setGoing] = useState(false);
  const args = Object.fromEntries(new URLSearchParams(search));
  useEffect(() => {
    void callMethod("oauth.v2.ask", args).then((answer) => (answer.ok ? setAsked(answer as unknown as Asked) : (setApp(String(answer.detail ?? "")), setWhy(answer.error))));
  }, [search]);
  const say = async (more: Record<string, string>) => {
    setGoing(true);
    const answer = await callMethod("oauth.v2.allow", { ...args, ...more });
    if (answer.ok) window.location.assign(String(answer.redirect));
    else (setWhy(answer.error), setGoing(false));
  };
  return (
    <AllowPage t={t} asked={asked} why={why} failed={{ app, address: args.redirect_uri ?? "" }} going={going} channels={channels} onClose={onClose}
      onAllow={(yes: Yes) => void say(yesArgs(yes))} onCancel={() => void say({ denied: "true" })} />
  );
}
