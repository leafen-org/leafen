package app

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	sharedweb "leafen.org/leafen/shared-web"
)

// What an installed app's screen left in a browser as not sent yet
// (shared-web/src/appDataKept.ts) comes along with the sign-ins of its person:
// only that app's screen can send it, and a browser keeps it at the address it
// was left at, where no page of the new one reaches it.
//
// It is the person's own words, so it is in no address the browser goes to,
// which its history keeps: the page at the earlier address hands it to the
// server with the pass it was just given (address_handoff_pages.go), and
// whoever trades that pass at the new address is given it. So it goes no
// other way than the sign-in does, by the same proof, to the same account, and
// a page of anyone else's puts nothing in here and reads nothing. It is held in
// memory for as long as the pass is good, and written nowhere.
//
// The page at the new address puts it in this browser's storage there, and only
// once it is on the disk does it say so to the one at the earlier address, by
// going back there for a moment: that one lets go of just what was taken, and
// goes on to the place asked for. So it is never in neither, and a later move
// back finds nothing left to be sent twice; and what it brings all the same, a
// tab having closed in between or two having read it, is known there and put in
// no more (appsUnsentMoved.js). What can't come stays where it was, and the new
// address's screens say so (shared-web/src/leftAtEarlier.ts).
//
// A tab of the Leafen app's window brings it along by itself
// (desktop/window_tab_carries.go), by the same script.

const (
	addressHandoffAppsPath = addressHandoffIssuePath + "/apps"
	// addressHandoffAppsMost is the longest that is taken with one pass: past what one place of an app's may keep.
	addressHandoffAppsMost = 24 << 20
	// addressHandoffAppsAll is how much is held for all of them at a time.
	addressHandoffAppsAll = 64 << 20
)

// addressHandoffApps is what is on its way, by its pass.
var addressHandoffApps = handoffApps{left: map[string]string{}}

type handoffApps struct {
	mu   sync.Mutex
	left map[string]string
	size int
}

// hold keeps it for as long as its pass may be traded; false where there is no room for it.
func (held *handoffApps) hold(pass, left string) bool {
	held.mu.Lock()
	defer held.mu.Unlock()
	if _, there := held.left[pass]; there || held.size+len(left) > addressHandoffAppsAll {
		return false
	}
	held.left[pass] = left
	held.size += len(left)
	time.AfterFunc(addressHandoffLifetime, func() {
		held.mu.Lock()
		defer held.mu.Unlock()
		held.size -= len(held.left[pass])
		delete(held.left, pass)
	})
	return true
}

// of is what came with a pass, "" for nothing.
func (held *handoffApps) of(pass string) string {
	held.mu.Lock()
	defer held.mu.Unlock()
	return held.left[pass]
}

// handAddressHandoffApps takes what the apps of the signed-in browser left,
// with the pass its page at the earlier address was given for this sign-in. It
// is handed on unread.
func handAddressHandoffApps(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	input := authAddressHandoffAppsInput{}
	if err := event.BindBody(&input); err != nil || input.Left == "" {
		return refuseMissingInput(event, errorCodeDeviceCodeInvalid, "left", "what the apps' screens left in this browser.")
	}
	if strings.TrimSpace(input.Pass) == "" {
		return refuseMissingInput(event, errorCodeDeviceCodeInvalid, "pass", "the pass this login was given for the new address.")
	}
	pass, good := mcpTokenHash(strings.TrimSpace(input.Pass)), 0
	err = event.App.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_auth_address_handoffs}}
		WHERE [[pass_hash]] = {:hash} AND [[session_id]] = {:session} AND [[owner_id]] = {:owner} AND [[used_at]] = 0 AND [[expires_at]] > {:now}`).
		Bind(dbx.Params{"hash": pass, "session": currentBrowserSessionID(event), "owner": user.Id, "now": time.Now().UnixMilli()}).Row(&good)
	if err != nil {
		return deviceCodeAPIError(event, err)
	}
	if good == 0 || !addressHandoffApps.hold(pass, input.Left) {
		return apiError(event, http.StatusConflict, errorCodeDeviceCodeInvalid, "That pass isn't this login's, it was used or ran out, or there is no room for this now.")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.NoContent(http.StatusNoContent)
}

// addressHandoffAppsScript is what both pages do it by: the script the app's
// window has too, by the names the screens keep it under.
var addressHandoffAppsScript = func() string {
	lines := []string{}
	for line := range strings.Lines(sharedweb.AppsUnsentMoved) {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			lines = append(lines, line)
		}
	}
	return "\nconst apps=(" + strings.TrimSpace(strings.Join(lines, "")) + `)({database:"leafen-app-data",places:"places",values:"values",beside:"\nbrought",came:"leafen:apps-came"}),handedApps="leafen:apps-handed";`
}()

// addressHandoffAppsTakenScript is the earlier address's as the new one comes
// back to it: it lets go of what is there now, known by the passes this very
// tab handed it with, and goes on. A page elsewhere that knows none of them
// only goes on by it.
const addressHandoffAppsTakenScript = `
const told=new URLSearchParams(location.hash.slice(1));
if(told.has("leafen-taken")){
  try{
    const handed=new Map(JSON.parse(sessionStorage.getItem(handedApps)||"[]"));
    sessionStorage.removeItem(handedApps);
    await within(Promise.all(told.get("leafen-taken").split(".").map((one)=>{
      const [pass,which]=one.split(":"),was=handed.get(pass);
      return was&&apps.drops(was.user,which.split(",").filter(Boolean).map((at)=>was.given[at]).filter(Boolean));
    })),5000);
  }catch{}
  const goesTo=told.get("place")||"/";
  location.replace(to+(goesTo.startsWith("/")?goesTo:"/"));
  return;
}`

// addressHandoffAppsHandScript hands them over for each sign-in that was given
// a pass, and has the new address told whose there is any of, by the mark of it
// all, to say what of it doesn't come: the server didn't take it, or the sign-in
// ended here. About as much goes at once as one place may keep; the rest goes as
// this address is opened again, and is said to stay till then.
const addressHandoffAppsHandScript = `
  const appsStay=new Set(),comes=[];
  const handsApps=async({user,token},pass)=>{
    const waits=await apps.gives(user.id);
    if(!waits.length)return;
    let room=5200000;
    const given=waits.filter(({text},at)=>(room-=text.length)>0||at===0);
    if(given.length<waits.length)appsStay.add(user.id);
    comes.push([user.id,apps.all(given)]);
    if(!pass)return;
    // Known here before it is handed: without that nothing could be let go of.
    const handed=JSON.parse(sessionStorage.getItem(handedApps)||"[]").filter(([one])=>passes.includes(one));
    handed.push([pass,{user:user.id,given:given.map(({slug,workspace,name,mark})=>({slug,workspace,name,mark}))}]);
    sessionStorage.setItem(handedApps,JSON.stringify(handed));
    const body=JSON.stringify({pass,left:JSON.stringify(given)}),headers={authorization:"Bearer "+token,"content-type":"application/json"};
    await fetch(root+"` + addressHandoffAppsPath + `",{method:"POST",headers,body});
  };`

// addressHandoffAppsStayScript notes of whose there is something at the earlier
// address that didn't come with this tab. Whether it came by another, whose
// sign-in is the one that stands and which may still be putting it in, is looked
// for as it is said (shared-web/src/sendsFirstHere.ts leftNoted).
const addressHandoffAppsStayScript = `
  const appsStayAt=(where)=>{
    const stay=comes.filter(([,mark])=>!apps.came(mark));
    if(!where||!stay.length)return;
    const kept=read("leafen:left-at-earlier"),noted=kept?.from===where?kept:{from:where,users:[],over:[]};
    localStorage.setItem("leafen:left-at-earlier",JSON.stringify({...noted,apps:stay}));
  };`

// addressHandoffAppsTakeScript puts in what came with the passes, each
// account's to the account the server says the pass is.
const addressHandoffAppsTakeScript = `
  const taken=[];let backTo=from;
  for(const {pass,appsUnsent,from:earlier,session,heldSignIn} of came){
    const whose=session?.user.id||held().find(({sessionId})=>sessionId===heldSignIn)?.user.id;
    if(!appsUnsent||!whose)continue;
    const which=await within(Promise.resolve(appsUnsent).then(JSON.parse).then((given)=>apps.takes(whose,given)).catch(()=>[]),5000,[]);
    backTo=earlier;
    if(which.length)taken.push(pass+":"+which.join(","));
  }
  appsStayAt(backTo);
  if(taken.length)goesTo=backTo+"/#"+new URLSearchParams({"leafen-taken":taken.join("."),place:place.slice(location.origin.length)});`
