package v3

import "encoding/json"

// What the Labels API takes to make and change a label, in its own shapes.

// policyInput is a disabledPolicy as the API takes it.
type policyInput struct {
	HideInSearch bool `json:"hideInSearch"`
	ShowInApply  bool `json:"showInApply"`
}

type listInput struct {
	ListOptions *struct {
		MaxEntries int `json:"maxEntries"`
	} `json:"listOptions"`
	Choices []choiceInput `json:"choices"`
}

type choiceInput struct {
	Properties choiceProperties `json:"properties"`
}

type choiceProperties struct {
	Name        string      `json:"displayName"`
	Description string      `json:"description"`
	Before      string      `json:"insertBeforeChoice"`
	Badge       *badgeInput `json:"badgeConfig"`
}

type badgeInput struct {
	Color struct {
		Red   float64 `json:"red"`
		Green float64 `json:"green"`
		Blue  float64 `json:"blue"`
	} `json:"color"`
	Priority json.Number `json:"priorityOverride"`
}

type fieldProperties struct {
	Name     string `json:"displayName"`
	Required bool   `json:"required"`
	Before   string `json:"insertBeforeField"`
}

// kindInput is a field's type, exactly one of which a field has.
type kindInput struct {
	Text    *struct{} `json:"textOptions"`
	Integer *struct{} `json:"integerOptions"`
	Date    *struct {
		Format string `json:"dateFormatType"`
	} `json:"dateOptions"`
	Selection *listInput `json:"selectionOptions"`
	User      *listInput `json:"userOptions"`
}

type fieldInput struct {
	Properties fieldProperties `json:"properties"`
	kindInput
}

type labelProperties struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// appsInput is an enabledAppSettings: the apps a label can be used in.
type appsInput struct {
	Apps []struct {
		App string `json:"app"`
	} `json:"enabledApps"`
}

// drive says whether Drive is among them.
func (apps appsInput) drive() bool {
	for _, one := range apps.Apps {
		if one.App == "DRIVE" {
			return true
		}
	}
	return false
}

// deltaRequest is one of a delta's changes, of which it names one.
type deltaRequest struct {
	UpdateLabel *struct {
		Mask       string          `json:"updateMask"`
		Properties labelProperties `json:"properties"`
		LearnMore  *string         `json:"learnMoreUri"`
	} `json:"updateLabel"`
	CreateField *struct {
		Field fieldInput `json:"field"`
	} `json:"createField"`
	UpdateField *struct {
		ID         string          `json:"id"`
		Mask       string          `json:"updateMask"`
		Properties fieldProperties `json:"properties"`
	} `json:"updateField"`
	UpdateFieldType *struct {
		ID string `json:"id"`
		kindInput
	} `json:"updateFieldType"`
	EnableField *struct {
		ID string `json:"id"`
	} `json:"enableField"`
	DisableField *struct {
		ID     string      `json:"id"`
		Policy policyInput `json:"disabledPolicy"`
	} `json:"disableField"`
	DeleteField *struct {
		ID string `json:"id"`
	} `json:"deleteField"`
	CreateChoice *struct {
		FieldID string      `json:"fieldId"`
		Choice  choiceInput `json:"choice"`
	} `json:"createSelectionChoice"`
	UpdateChoice *struct {
		FieldID    string           `json:"fieldId"`
		ID         string           `json:"id"`
		Mask       string           `json:"updateMask"`
		Properties choiceProperties `json:"properties"`
	} `json:"updateSelectionChoiceProperties"`
	EnableChoice *struct {
		FieldID string `json:"fieldId"`
		ID      string `json:"id"`
	} `json:"enableSelectionChoice"`
	DisableChoice *struct {
		FieldID string      `json:"fieldId"`
		ID      string      `json:"id"`
		Policy  policyInput `json:"disabledPolicy"`
	} `json:"disableSelectionChoice"`
	DeleteChoice *struct {
		FieldID string `json:"fieldId"`
		ID      string `json:"id"`
	} `json:"deleteSelectionChoice"`
}
