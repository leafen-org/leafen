package app

import (
	"encoding/json"
	"slices"
	"unicode/utf16"
)

// A view keeps no order of its properties until one is set through it, and
// lists its title first and the rest by name meanwhile; once set, the listed
// ones keep their places and those made since elsewhere follow them by name,
// in views of every layout. The
// view whose screen made a property lists it last, its order set then
// (web/src/components/database/viewPropertyMade.ts); a property the API or an
// agent makes is listed by no view and follows by name. The screen's rule is
// web/src/components/database/viewPropertyOrder.ts.

// databaseViewPropertyNamesCompare orders two property names as views do:
// by their UTF-16 code units, case and accents as they are, so
// "10" < "2a" < "9" < "Banana" < "_x" < "apple" < "Éclair" < "가" < "😀" <
// "Ａ".
func databaseViewPropertyNamesCompare(left, right string) int {
	a, b := utf16.Encode([]rune(left)), utf16.Encode([]rune(right))
	return slices.Compare(a, b)
}

// databaseViewDefaultOrder sorts properties as a view without an order of its
// own lists them: the title first, then by name, those of one name as they
// came, and an Owner made with a Verification right after it
// (databaseViewOwnersAfterVerifications).
func databaseViewDefaultOrder[Property any](
	properties []Property, name func(Property) string, title func(Property) bool, pair databaseViewPair[Property],
) []Property {
	sorted := slices.Clone(properties)
	slices.SortStableFunc(sorted, func(left, right Property) int {
		if leftTitle, rightTitle := title(left), title(right); leftTitle != rightTitle {
			if leftTitle {
				return -1
			}
			return 1
		}
		return databaseViewPropertyNamesCompare(name(left), name(right))
	})
	return databaseViewOwnersAfterVerifications(sorted, pair)
}

// databaseViewPair tells a view's order a property's ID and, for a
// Verification, the Owner it names ("" for any other).
type databaseViewPair[Property any] struct {
	id, owner func(Property) string
}

// databaseViewOwnersAfterVerifications puts the Owner made with a
// Verification — the one the Verification names (ownerPropertyId) — right
// after it, where the order would put it by name ("Owner" before
// "Verification", or before "인증") — a new Verification's Owner at its
// right in every view. A wiki's own pair, made Owner first, names none and
// keeps its
// order. The screen's rule is web/src/components/database/viewPropertyOrder.ts.
func databaseViewOwnersAfterVerifications[Property any](ordered []Property, pair databaseViewPair[Property]) []Property {
	if pair.id == nil || pair.owner == nil {
		return ordered
	}
	present := map[string]bool{}
	for _, property := range ordered {
		present[pair.id(property)] = true
	}
	follows := map[string]bool{}
	for _, property := range ordered {
		if owner := pair.owner(property); owner != "" && owner != pair.id(property) && present[owner] {
			follows[owner] = true
		}
	}
	if len(follows) == 0 {
		return ordered
	}
	byID := map[string]Property{}
	for _, property := range ordered {
		byID[pair.id(property)] = property
	}
	result := make([]Property, 0, len(ordered))
	for _, property := range ordered {
		if follows[pair.id(property)] {
			continue
		}
		result = append(result, property)
		if owner := pair.owner(property); owner != "" && follows[owner] {
			result = append(result, byID[owner])
			delete(follows, owner)
		}
	}
	return result
}

// viewOrdered is the scope's properties in a view's default order.
func (scope notionViewFilterScope) viewOrdered() []notionViewProperty {
	return databaseViewDefaultOrder(scope.ordered,
		func(property notionViewProperty) string { return property.Name },
		func(property notionViewProperty) bool { return property.OfficialType == notionTitlePropertyID },
		databaseViewPair[notionViewProperty]{
			id:    func(property notionViewProperty) string { return property.ID },
			owner: func(property notionViewProperty) string { return property.VerificationOwner },
		})
}

// databaseViewRawConfigOwner is databaseViewConfigOwner of settings as stored.
func databaseViewRawConfigOwner(kind, raw string) string {
	config := map[string]any{}
	if kind != graphValueTypeVerification || json.Unmarshal([]byte(raw), &config) != nil {
		return ""
	}
	return databaseViewConfigOwner(kind, config)
}

// databaseViewConfigOwner is, for a Verification, the Owner its settings
// name ("" for any other property); a view's order reads it from
// notionViewProperty.VerificationOwner.
func databaseViewConfigOwner(kind string, config map[string]any) string {
	if kind != graphValueTypeVerification {
		return ""
	}
	owner, _ := config["ownerPropertyId"].(string)
	return owner
}
