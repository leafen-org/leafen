package app

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/koreanparticles"
)

// The two small pages a browser's sign-ins go to the server's new address
// by: the one at the earlier address, which sends them off, and the one at
// the new address, which takes them in and opens the place asked for. They
// speak only to each other, and what goes between them is in the second
// one's fragment: the passes, the place, and how this browser shows the app.
// Both read and write what the web keeps by the names it keeps it under
// (shared-web/src/sessionsOfProfiles.ts, web/src/lib/browserStorage.ts).

// addressHandoffNavigation says whether a request at an earlier address is
// a page being opened, which the handoff page answers.
func addressHandoffNavigation(request *http.Request) bool {
	if request.Method != http.MethodGet {
		return false
	}
	path := request.URL.Path
	if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/mcp") || strings.HasPrefix(path, "/.well-known/") ||
		strings.HasPrefix(path, "/assets/") || strings.HasPrefix(path, "/_/") {
		return false
	}
	if mode := request.Header.Get("Sec-Fetch-Mode"); mode != "" {
		// A page's service worker asks for it as a navigation with no
		// destination, so a browser that has been here gets the handoff too.
		dest := request.Header.Get("Sec-Fetch-Dest")
		return mode == "navigate" && (dest == "document" || dest == "empty")
	}
	return strings.Contains(request.Header.Get("Accept"), "text/html")
}

// serveAddressHandoffPage answers a page opened at an earlier address with
// the page that carries its sign-ins over to the new address, once the browser
// keeps nothing there that the server hasn't (address_handoff_sends_first.go).
// It tells the page it goes to which address it came from, and no more of it.
func serveAddressHandoffPage(writer http.ResponseWriter, request *http.Request, to string) {
	to = strings.TrimRight(to, "/")
	origin, _ := json.Marshal(to)
	place, _ := json.Marshal(request.URL.RequestURI())
	writeAddressHandoffPage(writer, request, hostOf(to), "origin",
		`const to=`+string(origin)+`,place=`+string(place)+`;`+addressHandoffAppsTakenScript+addressHandoffSendsFirstScript+addressHandoffLeaveScript)
}

// AddressHandoffArrival says whether a path is the page's at the new address,
// which a server's page at an earlier one goes on to by itself: the desktop
// app's tab goes there with it, as with a redirect.
func AddressHandoffArrival(path string) bool {
	return path == apiRoot+addressHandoffArrivePath
}

// serveAddressHandoffArrival is the page at the new address: it trades the
// passes for this browser's sign-ins here and opens the place.
func serveAddressHandoffArrival(event *core.RequestEvent) error {
	writeAddressHandoffPage(event.Response, event.Request, event.Request.Host, "no-referrer", addressHandoffArriveScript)
	return nil
}

func writeAddressHandoffPage(writer http.ResponseWriter, request *http.Request, host, referrer, script string) {
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	nonce := base64.StdEncoding.EncodeToString(random)
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", referrer)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; "+appIconPolicy+"; script-src 'nonce-"+nonce+"'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(`<!doctype html><html><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark"><title>Leafen</title>` + appIconLink() + `</head>` +
		`<body style="font:15px system-ui,sans-serif;color:#787774;display:grid;place-items:center;height:100vh;margin:0">` +
		`<p>` + html.EscapeString(addressHandoffWords(request, host)) + `</p>` +
		`<script nonce="` + nonce + `">(async()=>{` + addressHandoffSharedScript + addressHandoffAppsScript + script + `})();</script></body></html>`))
}

// addressHandoffSharedScript is what both pages begin with: the names the
// web keeps this browser's sign-ins under, the active account's and the ones
// beside it, the one used last at their end; and a wait that ends by itself,
// as a person is waiting for the page to go on whatever the browser or the
// server does.
const addressHandoffSharedScript = `
const active="leafen:v2:session",beside="leafen:v2:other-sessions",root="` + apiRoot + `";
const read=(name)=>{try{return JSON.parse(localStorage.getItem(name)||"null")}catch{return null}};
const others=()=>{const kept=read(beside);return Array.isArray(kept)?kept.filter((one)=>one?.token&&one.user?.id):[]};
const held=()=>[read(active),...others().reverse()].filter((one)=>one?.token&&one.user?.id);
const within=(work,ms,late)=>Promise.race([work,new Promise((go)=>setTimeout(()=>go(late),ms))]);
`

// addressHandoffLeaveScript sends the browser on. Each sign-in kept here
// gives a pass, the active account's first. They stay here till the server
// says one has ended, which is once the new address's was used: a page that
// never reached the new address — closed on the way, out of its network —
// hands them over the next time. How this browser shows the app goes with them
// once — the values the app names in leafen:device-carried — as the new
// address keeps them from then on, changed there or not.
//
// The browser's push service may be slow or never answer, so the push
// subscription held here is waited for three seconds, and what is known by
// then goes: one not found is sent nothing more once the new address ends the
// sign-in it was given in (webPushSignInOpen).
//
// What the installed apps left as not sent yet goes to the server after the
// passes, each account's with its own (address_handoff_apps.go), but from a
// window of the Leafen app's, which brings it along itself. That of an account
// whose login had ended here before has no pass to go with: it stays, and the
// new address tells that account so, and no other.
//
// With nothing to bring, the place is gone to itself — but from a tab of the
// Leafen app's window (shared-web/src/appWindow.ts), which goes on by itself
// to the new address's page alone (AddressHandoffArrival), and opens any
// other address apart, itself staying here.
const addressHandoffLeaveScript = `
let go=to+place+location.hash;
const inWindow=document.documentElement.hasAttribute("data-leafen-app-window");
try{` + addressHandoffAppsHandScript + `
  const signIns=held().filter(({user})=>!stays.includes(user.id)),passes=[],ended=[],device={};
  if(signIns.length){
    let pushEndpoint="";
    await within((async()=>{
      const worker=await navigator.serviceWorker?.getRegistration();
      const subscription=await worker?.pushManager?.getSubscription();
      if(subscription){pushEndpoint=subscription.endpoint;await subscription.unsubscribe();}
    })().catch(()=>{}),3000);
    await within(Promise.all(signIns.map(async({token},at)=>{
      const answer=await fetch(root+"` + addressHandoffIssuePath + `",{method:"POST",headers:{authorization:"Bearer "+token,"content-type":"application/json"},body:JSON.stringify({pushEndpoint})});
      if(answer.ok)passes[at]=(await answer.json()).pass;
      else if(answer.status===401)ended.push(token);
    }).map((asked)=>asked.catch(()=>{}))),15000);
    if(!inWindow)await within(Promise.all(signIns.map((one,at)=>handsApps(one,passes[at]).catch(()=>{}))),40000);
    left=[...new Set([...left,...appsStay])];
    if(ended.includes(read(active)?.token))localStorage.removeItem(active);
    const kept=others(),open=kept.filter(({token})=>!ended.includes(token));
    if(open.length<kept.length)open.length?localStorage.setItem(beside,JSON.stringify(open)):localStorage.removeItem(beside);
  }
  const theirs=async()=>Promise.all((await apps.whose()).filter((user)=>!stays.includes(user)&&!signIns.some((one)=>one.user.id===user)).map(async(user)=>[user,apps.all(await apps.gives(user))]));
  const over=inWindow?[]:await within(theirs().catch(()=>[]),4000,[]);
  for(const name of read("leafen:device-carried")||[]){const value=localStorage.getItem(name);if(value!==null)device[name]=value;}
  localStorage.removeItem("leafen:device-carried");
  const brings=new URLSearchParams();
  if(passes.some(Boolean))brings.set("passes",passes.filter(Boolean).join("."));
  if(Object.keys(device).length)brings.set("device",JSON.stringify(device));
  if(left.length)brings.set("left",JSON.stringify(left));
  if(comes.length)brings.set("apps",JSON.stringify(comes));
  if(over.length)brings.set("over",JSON.stringify(over));
  if((brings.size??[...brings].length)||inWindow){brings.set("place",place+location.hash);go=to+root+"` + addressHandoffArrivePath + `#"+brings;}
}catch{}
location.replace(go);`

// addressHandoffArriveScript takes in what the earlier address sent, out of
// the address first but for the place, and opens that: one of this server's,
// whatever the fragment names. The accounts come to stand beside those signed
// in here, the one active there active here; an account signed in here already
// goes on in the sign-in it has. A pass someone else sent in a link — the page before
// isn't the earlier address's (its origin alone is told, and the server
// compares it) — never changes who is signed in here; where nobody is, a
// link that says no page before it signs in as a device link does, and the
// screens say whose account it is (shared-web/src/signedInByLink.ts).
// How this browser showed the app waits for the pages to take it
// (web/src/lib/browserStorage.ts takeCarriedDeviceValues).
//
// The page may be left before the server's answer comes: loaded again,
// another place opened, the tab closed. So what it was about is kept by the
// browser till it is done — the passes, and a secret made here that the
// server gives the same sign-in anew for (address_handoff_arrives.go) —, for
// as long as a pass is good. The next page of Leafen's that opens here comes
// to this one again first, with its place and no passes
// (shared-web/src/signInsArriving.ts), as this one loaded again has. The
// sign-ins that came are used at once, which ends the earlier address's. What
// the apps had not sent is put in before that (address_handoff_apps.go), and
// the place is gone to by the earlier address where some of it came.
const addressHandoffArriveScript = `
const arriving="` + addressHandoffArrivingKey + `",now=Date.now(),kept=read(arriving),under=kept?.until>now&&kept.until<=now+` + addressHandoffLifetimeMillis + `?kept:null;
const brought=new URLSearchParams(location.hash.slice(1)),again=brought.has("passes")?null:under;
let place=location.origin+"/",passes=[],goesTo="";
try{const named=new URL(brought.get("place")||"/",location.origin);if(named.origin===location.origin)place=named.href;}catch{}
history.replaceState(null,"",location.pathname+"#"+new URLSearchParams({place}));
try{
  if(brought.has("device"))localStorage.setItem("leafen:device-brought",brought.get("device"));
  passes=again?.passes||(brought.get("passes")||"").split(".").filter(Boolean);
  const here=held(),from=again?again.from:document.referrer?new URL(document.referrer).origin:"";
  const comes=(again?again.apps:JSON.parse(brought.get("apps")||"[]"))||[];` + addressHandoffAppsStayScript + `
  // What the earlier address still keeps of whom: said here, where that is this server's (shared-web/src/leftAtEarlier.ts).
  const leaves=(whose)=>JSON.parse(brought.get(whose)||"[]");
  if(from&&(brought.has("left")||brought.has("over")))localStorage.setItem("leafen:left-at-earlier",JSON.stringify({from,users:leaves("left"),over:leaves("over")}));
  else if(from&&!again&&read("leafen:left-at-earlier")?.from===from)localStorage.removeItem("leafen:left-at-earlier");
  // A browser that keeps nothing would lose the sign-ins the trade ends.
  localStorage.setItem("leafen:address-handoff-kept","1");localStorage.removeItem("leafen:address-handoff-kept");
  if(passes.length&&(from||!here.length)){
    const heldSignIns=here.map(({sessionId})=>sessionId).filter(Boolean),claim=under?.claim||btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))));
    localStorage.setItem(arriving,JSON.stringify({passes,from,claim,apps:comes,until:again?.until||now+` + addressHandoffLifetimeMillis + `}));
    // One the server couldn't be asked, or that couldn't answer now, is asked again while the page waits.
    const trade=async(pass,answers)=>{
      for(;;){
        try{
          const answer=await fetch(root+"` + addressHandoffExchangePath + `",{method:"POST",headers:{"content-type":"application/json"},body:JSON.stringify({pass,from,heldSignIns,claim})});
          if(answer.ok){answers();return {...await answer.json(),pass};}
          if(answer.status<500)return null;
        }catch{}
        await new Promise((go)=>setTimeout(go,1000));
      }
    };
    // An answer that has begun may be long, with what the apps left: the sign-in in it isn't given up for that.
    const came=(await Promise.all(passes.map(async(pass)=>{
      let begun=false;const work=trade(pass,()=>{begun=true;});
      return await within(work,15000,null)||(begun?within(work,60000,null):null);
    }))).filter(Boolean);
    if(comes.length||came.some(({appsUnsent})=>appsUnsent)){` + addressHandoffAppsTakeScript + `
    }
    const keep=()=>{
      let all=held().reverse();
      for(const {session,heldSignIn} of [...came].reverse()){
        const one=session||all.find(({sessionId})=>sessionId===heldSignIn);
        if(one)all=[...all.filter(({user})=>user.id!==one.user.id),one];
      }
      const last=all.pop();
      if(all.length)localStorage.setItem(beside,JSON.stringify(all));else localStorage.removeItem(beside);
      localStorage.setItem(active,JSON.stringify(last));
    };
    if(came.length){
      // Other tabs here change what is kept one at a time; one frozen in its turn isn't waited for long.
      let kept=false;const once=()=>{if(!kept){kept=true;keep();}};
      if(navigator.locks)await within(navigator.locks.request(active,once).catch(()=>{}),3000);
      once();
      for(const {session} of came)if(session)fetch(root+"/account/profile",{headers:{authorization:"Bearer "+session.token},keepalive:true}).catch(()=>{});
      const [{session,notifications,passkey}]=came,now=read(active);
      if(session||notifications||passkey)sessionStorage.setItem("leafen:address-handoff",JSON.stringify({notifications,passkey,userId:now.user.id,sessionId:now.sessionId||""}));
      if(!from)localStorage.setItem("leafen:signed-in-by-link",JSON.stringify({userId:now.user.id,sessionId:now.sessionId||"",at:Date.now()}));
    }
  }else appsStayAt(from);
}catch{}
// Done, whatever came of it; another tab's on its way is that tab's.
try{if(passes.length&&String(read(arriving)?.passes)===String(passes))localStorage.removeItem(arriving);}catch{}
location.replace(goesTo||place);`

// addressHandoffWords says where the server went, in the browser's language
// where the page has it: nothing here reads the app's catalogs, and the moment
// is short.
func addressHandoffWords(request *http.Request, host string) string {
	if strings.HasPrefix(strings.ToLower(request.Header.Get("Accept-Language")), "ko") {
		return "리펜 주소가 " + host + koreanparticles.After(host, "(으)로 바뀌었습니다…")
	}
	return "Leafen moved to " + host + "…"
}

// handoffTarget is the new address of a forward, for the page.
func handoffTarget(forward addressForward) string {
	parsed, err := url.Parse(forward.To)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
