package v3

// What the Labels API takes to make and change a label is written in
// contracts/drive-labels-wire.json; here is how it is read.

// kindInput is a field's type as a new field or a change of its type gives
// it, exactly one of which a field has.
type kindInput struct {
	Text, Integer   *struct{}
	Date            *labelDateOptionsInputWire
	Selection, User *labelListInputWire
}

func (given labelFieldInputWire) kind() kindInput {
	return kindInput{Text: given.Text, Integer: given.Integer, Date: given.Date, Selection: given.Selection, User: given.User}
}

func (given labelUpdateFieldTypeWire) kind() kindInput {
	return kindInput{Text: given.Text, Integer: given.Integer, Date: given.Date, Selection: given.Selection, User: given.User}
}

// drive says whether Drive is among the apps a label can be used in.
func (apps labelEnabledAppSettingsWire) drive() bool {
	for _, one := range apps.EnabledApps {
		if one.App == "DRIVE" {
			return true
		}
	}
	return false
}
