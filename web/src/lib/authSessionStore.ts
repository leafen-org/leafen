// The sign-ins this browser holds on a server are one store every app on the
// server reads (shared-web/src/authSessionStore.ts). The documents are also
// the Mac and Windows app's page, which keeps a profile's sign-ins in the
// platform's secret storage (keptSignIns.ts): it hands the store that way
// here, before any of its code keeps a sign-in, with the way to hold its going
// while what it lets go of ends (signInsNotKept.ts).
import { keepSignInsWith } from "../../../shared-web/src/keptSignIns";
import { changeKeptSignIn, followKeptSignIn } from "./keptSignIns";
import { holdGoingFor } from "./pageLeaving";

keepSignInsWith({ change: changeKeptSignIn, follow: followKeptSignIn, hold: holdGoingFor });

export * from "../../../shared-web/src/authSessionStore";
