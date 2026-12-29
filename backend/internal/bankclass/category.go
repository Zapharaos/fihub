package bankclass

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
)

// mccRanges maps the merchant category codes (ISO 18245) to the default categories; the first match wins
var mccRanges = []struct {
	from, to int
	key      string
}{
	{1520, 1799, "housing"}, // contractors
	{3000, 3999, "travel"},  // airlines, car rental, hotels
	{4111, 4131, "transport"},
	{4411, 4411, "travel"},
	{4511, 4511, "travel"},
	{4722, 4722, "travel"},
	{4784, 4789, "transport"},
	{4812, 4816, "utilities"},
	{4899, 4900, "utilities"},
	{5200, 5261, "housing"},
	{5300, 5300, "groceries"},
	{5309, 5399, "shopping"},
	{5411, 5499, "groceries"},
	{5511, 5599, "transport"},
	{5611, 5699, "shopping"},
	{5712, 5722, "housing"},
	{5732, 5734, "shopping"},
	{5735, 5735, "leisure"},
	{5811, 5814, "dining"},
	{5815, 5818, "leisure"},
	{5912, 5912, "health"},
	{5940, 5942, "leisure"},
	{5945, 5946, "leisure"},
	{5960, 5960, "insurance"},
	{5975, 5976, "health"},
	{5931, 5999, "shopping"},
	{6010, 6011, "cash"},
	{6211, 6211, models.SpendingInvestmentsKey},
	{6300, 6300, "insurance"},
	{6513, 6513, "housing"},
	{7011, 7033, "travel"},
	{7512, 7519, "travel"},
	{7523, 7549, "transport"},
	{7829, 7999, "leisure"},
	{8011, 8099, "health"},
	{8211, 8351, "education"},
	{9211, 9399, "taxes"},
}

// mccKey returns the default category of a merchant category code (empty: none)
func mccKey(mcc string) string {
	code, err := strconv.Atoi(strings.TrimSpace(mcc))
	if err != nil {
		return ""
	}
	for _, r := range mccRanges {
		if code >= r.from && code <= r.to {
			return r.key
		}
	}
	return ""
}

// Categorizer finds the category of the bank transactions of a user
type Categorizer struct {
	byKey map[string]uuid.UUID
	rules []models.SpendingRule // plain patterns, the longest first
	// income holds the categories of the money in
	income map[uuid.UUID]bool
	// brokers holds the names of the brokers, as phrases
	brokers []string
}

// NewCategorizer prepares the categories and the rules of a user, and the names of the brokers they invest with
func NewCategorizer(categories []models.SpendingCategory, rules []models.SpendingRule, brokers []string) Categorizer {
	c := Categorizer{byKey: map[string]uuid.UUID{}, income: map[uuid.UUID]bool{}}
	for _, category := range categories {
		if category.Key != "" {
			c.byKey[category.Key] = category.ID
		}
		c.income[category.ID] = category.Income
	}
	for _, rule := range rules {
		// nothing left to look for (a lone accent): it would match every payment
		if rule.Pattern = searchable(rule.Pattern); rule.Pattern != "" {
			c.rules = append(c.rules, rule)
		}
	}
	for _, name := range brokers {
		if name = phrase(name); name != "" {
			c.brokers = append(c.brokers, name)
		}
	}
	sort.SliceStable(c.rules, func(i, j int) bool {
		if len(c.rules[i].Pattern) != len(c.rules[j].Pattern) {
			return len(c.rules[i].Pattern) > len(c.rules[j].Pattern)
		}
		return c.rules[i].Pattern < c.rules[j].Pattern
	})
	return c
}

// searchable returns a text in lower case, without accents nor repeated spaces
func searchable(text string) string {
	return strings.Join(strings.Fields(plainText(text)), " ")
}

// phrase returns the words of a text between spaces, without punctuation, to look for whole words (empty: no word)
func phrase(text string) string {
	words := strings.FieldsFunc(plainText(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return ""
	}
	return " " + strings.Join(words, " ") + " "
}

// PayeeName returns who a bank transaction was paid to: many banks only name the merchant in the remittance information
func PayeeName(row models.TransactionStatsRow) string {
	if searchable(row.Counterparty) == "" {
		return strings.TrimSpace(row.Description)
	}
	return strings.TrimSpace(row.Counterparty)
}

// payeeMaxLength is the maximum length of the key of a payee
const payeeMaxLength = 200

// PayeeKey simplifies the name of a payee to recognize it from one payment to the next: no case, accent, punctuation,
// nor word with a digit (dates, references), unless there is nothing else
func PayeeKey(name string) string {
	words := strings.Fields(phrase(name))
	if letters := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return strings.ContainsFunc(w, unicode.IsDigit) }); len(letters) > 0 {
		words = letters
	}
	key := []rune(strings.Join(words, " "))
	return strings.TrimSpace(string(key[:min(len(key), payeeMaxLength)]))
}

// Category returns the category of a bank transaction. The choice of the user wins, then their rules (the longest
// pattern), then the investments when a broker is named, then the merchant category code, then the category of the bank
// fees or of the interest. Money in without merchant category code is not a card refund: only the rules to a category
// of the income apply, and these ones never apply to money out.
func (c Categorizer) Category(row models.TransactionStatsRow) uuid.NullUUID {
	if row.CategoryID.Valid {
		return row.CategoryID
	}
	moneyOut, moneyIn := row.Type == models.WITHDRAWAL || row.Type == models.FEE, row.Type == models.DEPOSIT && row.MCC == ""
	text := searchable(PayeeName(row))
	for _, rule := range c.rules {
		if income := c.income[rule.CategoryID]; income && moneyOut || !income && moneyIn {
			continue
		}
		if strings.Contains(text, rule.Pattern) {
			return uuid.NullUUID{UUID: rule.CategoryID, Valid: true}
		}
	}
	if moneyIn {
		return uuid.NullUUID{}
	}
	if investments, ok := c.byKey[models.SpendingInvestmentsKey]; ok && row.Type != models.FEE {
		words := phrase(text)
		for _, broker := range c.brokers {
			if strings.Contains(words, broker) {
				return uuid.NullUUID{UUID: investments, Valid: true}
			}
		}
	}
	key := mccKey(row.MCC)
	if key == "" && row.Type == models.FEE {
		key = models.SpendingFeesKey
	} else if key == "" && (row.Type == models.INTEREST || row.Type == models.DIVIDEND) {
		key = models.IncomeInterestKey
	}
	id, ok := c.byKey[key]
	return uuid.NullUUID{UUID: id, Valid: ok}
}

// IsIncome tells whether a category is one of the money in
func (c Categorizer) IsIncome(category uuid.NullUUID) bool {
	return category.Valid && c.income[category.UUID]
}

// IsInvestment tells whether a category is the one left out of the spending
func (c Categorizer) IsInvestment(category uuid.NullUUID) bool {
	id, ok := c.byKey[models.SpendingInvestmentsKey]
	return ok && category.Valid && category.UUID == id
}
