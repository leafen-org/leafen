import { type ReactNode, useEffect, useRef, useState } from "react";
import { LocationArrowIcon } from "@/icons/leafen";
import { useTranslation } from "react-i18next";
import type { PlaceSearchResponse } from "@/administratorWire.generated";
import type { PlacePropertyValue } from "@/lib/types";
import styles from "./PlacePicker.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { LOCATION_REFUSAL_WORDS, locationRefusalPlace } from "./placeLocationRefusal";
import { currentPosition, type PositionFailure } from "./placeCurrentPosition";

/** Text leaves the instance only after an explicit search. A closed picker
 * or changed page/session cannot accept a late search or location result.
 * Where a provider searches, the window is laid out as Notion's (seen
 * 2026-12-04, 240 wide): its field runs across the top, "현재 위치" is the
 * first row under it while there is no place, the places found follow as
 * rows in place of the picker's own fields and map until one is chosen, and
 * the line about where the words go closes the window as Notion's note on
 * its results does. With no search, the picker's own fields come first and
 * "현재 위치" after them, then the offer to turn search on (`offer`). */
export function PlaceSearchControls({ search, enabled, isCurrent, located, onPick, offer, children }: {
 enabled: boolean;
 search?: (query: string, signal: AbortSignal) => Promise<PlaceSearchResponse>;
 isCurrent: () => boolean;
 /** Whether the value has a place; Notion offers "현재 위치" only before it does. */
 located: boolean;
 onPick: (value: PlacePropertyValue) => void;
 offer?: ReactNode;
 children: ReactNode;
}) {
 const {t}=useTranslation("propertyCell");
 const [query,setQuery]=useState("");
 const [result,setResult]=useState<PlaceSearchResponse|null>(null),[error,setError]=useState("");
 const [busy,setBusy]=useState(false);
 const lease=useRef({alive:true,sequence:0,controller:null as AbortController|null});
 useEffect(()=>{const held=lease.current;held.alive=true;
  return()=>{held.alive=false;held.sequence++;held.controller?.abort();};
 },[]);
 function current(sequence:number){return lease.current.alive&&lease.current.sequence===sequence&&isCurrent();}
 async function find(){
  if(!search||!enabled||!query.trim()||busy||!isCurrent())return;
  const sequence=++lease.current.sequence;lease.current.controller?.abort();
  const controller=new AbortController();lease.current.controller=controller;
  setBusy(true);setError("");setResult(null);
  try{const response=await search(query.trim(),controller.signal);if(current(sequence))setResult(response);}
  catch{if(current(sequence)&&!controller.signal.aborted)setError(t("placeSearchFailed"));}
  finally{if(current(sequence))setBusy(false);}
 }
 function locate(){
  if(busy||!isCurrent())return;
  if(!navigator.geolocation){setError(t("placeLocationFailed"));return;}
  const sequence=++lease.current.sequence;lease.current.controller?.abort();
  const controller=new AbortController();lease.current.controller=controller;
  setBusy(true);setError("");setResult(null);
  // Its wait leaves out the time the location ask stays open (placeCurrentPosition).
  currentPosition(controller.signal).then(position=>{
   if(!current(sequence))return;
   const {latitude:lat,longitude:lon}=position.coords;
   if(Number.isFinite(lat)&&Number.isFinite(lon)&&Math.abs(lat)<=90&&Math.abs(lon)<=180)onPick({lat,lon,name:null,address:null});
   else setError(t("placeLocationFailed"));setBusy(false);
  },(failure:PositionFailure)=>{if(current(sequence)){
   // Refused, it says where location is turned on for Leafen; else to try again.
   setError(failure.code===1?t(LOCATION_REFUSAL_WORDS[locationRefusalPlace()]):t("placeLocationFailed"));setBusy(false);}});
 }
 const searching=enabled&&Boolean(search);
 const here=located?null:<div className={styles.rows}>
   <button type="button" className={styles.row} onClick={locate} disabled={busy}>
    <span className={styles.rowIcon} aria-hidden="true"><LocationArrowIcon size="small" /></span>{t("placeCurrentLocation")}</button>
  </div>;
 return <>
  {searching?<>
   <div className={styles.band}><input className={styles.bandInput} aria-label={t("placeSearch")} placeholder={t("placeSearch")} value={query} maxLength={200}
    onChange={event=>{lease.current.sequence++;lease.current.controller?.abort();setBusy(false);setQuery(event.target.value);setResult(null);setError("");}}
    onKeyDown={event=>{if(fieldEnter(event)){event.preventDefault();void find();}}}/>
    <button type="button" className={styles.searchButton} onClick={()=>void find()} disabled={busy||!query.trim()}>{t("placeSearchButton")}</button></div>
   {here}
   {result?<div className={styles.rows} aria-label={t("placeSearchResults")}>
    {result.items.map((item,
      index)=><button type="button" key={index} className={styles.result}
        onClick={()=>{if(isCurrent())onPick(item);setResult(null);}}>
        <strong>{item.name||item.address}</strong>
        <span>{item.address}</span>
      </button>)}
    {!result.items.length?<p className={styles.hint}>{t("placeSearchEmpty")}</p>:null}
   </div>:children}
  </>:<>{children}{here}</>}
  {busy?<p className={styles.hint} role="status">{t("placeSearching")}</p>:null}
  {error?<p className={styles.hint} role="alert" data-error>{error}</p>:null}
  {searching?<p className={styles.note}>{t("placeSearchPrivacy")}{result?<> <a href={result.attributionUrl} target="_blank" rel="noopener noreferrer">{result.attribution}</a></>:null}</p>:offer}
 </>;
}
