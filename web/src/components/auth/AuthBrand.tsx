import styles from "../AuthGate.module.css";
import { pageMarkSource } from "@/lib/pageMark";
import { EndedSignInPlace, useEndedSignIn } from "./EndedSignInPlace";

/**
 * The sign-in card's head: Leafen's mark and name, and the step's line under
 * them — getting back into a sign-in the server ended, the server and account
 * it was instead, but on a step that makes an account (`makesAccount`).
 */
export function AuthBrand({ line, makesAccount = false }: { line: string | null; makesAccount?: boolean }) {
  const ended = useEndedSignIn();
  return (
    <div className={styles.brand}>
      <img className={styles.mark} src={pageMarkSource()} alt="" aria-hidden="true" />
      <div>
        <h1>Leafen</h1>
        {ended && !makesAccount ? <p data-ended-sign-in-place><EndedSignInPlace ended={ended} /></p> : line ? <p>{line}</p> : null}
      </div>
    </div>
  );
}
