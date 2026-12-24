// Data › Protect sheet and Unprotect sheet. The engine's commands take a password and ask for none: protected with one,
// a sheet was not to be opened again here, its Unprotect refused with no word of why.
import { t } from "../i18n";
import { quietly, type Do } from "./types";

export const protect: Do = (doing) => doing.ask({
  title: "data.protect", fields: [{ name: "password", label: "ask.password", optional: true }], press: "ask.apply",
  then: ({ password }) => doing.run("review.protectSheet", password ? { password } : {}),
});

/** Without a password where the sheet has none; else it is asked for, and again where it is another. */
export const unprotect: Do = async (doing) => {
  const lift = (given: object) => quietly(doing)("review.unprotectSheet", given).then(() => true, () => false);
  const ask = (said?: string) => doing.ask({
    title: "data.unprotect", ...(said ? { said } : {}), fields: [{ name: "password", label: "sealed.password" }], press: "ask.apply",
    // Once this window has shut.
    then: ({ password }) => lift({ password }).then((done) => void (done || window.setTimeout(() => ask(t("sealed.wrong"))))),
  });
  if (!(await lift({}))) ask();
};
