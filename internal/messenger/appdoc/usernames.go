package appdoc

import (
	"strings"
	"unicode"
)

// A bot's username is made of its display name, as Slack makes its "Default
// Name" (App Home) and the name its answers call the bot by (users.info,
// auth.test): in lower case, of the letters and digits alone — every other
// mark, the underscore too, left out —, each run of spaces between words one
// underscore, and no longer than a username may be. A display name that makes
// no username at all is refused, as is one with a mark Slack's display names
// may not have. Slack also refuses one whose letters aren't Latin; here a bot
// may be named in any script people write in, as the messenger always let it,
// the marks its letters carry (Hindi's and Thai's vowels) with them.

// MostUsername is how long a bot's username is at most: what its display
// name makes past it is cut off.
const MostUsername = 21

// allowedInBotName are the marks a bot's display name may have besides
// letters, digits and spaces: any other (!, @, #, :, ? and the like) is
// refused.
const allowedInBotName = "_.-',;/()[]{}"

// inWord says whether a character is of a word: a letter, a mark a letter
// carries or a digit.
func inWord(letter rune) bool {
	return unicode.IsLetter(letter) || unicode.IsMark(letter) || unicode.IsDigit(letter)
}

// joins says whether a character only says how the letters beside it are
// joined, as Persian and Indian scripts write inside a word.
func joins(letter rune) bool { return letter == '\u200c' || letter == '\u200d' }

// Username is the username a bot's display name makes.
func Username(display string) string {
	words := strings.Fields(strings.Map(func(letter rune) rune {
		switch {
		case inWord(letter):
			return unicode.ToLower(letter)
		case unicode.IsSpace(letter):
			return ' '
		}
		return -1
	}, display))
	name := []rune(strings.Join(words, "_"))
	if len(name) > MostUsername {
		name = name[:MostUsername]
	}
	return string(name)
}

// botNameProblems are what is wrong with a bot's display name, in Slack's
// words: the username it makes, and the name itself.
func botNameProblems(display string) []string {
	problems := []string{}
	name := Username(display)
	if name == "" {
		problems = append(problems, "The display_name cannot be converted to a username: ``")
	}
	odd := strings.IndexFunc(display, func(letter rune) bool {
		return !inWord(letter) && !joins(letter) && !unicode.IsSpace(letter) && !strings.ContainsRune(allowedInBotName, letter)
	}) >= 0
	if odd || name == "" {
		problems = append(problems, "The display_name is invalid: `"+display+"`")
	}
	return problems
}
