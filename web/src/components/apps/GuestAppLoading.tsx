import { StandaloneTopBarTitle } from "@/components/page/TopBarTitle";
import styles from "./AppHost.module.css";

/**
 * What an app's guest link shows before the app is known: the guest
 * screen's own frame — its top bar, nameless until the app is read, the row
 * that will say it is a guest's and who made the app, and the app's place
 * under them — never a shared page's head and outline, which said "공유
 * 페이지" over a page's title and lines before the app came. It stays apart
 * from GuestAppView so the first download carries none of its code.
 */
export function GuestAppLoading() {
  return (
    <div className={styles.guestPage} data-app-guest="loading" aria-busy="true">
      <div className={styles.host}>
        <StandaloneTopBarTitle title="" />
        <div className={styles.bar} />
        <div className={styles.frameBox} />
      </div>
    </div>
  );
}
