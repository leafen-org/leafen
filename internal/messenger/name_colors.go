package messenger

// nameColors are the colors a person's name may have, by the screens' names
// (messenger-web/src/nameColors.ts) — red, orange, amber, lime, green, teal,
// cyan, blue, indigo, violet, pink, rose —, each as it is on a light ground
// (its palettes.css): what an app that draws names is told, one color
// whichever ground it draws on. messenger-web/scripts/check-colors.mjs keeps
// the two in step.
var nameColors = [...]string{"c42830", "c45a0a", "966e00", "50780a", "148246", "007870", "006ea0", "1e5ac8", "5046c8", "783cc8", "b42882", "aa1e50"}

// nameColor is a person's color, by their ID, as the screens reckon it.
func nameColor(id string) string {
	var sum uint32
	for _, char := range []byte(id) {
		sum = sum*31 + uint32(char)
	}
	return nameColors[sum%uint32(len(nameColors))]
}
