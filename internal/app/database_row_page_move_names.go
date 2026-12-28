package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A moved row's value goes to the target property of its type whose name is
// its property's name, or that name with a number after it: a number "Num"
// moving into a database whose "Num" is text goes to a number "Num 1" the
// move adds, a second row's "Num" to that same "Num 1", and back home
// "Num 1" goes to "Num" again, as edited meanwhile; "Q 2" goes to a "Q",
// and "Cost" to the only number "Cost 1" there is. Where several fit, the
// property named as the value's own comes first, then the first by
// position, so the numbered properties a template repeats ("Phase 1",
// "Phase 2") neither swap nor meet in one, and each target property takes
// one source property's values. A value the target has no property for brings its property along
// (databaseRowPageMoveAddedProperty).

// databaseRowPageMoveBaseName is a property's name as a move compares it,
// without the number a name taken by another type was given.
func databaseRowPageMoveBaseName(name string) string {
	return normalizedDatabaseRowPagePropertyName(databaseRowPageMoveNameStem(name))
}

// databaseRowPageMoveNameStem is the name without a number set after it by a
// space, or the name itself.
func databaseRowPageMoveNameStem(name string) string {
	name = strings.TrimSpace(name)
	space := strings.LastIndexByte(name, ' ')
	if space <= 0 || strings.TrimSpace(name[:space]) == "" {
		return name
	}
	if _, err := strconv.ParseUint(name[space+1:], 10, 32); err != nil {
		return name
	}
	return strings.TrimSpace(name[:space])
}

// databaseRowPageMoveTargets chooses the target property for each source
// property but the title: for one the move being undone made (made), the
// property it was made of, whatever either is named by now, while it takes the
// value as it is; then one of its very name, then those whose names read the
// same.
func databaseRowPageMoveTargets(
	sources, targets []databaseRowPageProperty, sourceTitleID, targetTitleID string, made *databaseRowPageMoveMade,
) map[string]databaseRowPageProperty {
	chosen := map[string]databaseRowPageProperty{}
	taken := map[string]struct{}{}
	if made != nil {
		for _, property := range made.Properties {
			source := slices.IndexFunc(sources, func(source databaseRowPageProperty) bool { return source.ID == property.ID })
			target := slices.IndexFunc(targets, func(target databaseRowPageProperty) bool { return target.ID == property.From })
			if source >= 0 && target >= 0 && graphValueTypesShareRepresentation(sources[source].Type, targets[target].Type) {
				chosen[property.ID], taken[property.From] = targets[target], struct{}{}
			}
		}
	}
	for _, matches := range []func(source, target databaseRowPageProperty) bool{
		func(source, target databaseRowPageProperty) bool { return source.Name == target.Name },
		func(source, target databaseRowPageProperty) bool {
			return normalizedDatabaseRowPagePropertyName(source.Name) == normalizedDatabaseRowPagePropertyName(target.Name)
		},
		func(source, target databaseRowPageProperty) bool {
			return databaseRowPageMoveBaseName(source.Name) == databaseRowPageMoveBaseName(target.Name)
		},
	} {
		for _, source := range sources {
			if _, done := chosen[source.ID]; done || source.ID == sourceTitleID {
				continue
			}
			if _, uncarried := databaseRowPageMoveUncarriedTypes[source.Type]; uncarried {
				continue
			}
			for _, target := range targets {
				if _, used := taken[target.ID]; used || target.ID == targetTitleID ||
					target.Type != source.Type || !matches(source, target) {
					continue
				}
				chosen[source.ID], taken[target.ID] = target, struct{}{}
				break
			}
		}
	}
	return chosen
}

// databaseRowPageMoveAddedName is the name the target gives a property it
// takes on: its own, or, when the target has that name, the name with the
// first number after it the target lacks ("Score" coming where "Score" and
// "Score 1" are taken becomes "Score 2").
func databaseRowPageMoveAddedName(name string, targets []databaseRowPageProperty) string {
	names := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		names[normalizedDatabaseRowPagePropertyName(target.Name)] = struct{}{}
	}
	if _, taken := names[normalizedDatabaseRowPagePropertyName(name)]; !taken {
		return name
	}
	stem := databaseRowPageMoveNameStem(name)
	for number := 1; ; number++ {
		candidate := stem + " " + strconv.Itoa(number)
		if _, taken := names[normalizedDatabaseRowPagePropertyName(candidate)]; !taken {
			return candidate
		}
	}
}

// databaseRowPageMoveAddedProperty is the property a target takes on for a
// value it has nowhere to hold: the source's own, under a name of its own
// there (databaseRowPageMoveAddedName) and an ID made from the target and the
// source property, after the target's last. A relation adds none: it waits
// for the row's return (database_row_page_move_kept.go). The ID is one no
// property has yet, though the one made before may be another's now, renamed
// or in the trash, which the value would otherwise land in.
func databaseRowPageMoveAddedProperty(
	app core.App,
	source databaseRowPageProperty,
	targets []databaseRowPageProperty,
	targetDataSourceID string,
) (*graphProperty, error) {
	if source.Type == graphValueTypeRelation || source.Type == graphValueTypeTitle {
		return nil, nil
	}
	tail := ""
	for _, target := range targets {
		if target.Position > tail {
			tail = target.Position
		}
	}
	position, err := databasePositionAfter(tail)
	if err != nil {
		return nil, err
	}
	config := json.RawMessage(source.Config)
	if !json.Valid(config) {
		config = json.RawMessage(`{}`)
	}
	seed := "leafen:moved-property\x00" + targetDataSourceID + "\x00" + source.ID
	id := ""
	for attempt := 0; id == ""; attempt++ {
		if attempt > 0 {
			seed += "\x00again"
		}
		digest := sha256.Sum256([]byte(seed))
		id = "m" + hex.EncodeToString(digest[:])[:14]
		var used int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": id}).Row(&used); err != nil {
			return nil, err
		}
		if used > 0 {
			id = ""
		}
	}
	return &graphProperty{
		ID: id, DataSourceID: targetDataSourceID, Type: source.Type,
		Name: databaseRowPageMoveAddedName(source.Name, targets), Position: position, Config: config,
	}, nil
}
