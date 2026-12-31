// What the tab of an app's page is called. The app's name, till its screen says
// what it shows (title in the SDK's leafen.js) or the app said it of the place
// beforehand (leafen_place_card), whose words came in the page itself
// (internal/platform/link_card.go). Whose it is stands after them, always: the
// app writes what it likes, in one line, and can't have its tab pass for
// another's or for Leafen's. What was said goes as its person goes to another
// place in the app.

/** The most letters of a title an app says (internal/platform/link_card.go cardTitleMost). */
const most = 80;

/** What isn't seen in a line — blanks, controls, marks that turn a line's way, letters drawn as nothing — but the joiners letters and emoji are written with (internal/meant OneLine). */
const unseen = /(?:[\s\p{Cc}\u034f\u115f\u1160\u17b4\u17b5\u2800\u3164\uffa0]|(?![\u200c\u200d])\p{Cf})+/gu;
const loose = /^[\u200c\u200d ]+|[\u200c\u200d ]+$/gu;

/** A title on one line, cut at the most letters of one. */
function oneLine(title: string): string {
  const letters = [...title.replace(unseen, " ").replace(loose, "")];
  return letters.length > most ? `${letters.slice(0, most).join("").replace(loose, "")}…` : letters.join("");
}

export type TabTitle = {
  /** The screen says what it shows, "" for nothing of its own. */
  says: (title: unknown) => void;
  /** Its person went to a place in the app. */
  went: (open: string) => void;
};

/** Names the tab of an app's page: app is the app's name, own what the tab is called by itself, at where in the app the page is. */
export function followTabTitle({ app, own, at }: { app: string; own: string; at: string }): TabTitle {
  const came = document.querySelector("title")?.dataset ?? {};
  const known = { place: came.place, title: oneLine(came.title ?? "") };
  let here = at;
  const say = (title: string) => { document.title = !title ? own : title === app ? app : `${title} | ${app}`; };
  const anew = () => say(here !== "" && here === known.place ? known.title : "");
  anew();
  return {
    says: (title) => {
      const said = typeof title === "string" ? oneLine(title) : "";
      if (said) say(said);
      else anew();
    },
    went: (open) => {
      if (open === here) return;
      here = open;
      anew();
    },
  };
}
