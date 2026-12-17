package dlp

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// The data types a condition names (matches_dlp_detector), by the names
// Google's Sensitive Data Protection gives them: numbers and texts with a
// shape of their own, told by that shape, by the check digits they carry and
// by the words written beside them. Nothing here guesses at a text's meaning.

// Likelihood is how sure a find is.
type Likelihood int

// The likelihoods, by Google's words.
const (
	VeryUnlikely Likelihood = iota + 1
	Unlikely
	Possible
	Likely
	VeryLikely
)

var likelihoods = map[string]Likelihood{"VERY_UNLIKELY": VeryUnlikely, "UNLIKELY": Unlikely, "POSSIBLE": Possible, "LIKELY": Likely, "VERY_LIKELY": VeryLikely}

func (likelihood Likelihood) String() string {
	for word, each := range likelihoods {
		if each == likelihood {
			return word
		}
	}
	return "LIKELIHOOD_UNSPECIFIED"
}

// MarshalText and UnmarshalText write one by its word, none as "".
func (likelihood Likelihood) MarshalText() ([]byte, error) {
	if likelihood == 0 {
		return nil, nil
	}
	return []byte(likelihood.String()), nil
}

func (likelihood *Likelihood) UnmarshalText(text []byte) error {
	found, known := likelihoods[string(text)]
	if !known && len(text) > 0 {
		return ErrCondition{"There is no likelihood " + string(text) + "."}
	}
	*likelihood = found
	return nil
}

// dataType is how one is found: its shape, what its characters must add up
// to (nil where they carry no check), how sure the shape alone makes a find,
// and the words that make it surer. A find whose check fails is none.
type dataType struct {
	shape *regexp.Regexp
	valid func(found string) bool
	alone Likelihood
	near  []string
}

// nearBy is how many characters before and after a find its words count in.
const nearBy = 60

func shape(of string) *regexp.Regexp { return regexp.MustCompile(of) }

var dataTypes = map[string]dataType{
	"CREDIT_CARD_NUMBER": {shape(`\b[2-6]\d{3}(?:[ -]?\d{4}){2}[ -]?\d{1,7}\b|\b3[47]\d{2}[ -]?\d{6}[ -]?\d{5}\b`), cardNumber, Likely,
		[]string{"card", "visa", "master", "amex", "카드", "cvc", "expir", "유효기간", "カード", "信用卡", "carte", "tarjeta"}},
	"EMAIL_ADDRESS":                {shape(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?)*\.[A-Za-z]{2,24}\b`), nil, VeryLikely, nil},
	"IP_ADDRESS":                   {shape(`\b\d{1,3}(?:\.\d{1,3}){3}\b|\b(?:[0-9A-Fa-f]{1,4}:){7}[0-9A-Fa-f]{1,4}\b`), addressNumber, Likely, []string{"ip", "host", "server", "주소", "서버"}},
	"IBAN_CODE":                    {shape(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,4})?\b`), iban, VeryLikely, []string{"iban", "bank", "konto", "은행"}},
	"PHONE_NUMBER":                 {shape(`(?:\+\d{1,3}[ .-]?|\b0)\d{1,3}[ .-]?\d{3,4}[ .-]?\d{4}\b`), nil, Possible, []string{"phone", "tel", "mobile", "cell", "fax", "전화", "휴대", "연락처", "핸드폰", "팩스", "電話", "电话", "tél", "telefon"}},
	"KOREA_RRN":                    {shape(`\b\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])[- ]?[0-9]\d{6}\b`), koreanResident, Likely, []string{"주민", "외국인등록", "resident registration", "rrn"}},
	"KOREA_PASSPORT":               {shape(`\b[MSRODG]\d{3}[A-Z0-9]\d{4}\b`), nil, Possible, []string{"여권", "passport"}},
	"KOREA_DRIVERS_LICENSE_NUMBER": {shape(`\b(?:1[1-9]|2[0-68])-\d{2}-\d{6}-\d{2}\b`), nil, Likely, []string{"면허", "license", "licence"}},
	"KOREA_BUSINESS_NUMBER":        {shape(`\b\d{3}-\d{2}-\d{5}\b`), koreanBusiness, Likely, []string{"사업자", "business registration"}},
	"US_SOCIAL_SECURITY_NUMBER":    {shape(`\b\d{3}-\d{2}-\d{4}\b|\b\d{3} \d{2} \d{4}\b`), usSocial, Likely, []string{"ssn", "social security", "사회보장"}},
	"US_INDIVIDUAL_TAXPAYER_IDENTIFICATION_NUMBER": {shape(`\b9\d{2}-(?:5\d|6[0-5]|7\d|8[0-8]|9[0-24-9])-\d{4}\b`), nil, Likely, []string{"itin", "taxpayer"}},
	"US_PASSPORT":                               {shape(`\b[A-Z]?\d{8,9}\b`), nil, VeryUnlikely, []string{"passport"}},
	"CANADA_SOCIAL_INSURANCE_NUMBER":            {shape(`\b[1-79]\d{2}[- ]\d{3}[- ]\d{3}\b`), luhn, Likely, []string{"sin", "social insurance", "assurance sociale"}},
	"UK_NATIONAL_INSURANCE_NUMBER":              {shape(`\b[A-CEGHJ-PR-TW-Z][A-CEGHJ-NPR-TW-Z] ?\d{2} ?\d{2} ?\d{2} ?[A-D]\b`), nil, Likely, []string{"national insurance", "nino", "ni number"}},
	"FRANCE_NIR":                                {shape(`\b[12] ?\d{2} ?(?:0[1-9]|1[0-2]|[2-9]\d) ?\d{2} ?\d{3} ?\d{3} ?\d{2}\b`), frenchSocial, VeryLikely, []string{"sécurité sociale", "nir", "insee"}},
	"SPAIN_NIF_NUMBER":                          {shape(`\b\d{8}-?[A-HJ-NP-TV-Z]\b`), spanishID, Likely, []string{"nif", "dni", "identidad"}},
	"BRAZIL_CPF_NUMBER":                         {shape(`\b\d{3}\.\d{3}\.\d{3}-\d{2}\b`), brazilian, VeryLikely, []string{"cpf", "cadastro"}},
	"INDIA_AADHAAR_INDIVIDUAL":                  {shape(`\b[2-9]\d{3} ?\d{4} ?\d{4}\b`), verhoeff, Possible, []string{"aadhaar", "uidai", "आधार"}},
	"JAPAN_INDIVIDUAL_NUMBER":                   {shape(`\b\d{4}[ -]?\d{4}[ -]?\d{4}\b`), myNumber, Possible, []string{"マイナンバー", "個人番号", "my number"}},
	"CHINA_RESIDENT_ID_NUMBER":                  {shape(`\b[1-9]\d{5}(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]\b`), chineseResident, VeryLikely, []string{"身份证", "resident id", "公民身份"}},
	"SINGAPORE_NATIONAL_REGISTRATION_ID_NUMBER": {shape(`\b[STFGM]\d{7}[A-Z]\b`), singaporean, VeryLikely, []string{"nric", "fin"}},
	"AUSTRALIA_TAX_FILE_NUMBER":                 {shape(`\b\d{3} \d{3} \d{3}\b`), australianTax, Likely, []string{"tfn", "tax file"}},
	"AWS_CREDENTIALS":                           {shape(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), nil, VeryLikely, nil},
	"GCP_API_KEY":                               {shape(`\bAIza[0-9A-Za-z_-]{35}`), nil, VeryLikely, nil},
	"JSON_WEB_TOKEN":                            {shape(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{16,}`), nil, VeryLikely, nil},
	"AUTH_TOKEN":                                {shape(`\b(?:gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{60,}|xox[abprs]-[A-Za-z0-9-]{10,}|sk-[A-Za-z0-9_-]{32,})`), nil, VeryLikely, nil},
	"ENCRYPTION_KEY":                            {shape(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----`), nil, VeryLikely, nil},
}

// DataTypes are the names of the data types, in order.
func DataTypes() []string {
	names := make([]string, 0, len(dataTypes))
	for name := range dataTypes {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// finds are the places of a text a data type is found in, at least as surely
// as asked, that count.
func (kind dataType) finds(text string, sure Likelihood, most int, counts func(from, to int) bool) []string {
	var found []string
	for _, at := range kind.shape.FindAllStringIndex(text, -1) {
		one := text[at[0]:at[1]]
		if partOfMore(text, at[0], at[1]) || kind.valid != nil && !kind.valid(one) {
			continue
		}
		likelihood := kind.alone
		if likelihood < VeryLikely && beside(text, at[0], at[1], kind.near) {
			likelihood = min(VeryLikely, max(likelihood+1, Likely))
		}
		if likelihood < sure || !counts(at[0], at[1]) {
			continue
		}
		if found = append(found, one); len(found) == most {
			break
		}
	}
	return found
}

// partOfMore says whether a number goes on past what was found of it, in the
// same hand: 1234 5678 9012 in a card's 1234 5678 9012 3456.
func partOfMore(text string, from, to int) bool {
	one := text[from:to]
	digit := func(at int) bool { return at >= 0 && at < len(text) && text[at] >= '0' && text[at] <= '9' }
	between := func(at int) bool {
		return at >= 0 && at < len(text) && (text[at] == ' ' || text[at] == '-') && strings.IndexByte(one, text[at]) >= 0
	}
	return digit(from) && between(from-1) && digit(from-2) || digit(to-1) && between(to) && digit(to+1)
}

// beside says whether one of some words is written near a find.
func beside(text string, from, to int, words []string) bool {
	if len(words) == 0 {
		return false
	}
	around := strings.ToLower(strings.ToValidUTF8(text[max(0, from-nearBy*3):from]+" "+text[to:min(len(text), to+nearBy*3)], ""))
	return slices.ContainsFunc(words, func(word string) bool { return strings.Contains(around, word) })
}

// digits are the digits of a text, as numbers.
func digits(text string) []int {
	numbers := make([]int, 0, len(text))
	for _, each := range text {
		if each >= '0' && each <= '9' {
			numbers = append(numbers, int(each-'0'))
		}
	}
	return numbers
}

// weighed is the sum of numbers, each by its weight.
func weighed(numbers []int, weights ...int) int {
	sum := 0
	for at, weight := range weights {
		sum += numbers[at] * weight
	}
	return sum
}

func luhn(text string) bool {
	numbers, sum := digits(text), 0
	for at := range numbers {
		each := numbers[len(numbers)-1-at]
		if at%2 == 1 {
			if each *= 2; each > 9 {
				each -= 9
			}
		}
		sum += each
	}
	return len(numbers) > 0 && sum%10 == 0 && slices.Max(numbers) > 0
}

func cardNumber(text string) bool {
	length := len(digits(text))
	return length >= 13 && length <= 19 && luhn(text)
}

func addressNumber(text string) bool {
	_, err := netip.ParseAddr(text)
	return err == nil
}

func iban(text string) bool {
	text = strings.ReplaceAll(text, " ", "")
	if len(text) < 15 || len(text) > 34 {
		return false
	}
	rest := 0
	for _, each := range text[4:] + text[:4] {
		switch {
		case each >= '0' && each <= '9':
			rest = (rest*10 + int(each-'0')) % 97
		default:
			rest = (rest*100 + int(each-'A') + 10) % 97
		}
	}
	return rest == 1
}

// koreanResident takes a resident or foreigner registration number: until
// October 2020 its last digit checks the others, and since then it is as
// random as the five before it, so a number that fails the check is still one
// for someone born or registered from then on.
func koreanResident(text string) bool {
	numbers := digits(text)
	if len(numbers) != 13 || numbers[6] > 8 && numbers[6] != 9 {
		return false
	}
	sum := weighed(numbers, 2, 3, 4, 5, 6, 7, 8, 9, 2, 3, 4, 5)
	check := (11 - sum%11) % 10
	if numbers[6] >= 5 && numbers[6] <= 8 {
		check = (check + 2) % 10
	}
	young := (numbers[6] == 3 || numbers[6] == 4 || numbers[6] == 7 || numbers[6] == 8) && numbers[0]*10+numbers[1] >= 20
	return numbers[12] == check || young || numbers[6] >= 5 && numbers[6] <= 8
}

func koreanBusiness(text string) bool {
	numbers := digits(text)
	sum := weighed(numbers, 1, 3, 7, 1, 3, 7, 1, 3, 5) + numbers[8]*5/10
	return (10-sum%10)%10 == numbers[9]
}

func usSocial(text string) bool {
	numbers := digits(text)
	area := numbers[0]*100 + numbers[1]*10 + numbers[2]
	return area != 0 && area != 666 && area < 900 && numbers[3]+numbers[4] > 0 && numbers[5]+numbers[6]+numbers[7]+numbers[8] > 0
}

func frenchSocial(text string) bool {
	numbers := digits(text)
	if len(numbers) != 15 {
		return false
	}
	whole := 0
	for _, each := range numbers[:13] {
		whole = whole*10 + each
	}
	return 97-whole%97 == numbers[13]*10+numbers[14]
}

func spanishID(text string) bool {
	whole := 0
	for _, each := range digits(text) {
		whole = whole*10 + each
	}
	return "TRWAGMYFPDXBNJZSQVHLCKE"[whole%23] == text[len(text)-1]
}

func brazilian(text string) bool {
	numbers := digits(text)
	if slices.Max(numbers) == slices.Min(numbers) {
		return false
	}
	check := func(sum int) int {
		if rest := sum % 11; rest >= 2 {
			return 11 - rest
		}
		return 0
	}
	return check(weighed(numbers, 10, 9, 8, 7, 6, 5, 4, 3, 2)) == numbers[9] && check(weighed(numbers, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2)) == numbers[10]
}

func myNumber(text string) bool {
	numbers := digits(text)
	rest := weighed(numbers, 6, 5, 4, 3, 2, 7, 6, 5, 4, 3, 2) % 11
	check := 0
	if rest > 1 {
		check = 11 - rest
	}
	return check == numbers[11] && slices.Max(numbers) > 0
}

func chineseResident(text string) bool {
	sum := weighed(digits(text[:17]), 7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2)
	return "10X98765432"[sum%11] == strings.ToUpper(text)[17]
}

func singaporean(text string) bool {
	sum := weighed(digits(text), 2, 7, 6, 5, 4, 3, 2)
	last := text[len(text)-1]
	switch text[0] {
	case 'S', 'T':
		if text[0] == 'T' {
			sum += 4
		}
		return "JZIHGFEDCBA"[sum%11] == last
	case 'F', 'G':
		if text[0] == 'G' {
			sum += 4
		}
		return "XWUTRQPNMLK"[sum%11] == last
	}
	return "XWUTRQPNJLK"[(sum+3)%11] == last
}

func australianTax(text string) bool {
	numbers := digits(text)
	return weighed(numbers, 1, 4, 3, 7, 5, 8, 6, 9, 10)%11 == 0 && slices.Max(numbers) > 0
}

func verhoeff(text string) bool {
	times := [10][10]int{{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, {1, 2, 3, 4, 0, 6, 7, 8, 9, 5}, {2, 3, 4, 0, 1, 7, 8, 9, 5, 6}, {3, 4, 0, 1, 2, 8, 9, 5, 6, 7}, {4, 0, 1, 2, 3, 9, 5, 6, 7, 8},
		{5, 9, 8, 7, 6, 0, 4, 3, 2, 1}, {6, 5, 9, 8, 7, 1, 0, 4, 3, 2}, {7, 6, 5, 9, 8, 2, 1, 0, 4, 3}, {8, 7, 6, 5, 9, 3, 2, 1, 0, 4}, {9, 8, 7, 6, 5, 4, 3, 2, 1, 0}}
	turned := [8][10]int{{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, {1, 5, 7, 6, 2, 8, 3, 0, 9, 4}}
	for at := 2; at < 8; at++ {
		for digit := range 10 {
			turned[at][digit] = turned[at-1][turned[1][digit]]
		}
	}
	numbers, check := digits(text), 0
	for at := range numbers {
		check = times[check][turned[at%8][numbers[len(numbers)-1-at]]]
	}
	return check == 0
}
