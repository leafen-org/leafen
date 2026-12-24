// What the one-press reactions look like, on the customize page: a message with
// the tools that come over it, the three first.
import { EmojiFace } from "../EmojiFace";
import * as I from "../icons";
import { Avatar } from "../ui";
import { messengerLanguage, type Words } from "../words";

export function QuickExample({ t, quick }: { t: Words; quick: string[] }) {
  const name = t("quickExampleName");
  const time = new Intl.DateTimeFormat(messengerLanguage(), { hour: "numeric", minute: "2-digit" }).format(new Date());
  return (
    <>
      <p className="m-quick-example-label">{t("quickReactionsExample")}</p>
      <div className="m-quick-example" aria-hidden="true">
        <Avatar name={name} size={36} id="example" />
        <div>
          <strong>{name}</strong> <small>{time}</small>
          <p>{t("quickExampleText")}</p>
        </div>
        <span className="m-quick-example-tools">
          {quick.map((one, at) => <span key={at}><EmojiFace name={one} /></span>)}
          <span><I.Smile size={16} /></span>
          <span><I.Thread size={16} /></span>
          <span><I.Forward size={16} /></span>
          <span><I.Bookmark size={16} /></span>
          <span><I.Kebab size={16} /></span>
        </span>
      </div>
    </>
  );
}
