import { useEffect } from "react";
import { type TakeLinkWords, useTakeLinkWords } from "../../../../shared-web/src/takeLinkWords";
import { resetDocumentChrome, setDocumentChrome } from "@/lib/documentChrome";
import { TakeGuide } from "./TakeGuide";
import { takeFile, takeLink, useTakeRead } from "./takeRead";
import styles from "./TakePage.module.css";

/** What a link shows in the guide's place: what it gives, how to take it, or why it can't be taken. */
export function TakeGuideOf({ token, say, heading, elsewhere }: { token: string; say: TakeLinkWords; heading: string; elsewhere?: boolean }) {
  const { read, again } = useTakeRead(token);
  if (read.is === "there") return <TakeGuide about={read.about} link={takeLink(token)} file={takeFile(token, read.file)} onChanged={again} say={say} heading={heading} elsewhere={elsewhere} />;
  if (read.is === "coming") return <div className={styles.coming} role="status" data-take-page="coming">{say(read.packing ? "page.packing" : "page.coming")}</div>;
  return (
    <div className={styles.none} role="alert" data-take-page={read.is}>
      <h1 id={heading}>{say(read.is === "gone" ? "page.gone" : "page.notRead")}</h1>
      <p>{say(read.is === "gone" ? "page.goneAbout" : "page.notReadAbout")}</p>
      {read.is === "unread" ? <button type="button" onClick={again}>{say("again")}</button> : null}
    </div>
  );
}

/**
 * The page a link that lets other Leafens take something opens (/take/<token>), for anyone who has it, signed in here or
 * not. The server heads it so that no search engine keeps it and no page opened from it is told its address
 * (internal/app/take_page_document.go).
 */
export function TakePage({ token }: { token: string }) {
  const say = useTakeLinkWords();
  useEffect(() => {
    if (say) setDocumentChrome({ title: say("page.take"), plain: true });
    return () => resetDocumentChrome();
  }, [say]);
  return <main className={styles.page} data-take-page-token>{say ? <div className={styles.card}><TakeGuideOf token={token} say={say} heading="take-heading" /></div> : null}</main>;
}
