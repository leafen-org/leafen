package platform

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Some parts of a manifest hold others that open something of their own:
// rooms hold the connections their screens keep straight to each other, and
// people with no account hold the app's own address, what they may do and what
// they put in. Each has its own line and its own press, so opening the part
// they are in opens none of them, and that part counts as open whatever stands
// shut within it. A part is opened in one place (opened.open), whichever press
// asked for it. One is in another by its name, or as doorsBeside says.

// doorsBeside are the parts that open something only while another is open, and
// stand beside that one in the manifest: written in it they would change its
// shape, and an app that had it would lose it till the administrator came.
var doorsBeside = map[string]string{"network.webHttp": "network.web", emailsDoor: "network.relay"}

// errAroundShut is a part that can't be opened while the one it is in is shut.
var errAroundShut = errors.New("the part it is in is shut")

// doorsIn are the parts that open something of their own within one, by name.
func doorsIn(name string) []string {
	within := []string{}
	for _, each := range doors {
		if strings.HasPrefix(each.name, name+".") || doorsBeside[each.name] == name {
			within = append(within, each.name)
		}
	}
	return within
}

// doorAround is the part one is in that opens something itself, false for none.
func doorAround(name string) (door, bool) {
	if around, beside := doorsBeside[name]; beside {
		return doorNamed(around)
	}
	at := strings.LastIndex(name, ".")
	if at < 0 {
		return door{}, false
	}
	return doorNamed(name[:at])
}

// besides is what a part asks beside the parts within it that open something of their own.
func besides(tree map[string]any, name string) any {
	copied := copyParts(tree)
	for _, within := range doorsIn(name) {
		_ = takePart(copied, within)
	}
	return partNamed(copied, name)
}

func copyParts(tree map[string]any) map[string]any {
	raw, _ := json.Marshal(tree)
	copied := map[string]any{}
	_ = json.Unmarshal(raw, &copied)
	return copied
}

// open opens a part as a version asks it, all but the parts within it that
// open something of their own: each of those stays as it stands, open as wide
// as it was let or shut, for a press of its own. One within a part that is
// shut isn't opened: it would let in what that part is shut for.
func (is *opened) open(asks map[string]any, name string) error {
	if around, held := doorAround(name); held && partNamed(is.parts, around.name) == nil {
		return errAroundShut
	}
	whole := copyParts(asks)
	for _, within := range doorsIn(name) {
		if takePart(whole, within) != nil {
			putPart(whole, is.parts, within)
		}
	}
	putPart(is.parts, whole, name)
	is.closed = slices.DeleteFunc(slices.Clone(is.closed), func(each string) bool { return each == name })
	return nil
}

// shut closes a part as the administrator says, and with it each part within
// it: opened again, it opens none of them till they are opened themselves.
func (is *opened) shut(asks map[string]any, name string) {
	for _, each := range append([]string{name}, doorsIn(name)...) {
		if !hasPart(asks, each) {
			continue
		}
		_ = takePart(is.parts, each)
		if !slices.Contains(is.closed, each) {
			is.closed = append(slices.Clone(is.closed), each)
		}
	}
}

// keptShut says the administrator said not to open a part, or the one it is in.
func (is opened) keptShut(name string) bool {
	around, within := doorAround(name)
	return slices.Contains(is.closed, name) || within && slices.Contains(is.closed, around.name)
}

// opens says a part is open as wide as a version asks it, whatever stands shut
// within it. One that counts for nothing (freeParts) is open wherever what it is in is.
func (is opened) opens(asks map[string]any, name string) bool {
	return !hasPart(asks, name) || hasPart(is.parts, name) && asksWithin(besides(asks, name), besides(is.parts, name))
}

// hasPart says a tree has a part by its name, a name in a list among them.
func hasPart(tree map[string]any, name string) bool {
	held := partNamed(tree, name)
	return held != nil && held != false
}
