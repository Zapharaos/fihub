package service

import (
	"context"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/transaction/app/repositories"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/bankclass"
	"github.com/Zapharaos/fihub-backend/internal/fx"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	// analysisMonths is the history read before the current month: a yearly payment must be there twice
	analysisMonths = 25
	// forecastMonths is the number of full months giving the usual spending
	forecastMonths = 6
	// recurringMaxPayees bounds the list of the other payees
	recurringMaxPayees = 500
)

// recurringPeriod is a time between two payments: weeks or months
type recurringPeriod struct {
	key           string // one of models.RecurringPeriods
	weeks, months int
	// tolerance is the accepted difference between two payments, in days, and count the number of payments needed
	tolerance, count int
	// late is the number of days after which a payment is said to be stopped
	late int
}

var recurringPeriods = []recurringPeriod{{"1w", 1, 0, 2, 4, 4}, {"2w", 2, 0, 3, 4, 6},
	{"1m", 0, 1, 6, 3, 10}, {"2m", 0, 2, 8, 3, 10}, {"3m", 0, 3, 10, 3, 10}, {"6m", 0, 6, 12, 3, 10}, {"12m", 0, 12, 15, 2, 10}}

// days is the average length of the period
func (p recurringPeriod) days() float64 { return float64(p.weeks)*7 + float64(p.months)*30.44 }

// after returns the date of the next payment
func (p recurringPeriod) after(t time.Time) time.Time {
	if p.weeks > 0 {
		return time.Date(t.Year(), t.Month(), t.Day()+7*p.weeks, 0, 0, 0, 0, time.UTC)
	}
	return addMonths(t, p.months)
}

// payeePayment is a payment counted as spending. original is its amount before any conversion: an exchange rate must
// not look like a change of price.
type payeePayment struct {
	id               uuid.UUID
	date             time.Time
	category         uuid.NullUUID
	amount, original decimal.Decimal
}

// recurringSeries is a recurring payment and all the payments it explains
type recurringSeries struct {
	models.RecurringPayment
	category uuid.NullUUID
	period   recurringPeriod
	next     time.Time
	// rest is what is still expected at the next date, when a part is already paid (zero: the whole amount)
	rest     decimal.Decimal
	payments []payeePayment
}

// GetSpendingAnalysis implements the GetSpendingAnalysis RPC method: the recurring payments and the end of the month
func (s *Service) GetSpendingAnalysis(ctx context.Context, req *transactionpb.GetSpendingAnalysisRequest) (*transactionpb.GetSpendingAnalysisResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	now := time.Now().UTC()
	month := monthStart(now)
	rows, _, categorizer, err := spendingRows(userID, month.AddDate(0, -analysisMonths, 0), month.AddDate(0, 1, 0))
	if err != nil {
		return nil, spendingError(err)
	}
	categories, err := repositories.Spending().ListCategories(userID)
	if err != nil {
		return nil, spendingError(err)
	}
	choices, err := repositories.Spending().RecurringChoices(userID)
	if err != nil {
		return nil, spendingError(err)
	}
	original := make(map[uuid.UUID]decimal.Decimal, len(rows))
	for _, row := range rows {
		original[row.ID], _ = spendingAmount(row)
	}
	currency := models.NormalizeCurrency(req.GetCurrency())
	if currency != "" {
		rows, _ = ConvertStatsRows(ctx, rows, currency, fx.S())
	}
	return mappers.SpendingAnalysisToProto(ComputeSpendingAnalysis(rows, original, categorizer, categories, choices, currency, now)), nil
}

// SetRecurringPayee implements the SetRecurringPayee RPC method (no choice: back to the detection)
func (s *Service) SetRecurringPayee(_ context.Context, req *transactionpb.SetRecurringPayeeRequest) (*transactionpb.SetRecurringPayeeResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return nil, spendingError(models.ErrUserIDInvalid)
	}
	payee := bankclass.PayeeKey(req.GetPayee())
	if payee == "" || req.GetChoice() != "" && !models.IsRecurringChoice(req.GetChoice()) {
		return nil, spendingError(models.ErrSpendingPayeeInvalid)
	}
	if err = repositories.Spending().SetRecurringChoice(userID, payee, req.GetChoice()); err != nil {
		return nil, spendingError(err)
	}
	return &transactionpb.SetRecurringPayeeResponse{}, nil
}

// ComputeSpendingAnalysis finds the recurring payments in the rows (chronological, up to the end of the current month)
// and estimates the spending of the current month. choices is what the user said about some payees.
func ComputeSpendingAnalysis(rows []models.TransactionStatsRow, original map[uuid.UUID]decimal.Decimal, categorizer bankclass.Categorizer,
	categories []models.SpendingCategory, choices map[string]string, currency string, now time.Time) models.SpendingAnalysis {
	currency, _ = selectStatsCurrency(rows, currency)
	analysis := models.SpendingAnalysis{Currency: currency, Recurring: []models.RecurringPayment{}, Payees: []models.SpendingPayee{}, Choices: choices}
	payments, all := map[string][]payeePayment{}, []payeePayment{}
	names := map[string]string{}
	for _, row := range rows {
		amount, ok := spendingAmount(row)
		category := categorizer.Category(row)
		if !ok || row.Currency != currency || !spendingCounted(row, category, categorizer) {
			continue
		}
		payment := payeePayment{id: row.ID, date: row.Date.UTC(), category: category, amount: amount, original: original[row.ID]}
		all = append(all, payment)
		name := bankclass.PayeeName(row)
		if key := bankclass.PayeeKey(name); key != "" && amount.IsPositive() {
			payments[key], names[key] = append(payments[key], payment), name
		}
	}
	if len(all) == 0 {
		return analysis
	}

	var series []recurringSeries
	for payee, list := range payments {
		choice, chosen := choices[payee]
		var found []recurringSeries
		if chosen && choice != models.RecurringNone {
			found = []recurringSeries{chosenSeries(list, choice, now)}
		} else if !chosen {
			found = findSeries(list)
		}
		if len(found) == 0 {
			analysis.Payees = append(analysis.Payees, models.SpendingPayee{Payee: payee, Name: names[payee]})
		}
		for _, r := range found {
			r.Payee, r.Name, r.Manual = payee, names[payee], chosen
			r.setState(all[0].date, now)
			// a payment stopped long ago is no news
			if r.State != models.RecurringStopped || r.next.AddDate(0, 3, 0).After(now) {
				analysis.Recurring = append(analysis.Recurring, r.RecurringPayment)
			}
			series = append(series, r)
		}
	}
	sort.Slice(analysis.Recurring, func(i, j int) bool {
		a, b := analysis.Recurring[i], analysis.Recurring[j]
		if a.NextDate != b.NextDate {
			return a.NextDate < b.NextDate
		}
		return a.TransactionID.String() < b.TransactionID.String()
	})
	// the payees paid most often first
	sort.Slice(analysis.Payees, func(i, j int) bool {
		a, b := analysis.Payees[i].Payee, analysis.Payees[j].Payee
		if len(payments[a]) != len(payments[b]) {
			return len(payments[a]) > len(payments[b])
		}
		return a < b
	})
	analysis.Payees = analysis.Payees[:min(len(analysis.Payees), recurringMaxPayees)]
	analysis.Forecast = forecastMonth(all, series, categories, now)
	return analysis
}

// findSeries returns the recurring payments among those of a payee: all of them, or else those of the same amount (a
// subscription next to other purchases)
func findSeries(payments []payeePayment) []recurringSeries {
	if run, period := findRun(payments); run != nil {
		return []recurringSeries{newSeries(run, period, payments)}
	}
	var found []recurringSeries
	sorted := slices.Clone(payments)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].original.LessThan(sorted[j].original) })
	for start := 0; start < len(sorted); {
		end := start + 1
		for end < len(sorted) && sameAmount(sorted[end], sorted[start]) {
			end++
		}
		same := slices.Clone(sorted[start:end])
		start = end
		if len(same) == len(payments) {
			break // already tried
		}
		sort.SliceStable(same, func(i, j int) bool { return same[i].date.Before(same[j].date) })
		if run, period := findRun(same); run != nil {
			found = append(found, newSeries(run, period, same))
		}
	}
	return found
}

// findRun returns the latest payments (chronological) coming at a regular pace, and their period (nil: none)
func findRun(payments []payeePayment) ([]payeePayment, recurringPeriod) {
	for _, period := range recurringPeriods {
		ratio := 1.25
		switch {
		case period.weeks > 0:
			ratio = 1.05 // the groceries of every week are no subscription
		case period.months == 12:
			ratio = 1.1
		default:
			// a bill can vary a lot from one month to the next, once there are enough of them to tell; a few purchases cannot
			if run := latestRun(payments, period, 2); len(run) >= 6 {
				return run, period
			}
		}
		if run := latestRun(payments, period, ratio); len(run) >= period.count {
			return run, period
		}
	}
	return nil, recurringPeriod{}
}

// latestRun returns the last payments which come at this period, and whose amounts are at most ratio times higher or
// lower than the last one
func latestRun(payments []payeePayment, period recurringPeriod, ratio float64) []payeePayment {
	last := len(payments) - 1
	start := last
	for ; start > 0; start-- {
		gap := daysBetween(payments[start-1].date, payments[start].date)
		amount := payments[start-1].original.InexactFloat64() / payments[last].original.InexactFloat64()
		if math.Abs(gap-period.days()) > float64(period.tolerance) || amount > ratio || amount < 1/ratio {
			break
		}
	}
	return payments[start:]
}

// chosenSeries is the recurring payment of a payee picked by the user, with its period or the closest one
func chosenSeries(payments []payeePayment, choice string, now time.Time) recurringSeries {
	if i := slices.IndexFunc(recurringPeriods, func(p recurringPeriod) bool { return p.key == choice }); i >= 0 && recurringPeriods[i].weeks > 0 {
		return newSeries(payments, recurringPeriods[i], payments)
	} else if i >= 0 {
		return monthlySeries(byMonth(payments), recurringPeriods[i], payments, now)
	}
	gap := medianGap(payments)
	for _, period := range recurringPeriods {
		if period.weeks > 0 && math.Abs(gap-period.days()) <= float64(period.tolerance) {
			return newSeries(payments, period, payments)
		}
	}
	run := byMonth(payments)
	gap = medianGap(run)
	best := recurringPeriods[slices.IndexFunc(recurringPeriods, func(p recurringPeriod) bool { return p.months == 1 })]
	for _, period := range recurringPeriods {
		if gap > 0 && period.months > 0 && math.Abs(gap-period.days()) < math.Abs(gap-best.days()) {
			best = period
		}
	}
	return monthlySeries(run, best, payments, now)
}

// monthlySeries describes payments added up by month. Those of the current month may not all be there: the month before
// then gives the amount, and the rest is expected by the end of the month.
func monthlySeries(run []payeePayment, period recurringPeriod, payments []payeePayment, now time.Time) recurringSeries {
	r, last := newSeries(run, period, payments), len(run)-1
	end := monthStart(now).AddDate(0, 1, -1)
	if period.months != 1 || last < 1 || len(run) == len(payments) || !monthStart(run[last].date).Equal(monthStart(now)) || now.Day() == end.Day() {
		return r
	}
	rest := run[last-1].amount.Sub(run[last].amount)
	if !rest.IsPositive() {
		return r
	}
	before := newSeries(run[:last], period, payments)
	r.Amount, r.PreviousAmount, r.next, r.NextDate, r.rest = before.Amount, before.PreviousAmount, end, end.Format(time.DateOnly), rest
	return r
}

// byMonth counts the payments of a month as one, for a payee paid several times a month: a monthly payment can come on
// the 1st and the 30th of the same one
func byMonth(payments []payeePayment) []payeePayment {
	if medianGap(payments) > 20 {
		return payments
	}
	var run []payeePayment
	for _, p := range payments {
		if n := len(run); n > 0 && monthStart(run[n-1].date).Equal(monthStart(p.date)) {
			run[n-1].amount, run[n-1].original = run[n-1].amount.Add(p.amount), run[n-1].original.Add(p.original)
			continue
		}
		run = append(run, p)
	}
	return run
}

// medianGap returns the usual number of days between two payments (0: a single one)
func medianGap(payments []payeePayment) float64 {
	if len(payments) < 2 {
		return 0
	}
	gaps := make([]float64, len(payments)-1)
	for i := range gaps {
		gaps[i] = daysBetween(payments[i].date, payments[i+1].date)
	}
	sort.Float64s(gaps)
	return gaps[len(gaps)/2]
}

// newSeries describes a run of payments. payments holds everything the series explains.
func newSeries(run []payeePayment, period recurringPeriod, payments []payeePayment) recurringSeries {
	last := run[len(run)-1]
	next := period.after(last.date)
	r := recurringSeries{category: last.category, period: period, next: next, payments: payments, RecurringPayment: models.RecurringPayment{
		Period: period.key, Amount: money(last.amount), FirstDate: run[0].date.Format(time.DateOnly), LastDate: last.date.Format(time.DateOnly),
		NextDate: next.Format(time.DateOnly), TransactionID: last.id}}
	if last.category.Valid {
		r.CategoryID = &last.category.UUID
	}
	// a new price: the amount changed once and stayed, after being stable. A bill which always varies has none.
	i := len(run) - 1
	for i > 0 && sameAmount(run[i-1], last) {
		i--
	}
	stable := i >= 2 && sameAmount(run[i-1], run[i-2]) || i == 1 && period.months == 12
	if stable && daysBetween(run[i].date, last.date) < 100 {
		r.PreviousAmount = money(run[i-1].amount)
	}
	return r
}

// setState tells whether the payment is new, late or stopped. first is the start of the history: what is as old as it
// is not new.
func (r *recurringSeries) setState(first, now time.Time) {
	start := r.payments[0].date
	switch late := daysBetween(r.next, now); {
	case late > float64(r.period.late):
		r.State = models.RecurringStopped
	case late >= 1:
		r.State = models.RecurringLate
	case start.After(now.AddDate(0, -4, 0)) && daysBetween(first, start) > 45:
		r.State = models.RecurringNew
	default:
		r.State = models.RecurringActive
	}
}

// forecastMonth estimates the spending at the end of the current month: what is spent, the recurring payments still
// to come, and the rest of the usual spending for the days left. nil without any earlier month.
func forecastMonth(payments []payeePayment, series []recurringSeries, categories []models.SpendingCategory, now time.Time) *models.SpendingForecast {
	month := monthStart(now)
	first := monthStart(payments[0].date)
	// the first month of the history may be incomplete: only used when it is alone
	count := min((month.Year()-first.Year())*12+int(month.Month()-first.Month())-1, forecastMonths)
	if !first.Before(month) {
		return nil
	}
	count = max(count, 1)
	from, end := month.AddDate(0, -count, 0), month.AddDate(0, 1, 0)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	days := end.AddDate(0, 0, -1).Day()
	left := days - today.Day()

	recurring := map[uuid.UUID]bool{}
	due := map[uuid.NullUUID]map[int]decimal.Decimal{} // by category and day
	dueTotal := decimal.Zero
	for _, r := range series {
		for _, p := range r.payments {
			recurring[p.id] = true
		}
		if r.State == models.RecurringStopped || !r.next.Before(end) {
			continue
		}
		if due[r.category] == nil {
			due[r.category] = map[int]decimal.Decimal{}
		}
		amount, _ := decimal.NewFromString(r.Amount)
		for next := r.next; next.Before(end); next = r.period.after(next) {
			day := today.Day() + 1 // late: any time now
			if next.After(today) {
				day = next.Day()
			}
			expected := amount
			if r.rest.IsPositive() && next.Equal(r.next) {
				expected = r.rest
			}
			due[r.category][day] = due[r.category][day].Add(expected)
			dueTotal = dueTotal.Add(expected)
		}
	}

	months := decimal.NewFromInt(int64(count))
	spent, usual := map[uuid.NullUUID]decimal.Decimal{}, map[uuid.NullUUID]decimal.Decimal{}
	spentTotal, average := decimal.Zero, decimal.Zero
	for _, p := range payments {
		switch {
		case !p.date.Before(month):
			spent[p.category], spentTotal = spent[p.category].Add(p.amount), spentTotal.Add(p.amount)
		case !p.date.Before(from):
			average = average.Add(p.amount)
			if !recurring[p.id] {
				usual[p.category] = usual[p.category].Add(p.amount)
			}
		}
	}
	usualTotal := decimal.Zero
	for category, amount := range usual {
		// per day; more refunds than payments are no reason to expect others
		usual[category] = decimal.Max(amount, decimal.Zero).Div(months).Div(decimal.NewFromInt(int64(days)))
		usualTotal = usualTotal.Add(usual[category].Mul(decimal.NewFromInt(int64(left))))
	}

	forecast := &models.SpendingForecast{Month: month.Format(monthLayout), Spent: money(spentTotal), Recurring: money(dueTotal), Usual: money(usualTotal.Round(2)),
		Total: money(spentTotal.Add(dueTotal).Add(usualTotal).Round(2)), Average: money(average.Div(months).Round(2)), Months: int32(count), DaysLeft: int32(left),
		Budgets: []models.SpendingBudgetForecast{}}
	for _, c := range categories {
		budget, err := decimal.NewFromString(c.Budget)
		if err != nil || !budget.IsPositive() || c.Key == models.SpendingInvestmentsKey {
			continue
		}
		key := uuid.NullUUID{UUID: c.ID, Valid: true}
		line := models.SpendingBudgetForecast{CategoryID: c.ID, Budget: c.Budget, Spent: money(spent[key])}
		total := spent[key]
		// the last day of the month has no day left, but a late payment can still come
		for day := today.Day() + 1; day <= max(days, today.Day()+1); day++ {
			total = total.Add(due[key][day])
			if day <= days {
				total = total.Add(usual[key])
			}
			if line.OverOn == "" && total.GreaterThan(budget) && !spent[key].GreaterThan(budget) {
				line.OverOn = month.AddDate(0, 0, min(day, days)-1).Format(time.DateOnly)
			}
		}
		line.Total = money(total.Round(2))
		forecast.Budgets = append(forecast.Budgets, line)
	}
	return forecast
}

// sameAmount tells whether two payments have the same amount, within 0.5 %
func sameAmount(a, b payeePayment) bool {
	return a.original.Sub(b.original).Abs().LessThanOrEqual(b.original.Mul(decimal.RequireFromString("0.005")))
}

func daysBetween(from, to time.Time) float64 { return to.Sub(from).Hours() / 24 }

// addMonths returns the same day some months later, or the last one of a shorter month
func addMonths(t time.Time, months int) time.Time {
	month := monthStart(t).AddDate(0, months, 0)
	return month.AddDate(0, 0, min(t.Day(), month.AddDate(0, 1, -1).Day())-1)
}
