// Which services answer on this server now, as its public settings name them
// ("messenger", "drive", "office"): a server's administrator turns each off
// for everyone, and one that is off is as on a server without it. What in a
// service leads to another — the drive opening a file in the office, a
// message's document drawn by the office's reading module — shows or goes
// there only while the other answers, read here, as the pages read it
// (web/src/lib/serverServices.ts).
import { useEffect, useState } from "react";
import { readRuntimeConfig } from "./serverOrigin";

// A reading of the public settings this recent serves another ask.
const FRESH_MS = 60_000;

// The last list read, for what asks as it is pressed (serviceAnswersNow).
let lastRead: readonly string[] | null = null;

/** The services that answer now, by name; null where the settings didn't come. */
export async function answeringServices(): Promise<readonly string[] | null> {
  const config = await readRuntimeConfig(FRESH_MS);
  const services = config?.services;
  const read = Array.isArray(services) ? services.filter((name): name is string => typeof name === "string") : null;
  if (read) lastRead = read;
  return read;
}

/**
 * Whether the service of this name answers, as last read, for what decides
 * as it is pressed: true until the list is read, which this asks for.
 */
export function serviceAnswersNow(name: string): boolean {
  if (!lastRead) {
    void answeringServices();
    return true;
  }
  return lastRead.includes(name);
}

/**
 * Whether the service of this name answers: true where the server's settings
 * couldn't be read, as one whose own request will say so.
 */
export async function serviceAnswers(name: string): Promise<boolean> {
  const services = await answeringServices();
  return services === null || services.includes(name);
}

/** The same for a screen: true until read, then what the server says. */
export function useServiceAnswers(name: string): boolean {
  const [answers, setAnswers] = useState(true);
  useEffect(() => {
    let live = true;
    void serviceAnswers(name).then((said) => { if (live) setAnswers(said); });
    return () => {
      live = false;
    };
  }, [name]);
  return answers;
}
