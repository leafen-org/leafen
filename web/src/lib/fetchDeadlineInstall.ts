// Imported by main.tsx before any module that keeps a reference to the
// page's fetch, so its fetch is bounded first (lib/requestDeadline.ts);
// only the check that the page runs at all (packagedPageFrames.ts) comes
// before it.
import { installFetchDeadline } from "./requestDeadline";

installFetchDeadline();
