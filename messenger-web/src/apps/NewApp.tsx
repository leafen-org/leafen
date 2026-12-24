// Making an app, in the "Create new app" window: from a template — an agent, or
// an app that answers commands —, from a manifest pasted as it is (JSON or
// YAML), or from scratch, its scopes and events picked one by one; each
// reviewed before it is made, and then asked to be allowed where it asks for
// scopes. A coding agent is offered what to follow beside them.
import { useState } from "react";

import { callMethod } from "../api";
import type { ManifestProblems } from "../appsWire.generated";
import { Confirm, Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import type { Place } from "../sidebar";
import type { Words } from "../words";
import { askInstall } from "./InstallAsk";
import { Problems } from "./ManifestLint";
import { makeApp, type Manifest, type Problem } from "./model";
import { Chooser } from "./new/Chooser";
import { ManifestStep } from "./new/ManifestStep";
import { NameStep } from "./new/NameStep";
import { EventsStep, ScopesStep } from "./new/PermissionsStep";
import { Review } from "./new/Review";
import { FIRST_MANIFEST, manifestOf, picked, pickedOf, type AgentKind, type Begin, type Picked } from "./new/templates";
import "./new/new.css";

/** A manifest as its words have it, for a server that says only whether it is right: JSON read here, YAML left to
 * the server as it makes the app. */
function readHere(words: string): Manifest {
  try {
    return JSON.parse(words) as Manifest;
  } catch {
    return { display_information: { name: "" }, settings: {} };
  }
}

type At = "choose" | "name" | "manifest" | "scopes" | "events" | "review";

export function NewApp({ t, places, team, onClose, onMade }: { t: Words; places: Place[]; team: string; onClose: () => void; onMade: (id: string) => void }) {
  const [at, setAt] = useState<At>("choose");
  const [begin, setBegin] = useState<Begin>("scratch");
  const [kind, setKind] = useState<AgentKind>("help");
  const [name, setName] = useState("");
  const [place, setPlace] = useState("");
  const [text, setText] = useState(FIRST_MANIFEST);
  const [chosen, setChosen] = useState<Picked>(picked("scratch", "help"));
  // Whether the scopes and events are edited from the review (Edit
  // permissions), which they go back to, or as steps of their own.
  const [fromReview, setFromReview] = useState(false);
  const [kept, setKept] = useState<Picked>(chosen);
  const [read, setRead] = useState<Manifest | null>(null);
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const [problems, setProblems] = useState<Problem[]>([]);
  const scratch = begin === "scratch";
  const manifest = begin === "manifest" ? read : manifestOf(begin, name.trim(), chosen);
  // The workspace named where it isn't the one the call is made in.
  const placed: Record<string, string> = place && place !== team ? { team_id: place } : {};
  const go = (next: At) => (setWhy(""), setProblems([]), setAt(next));
  const start = (from: Begin) => {
    setBegin(from);
    setChosen(picked(from, kind));
    go(from === "manifest" ? "manifest" : "name");
  };
  const refused = (answer: { error?: string } & Partial<ManifestProblems>) => {
    const found = answer.errors ?? [];
    setProblems(found);
    if (found.length === 0) setWhy(whyWords(t, answer.error ?? ""));
  };
  // The manifest pasted is read by the server, which takes JSON or YAML, and
  // reviewed as it read it.
  const readManifest = async () => {
    setGoing(true);
    const answer = await callMethod("apps.manifest.validate", { manifest: text, ...placed });
    setGoing(false);
    if (!answer.ok) return refused(answer);
    setRead(answer.manifest ?? readHere(text));
    go("review");
  };
  const make = async () => {
    if (!manifest) return;
    setGoing(true);
    setWhy("");
    setProblems([]);
    const made = await makeApp(begin === "manifest" ? text : JSON.stringify(manifest), placed);
    if (!("id" in made)) {
      setGoing(false);
      setProblems(made.problems);
      return void (made.problems.length === 0 && setWhy(whyWords(t, made.why)));
    }
    const { bot, user } = pickedOf(manifest);
    setGoing(false);
    onMade(made.id);
    // One made from a template or from scratch goes on to be installed ("Create
    // and Install"): what it asks for is allowed first. One of a manifest is
    // only made, and installed from its page.
    if (begin !== "manifest" && bot.length + user.length > 0) askInstall(made.id, { team: placed.team_id });
  };
  const said = (
    <>
      <Problems problems={problems} />
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
    </>
  );
  // A manifest pasted or changed is asked about before it is lost with the window.
  const [leaving, setLeaving] = useState(false);
  const leave = () => (begin === "manifest" && text !== FIRST_MANIFEST && text.trim() !== "" ? setLeaving(true) : onClose());
  const shared = { t, onClose: leave, scratch };
  // Edit permissions cancelled goes back to the review as it was.
  const cancel = () => (setChosen(kept), go("review"));
  const shown = (() => {
    switch (at) {
      case "choose":
        return <Chooser t={t} onClose={leave} onContinue={start} />;
      case "name":
        return (
          <NameStep {...shared} begin={begin} kind={kind} name={name} place={place} elsewhere={placed.team_id} places={places}
            onKind={(next) => (setKind(next), setChosen(picked(begin, next)))} onName={setName} onPlace={setPlace}
            onBack={() => go("choose")} onNext={() => (setFromReview(false), go(scratch ? "scopes" : "review"))} />
        );
      case "manifest":
        return (
          <ManifestStep t={t} onClose={leave} text={text} place={place} elsewhere={placed.team_id} places={places} going={going} problems={problems}
            said={why && <p className="m-kit-wrong" role="alert">{why}</p>} onText={(next) => (setText(next), setProblems([]), setWhy(""))} onPlace={setPlace} onBack={() => go("choose")} onNext={() => void readManifest()} />
        );
      case "scopes":
        return (
          <ScopesStep {...shared} name={name.trim()} chosen={chosen} fromReview={fromReview} onChange={setChosen} onCancel={cancel}
            onBack={() => go("name")} onNext={() => go("events")} />
        );
      case "events":
        return <EventsStep {...shared} chosen={chosen} fromReview={fromReview} onChange={setChosen} onCancel={cancel} onBack={() => go("scopes")} onNext={() => go("review")} />;
      default:
        return (
          <Review {...shared} begin={begin} manifest={manifest} name={begin === "manifest" ? read?.display_information?.name : undefined} elsewhere={placed.team_id}
            chosen={manifest ? pickedOf(manifest) : chosen} going={going} said={said}
            onEdit={begin === "manifest" ? undefined : () => (setKept(chosen), setFromReview(true), go("scopes"))}
            onBack={() => go(begin === "manifest" ? "manifest" : scratch ? "events" : "name")} onMake={() => void make()} />
        );
    }
  })();
  return (
    <>
      <Over onClose={leave}>{shown}</Over>
      {leaving && (
        <Confirm t={t} title={t("appManifestLeaveTitle")} help={t("appManifestLeaveHelp")} yes={t("wfFormLeave")} no={t("wfFormKeepEditing")} danger stay
          onClose={() => setLeaving(false)} onYes={onClose} />
      )}
    </>
  );
}
