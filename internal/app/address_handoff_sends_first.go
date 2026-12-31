package app

import (
	"net/http"
	"net/url"
	"strings"
)

// What a browser keeps for the server till it can be sent — a page's lines
// typed with the server away, a message's words, a file changed offline — lies
// at the address it was written at, where no page of the new address reaches
// it. A browser closed as the address changed would leave it there for good,
// unsaid. So the page that sends a browser on (address_handoff_pages.go) looks
// first whether this browser keeps any such thing of the accounts signed in
// there, and where it does the earlier address answers this browser as it did
// before, whole: the place asked for opens there, its screens send what they
// keep as they always do, and the browser goes on by itself once all of it has
// gone (shared-web/src/sendsFirst.ts).
//
// A cookie says so, the browser's own and for this address alone: it names the
// address, as one name's cookies are sent to its every port, and "go" once the
// browser may go on, whatever is still there. Nothing is told by it but that,
// and it lets no one in: the earlier address answers a request as the new one
// would. It ends by itself half an hour after the last page there renewed it.

const (
	addressSendsFirstCookie = "leafen-sends-first"
	addressSendsFirstGoes   = "go"
	// addressStaysFragment is on the earlier address as the new one opens it
	// for what was left there (shared-web/src/leftAtEarlier.ts).
	addressStaysFragment = "#leafen-stays"
)

// sendsFirst says whether a request at an earlier address is a browser's that
// still sends from there what it keeps.
func sendsFirst(request *http.Request) bool {
	cookie, err := request.Cookie(addressSendsFirstCookie)
	if err != nil || cookie.Value == addressSendsFirstGoes {
		return false
	}
	origin, err := url.QueryUnescape(cookie.Value)
	if err != nil {
		return false
	}
	_, host, found := strings.Cut(origin, "://")
	return found && strings.EqualFold(host, request.Host)
}

// addressHandoffSendsFirstScript is what the page at the earlier address looks
// by, in the stores as the web's screens name and write them: a page's changes
// and typing (web/src/lib/outboxBrowserRuntime.ts, typedDrafts.ts,
// nativeLeavingOverflow.ts, pageTextLeaving.ts), its text the server wasn't
// seen to have (ygoRecoveryLog.ts), a template's (templateDraftsKept.ts), what
// the services write (shared-web/src/writtenHere.ts) and the files changed
// offline (keptByServices.ts). It reads whether there is any, not what. A
// browser whose stores don't answer goes on, as one with nothing there.
//
// A tab of the Leafen app's window goes on as it is: the app brings along what
// its tabs keep (desktop/window_tab_carries.go).
const addressHandoffSendsFirstScript = `
const sendsFirst="` + addressSendsFirstCookie + `",here=encodeURIComponent(location.origin);
const says=(value,seconds=1800)=>{document.cookie=sendsFirst+"="+value+";path=/;samesite=strict;max-age="+seconds+(location.protocol==="https:"?";secure":"")};
const said=()=>document.cookie.split("; ").find((one)=>one.startsWith(sendsFirst+"="))?.slice(sendsFirst.length+1);
const stored=(database,store,ask)=>new Promise((done)=>{
  const opening=indexedDB.open(database);
  // Not there: it isn't made either.
  opening.onupgradeneeded=()=>opening.transaction.abort();
  opening.onerror=()=>done(null);
  opening.onsuccess=()=>{
    const kept=opening.result,answers=(answer)=>{kept.close();done(answer);};
    try{const asked=ask(kept.transaction(store).objectStore(store));asked.onsuccess=()=>answers(asked.result);asked.onerror=()=>answers(null);}catch{answers(null);}
  };
});
const some=(database,store)=>stored(database,store,(kept)=>kept.count()).then((count)=>count>0);
const keeps=async(user)=>{
  const pages=JSON.stringify([user]).slice(0,-1)+",";
  if(["leafen:leaving-page-changes:","leafen:leaving-page-text:"].some((name)=>(localStorage.getItem(name+user)||"").length>2)||localStorage.getItem("leafen:template-drafts-kept:"+encodeURIComponent(user)))return true;
  const offline=async()=>{
    if(typeof caches==="undefined"||!await caches.has("leafen-drive-offline-files"))return false;
    const files=await caches.open("leafen-drive-offline-files");
    for(const key of await files.keys())if(new URL(key.url).pathname.startsWith("/drive/offline/v1/changes/")&&(await files.match(key))?.headers.get("X-Leafen-Owner")===user)return true;
    return false;
  };
  return (await Promise.all([
    some("leafen-outbox:"+user,"entries"),some("leafen-typed:"+user,"drafts"),some("leafen-leaving:"+user,"pieces"),
    stored("leafen-v2-offline-v1","ygoDocuments",(kept)=>kept.getAll(IDBKeyRange.bound(pages,pages+"\uffff"))).then((texts)=>(texts||[]).some((text)=>
      text.localEdits&&(text.serverHasThrough===undefined||(text.lastLocalSequence??-1)>=text.serverHasThrough||text.refusedBlocks?.length))),
    stored("leafen-written-here","written",(kept)=>kept.getAllKeys()).then((names)=>(names||[]).some((name)=>
      /^leafen-(messenger-(offline-drafts|unanswered-sends|begun-uploads|words-left)|office-(entered-cells|unsent-saves|unsent-copies|typed-ahead|cells-left-out)|drive-words-left):/.test(name)&&(name+":").includes(":"+user+":"))),
    offline(),
  ])).some(Boolean);
};
// What of whom is left there as the browser goes on, and whose logins stay there with it.
let left=[],stays=[];
try{
  const goes=said()==="` + addressSendsFirstGoes + `",asked=location.hash==="` + addressStaysFragment + `",whose=(one)=>one.user.id;
  if(said())says("",0);
  if(!document.documentElement.hasAttribute("data-leafen-app-window")){
    const all=held(),kept=await within(Promise.all(all.map((one)=>keeps(whose(one)))),4000,[]);
    left=all.filter((_,at)=>kept[at]).map(whose);
    if(asked||left.length&&!goes){
      says(here);
      if(said()===here){
        const answers=await Promise.all(all.map((one)=>within(fetch(root+"/account/profile",{headers:{authorization:"Bearer "+one.token}}).catch(()=>null),15000,null)));
        const open=all.filter((_,at)=>answers[at]?.status!==401),sends=open.filter((one)=>left.includes(whose(one)));
        if(asked||sends.length){
          // The account in use there stays the one in use while its login holds; else one with something to send is.
          const next=sends[0]||open[0];
          if(next&&!open.some((one)=>whose(one)===read(active)?.user?.id)){
            const rest=open.filter((one)=>one!==next);
            localStorage.setItem(active,JSON.stringify(next));
            if(rest.length)localStorage.setItem(beside,JSON.stringify(rest));else localStorage.removeItem(beside);
          }
          if(asked)history.replaceState(null,"",location.pathname+location.search);
          location.reload();
          return;
        }
        // Their logins there ended: what is left waits for them to log in there again, which the new address says.
        says("",0);
      }
    }
    // The account in use goes on whatever it leaves, as its person chose; another one that still has something to send stays, logged in there, till it has.
    if(goes)stays=left.filter((user)=>user!==read(active)?.user?.id);
  }
}catch{}
`
