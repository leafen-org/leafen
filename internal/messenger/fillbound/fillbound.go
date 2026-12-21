// Package fillbound bounds what is made as values are put in the places
// that name them: a workflow's words and messages, an app's inputs and
// filters, a canvas made from a template. A place may name a value any
// number of times, so what one filling makes is counted as it is made, and
// it stops at Most: nothing that large is sent or kept, and the memory all
// the server's services share isn't spent on it first.
package fillbound

import "errors"

// Most is the most bytes one filling makes: four times what a workflow's
// definition, an app's manifest or a webhook's body may be, far past what
// anything meant to be sent or kept comes to.
const Most = 4 << 20

// ErrTooLong is a filling stopped at Most.
var ErrTooLong = errors.New("values_too_long")

// Budget counts what one filling makes; its zero value has made nothing.
type Budget struct{ made int }

// Take counts n bytes more made: false once all made passes Most, and from
// then on.
func (budget *Budget) Take(n int) bool {
	if budget.made <= Most {
		budget.made += n
	}
	return budget.made <= Most
}

// Over says whether what was made passed Most.
func (budget *Budget) Over() bool { return budget.made > Most }
