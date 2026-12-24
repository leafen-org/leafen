package platform

import (
	"strconv"

	"leafen.org/leafen/internal/tryapps"
)

// An app's screen asks the browser for the time: on a server started to try
// apps it is told the apps' (now.go), as its worker is, by a script that runs
// before the app's own. Date stands in for the browser's own with another now,
// and is it in all else. The time is as it was when the page loaded: one moved
// since is read as the screen is loaded again.
const screenClockScript = `(function(ahead){if(!ahead)return;var own=Date,now=function(){return own.now()+ahead};
var ours=new Proxy(own,{construct:function(of,given,by){return Reflect.construct(of,given.length?given:[now()],by===ours?of:by)},
apply:function(){return new own(now()).toString()},get:function(of,name){return name==="now"?now:Reflect.get(of,name)}});
own.prototype.constructor=ours;window.Date=ours})(`

// screenClock is that script, none on any other server.
func screenClock() []byte {
	here := tryapps.Here()
	if here == nil {
		return nil
	}
	return []byte(screenClockScript + strconv.FormatInt(here.Ahead().Milliseconds(), 10) + ");\n")
}
