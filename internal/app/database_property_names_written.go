package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A property closed to someone (database_property_access.go) isn't there for
// them. What they write by a property's name finds it no more than one the
// data source doesn't have, in the same words: refused as a property they
// can't change, its name was told to whoever guessed it. Its name stays taken
// all the same (database_property_names.go): a property they make, rename or
// bring in a CSV by it takes the first free number after it, and an API's or
// an agent's answer gives the name it took without saying what took theirs.

// propertiesNamedTo are the properties there for someone, by their names, and
// those closed to them; every one is there for the server itself ("").
func propertiesNamedTo[T any](app core.App, principalID string, properties []T, id func(T) string) ([]T, []T, error) {
	if ruled, err := anyPropertyAccessRule(app); err != nil || !ruled || principalID == "" {
		return properties, nil, err
	}
	named, closed, sight := make([]T, 0, len(properties)), []T{}, newDatabaseValueSight(app, principalID)
	for _, property := range properties {
		if shown, err := sight.property(id(property)); err != nil {
			return nil, nil, err
		} else if shown.Named {
			named = append(named, property)
		} else {
			closed = append(closed, property)
		}
	}
	return named, closed, nil
}
