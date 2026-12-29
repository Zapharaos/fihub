package handlers

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers/render"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/i18n"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/pdf"
	"github.com/Zapharaos/go-spit"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

const (
	exportFormatPDF  = "pdf"
	exportFormatHTML = "html"
	// spendingReportTimeout is for a year with thousands of payments on a small server
	spendingReportTimeout = 55 * time.Second
	// reportSlices is the number of categories of the breakdown before "others"
	reportSlices = 5
	reportPayees = 5
)

// reportCSS stays within what WeasyPrint knows: no auto-fit grid, no style sheet inside the drawings
const reportCSS = `
@page { size: A4; margin: 14mm }
* { box-sizing: border-box; -webkit-print-color-adjust: exact; print-color-adjust: exact }
body { max-width: 60rem; margin: 0 auto; padding: 2rem 1rem; background: #fff; color: #18181b; font: 14px/1.45 system-ui, "Segoe UI", "Noto Sans", sans-serif }
h1 { margin: 0; font-size: 1.5rem }
h2 { margin: 0 0 .75rem; font-size: 1rem; break-after: avoid }
p, small { color: #52525b; font-size: .8rem; margin: .25rem 0 0 }
section { margin-top: 2rem } section > p { margin: -.5rem 0 .5rem; break-after: avoid }
.tiles { display: flex; flex-wrap: wrap; gap: .75rem }
.tiles div { flex: 1 1 7rem; border: 1px solid #e4e4e7; border-radius: .5rem; padding: .75rem; break-inside: avoid }
.tiles span, .tiles small { display: block } .tiles strong { font-size: 1.15rem }
.charts { display: flex; flex-wrap: wrap; gap: 2rem } .charts figure { flex: 1 1 18rem; margin: 0; break-inside: avoid }
svg { display: block; width: 100%; max-height: 20rem }
ul { display: flex; flex-wrap: wrap; gap: .25rem 1rem; margin: .5rem 0 0; padding: 0; list-style: none; font-size: .8rem }
li i { display: inline-block; width: .65rem; height: .65rem; margin-right: .35rem; border-radius: 2px }
table { width: 100%; table-layout: fixed; font-size: .8rem } tr { break-inside: avoid }
th, td { border-bottom: 1px solid #e4e4e7; text-align: left; overflow-wrap: break-word } th { color: #52525b } .total tr:last-child td { font-weight: 600 }
.num2 :is(th, td):nth-child(2), .num3 :is(th, td):nth-child(3), .num4 :is(th, td):nth-child(4), .num5 :is(th, td):nth-child(5) { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums }
@media print { body { padding: 0; max-width: none } }
`

// reportMaxPayments limits the payments of a report: the PDF engine needs memory for each line
const reportMaxPayments = 2000

// spendingReport is the recap of a period as a document. Its spending starts 12 months before the period.
type spendingReport struct {
	spendingExport
	budgets map[uuid.UUID][]models.SpendingBudget
	// label names the period
	label string
	// compared is the period chosen for the comparison (nil: the usual average of a month, the year before for more months)
	compared           *models.Spending
	payments, previous []models.SpendingPayment
	now                time.Time
}

// spendingReportPeriod reads the period of a report. The months to come are left out, but the year in progress keeps its name.
func spendingReportPeriod(month string, months int32, now time.Time) (last time.Time, count int32, name []string, err error) {
	last = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	current := last
	if month != "" {
		if last, err = time.Parse(exportMonthLayout, month); err != nil {
			return last, 0, nil, models.ErrSpendingPeriodInvalid
		}
	}
	if months > 120 { // before listing them
		return last, 0, nil, models.ErrSpendingPeriodInvalid
	}
	for i := months - 1; i >= 0; i-- {
		name = append(name, last.AddDate(0, -int(i), 0).Format(exportMonthLayout))
	}
	for count = months; count > 1 && last.After(current); count-- {
		last = last.AddDate(0, -1, 0)
	}
	return last, count, name, nil
}

// exportSpendingReport answers with the report of a period, as a PDF or its HTML page
func exportSpendingReport(w http.ResponseWriter, r *http.Request, userID, format, month string, months int32) {
	now, currency, client := time.Now().UTC(), analysisCurrency(r, userID), clients.C().Transaction()
	options := exportOptions{Format: format, Lang: i18n.Negotiate(r)}
	last, count, name, err := spendingReportPeriod(month, months, now)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	spending := func(month string, months int32) (models.Spending, error) {
		response, err := client.GetSpending(r.Context(), &transactionpb.GetSpendingRequest{UserId: userID, Month: month, Months: months, Currency: currency})
		return mappers.SpendingFromProto(response), err
	}
	payments := func(last time.Time, months int32) ([]models.SpendingPayment, error) {
		response, err := client.ListSpendingPayments(r.Context(), &transactionpb.ListSpendingPaymentsRequest{
			UserId: userID, Month: last.Format(exportMonthLayout), Months: months, Currency: currency})
		return spendingPayments(response), err
	}

	report := spendingReport{label: reportPeriodName(options.Lang, name), now: now}
	report.options = options
	if report.spending, err = spending(last.Format(exportMonthLayout), count+12); err != nil {
		spendingFailed(w, r, err)
		return
	}
	if compare := r.URL.Query().Get("compare"); compare != "" {
		compared, err := spending(compare, count)
		if err != nil {
			spendingFailed(w, r, err)
			return
		}
		report.compared = &compared
	}
	if report.payments, err = payments(last, count); err != nil {
		spendingFailed(w, r, err)
		return
	}
	if count == 1 {
		if report.previous, err = payments(last.AddDate(0, -1, 0), 1); err != nil {
			spendingFailed(w, r, err)
			return
		}
	}
	categories, err := client.ListSpendingCategories(r.Context(), &transactionpb.ListSpendingCategoriesRequest{UserId: userID})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	report.names, report.investments = spendingCategoryNames(categories, options.Lang)
	report.budgets = map[uuid.UUID][]models.SpendingBudget{}
	for _, c := range categories.GetCategories() {
		category := mappers.SpendingCategoryFromProto(c)
		report.budgets[category.ID] = category.Budgets
	}

	content, err := runSpitExport(func(params spit.FileWriteParams) (*spit.FileWriteResult, error) {
		return spit.ExportHTMLDocument(report.document(), params)
	})
	if err == nil && format == exportFormatPDF {
		ctx, cancel := context.WithTimeout(r.Context(), spendingReportTimeout)
		defer cancel()
		// longer than the WriteTimeout of the server
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(spendingReportTimeout + 5*time.Second))
		content, err = pdf.FromHTML(ctx, content)
	}
	if errors.Is(err, pdf.ErrUnavailable) {
		render.JSONStatus(w, r, http.StatusNotImplemented, render.ErrorResponse{Title: "Not implemented", Message: err.Error()})
		return
	}
	if err != nil {
		render.Error(w, r, err, "Export spending report")
		return
	}
	writeExportFile(w, exportFileName(format, i18n.T(options.Lang, "export.filename.spending", "spending", nil), spendingExportPeriod(name)), format, content)
}

// reportText translates a text of the reports
func reportText(lang language.Tag, key, fallback string, data any) string {
	return i18n.T(lang, "export.report."+key, fallback, data)
}

// reportMonth names a month ("December 2026", "Dec 2026" when short)
func reportMonth(lang language.Tag, month time.Month, short bool) string {
	key, layout := "months", "January"
	if short {
		key, layout = "months-short", "Jan"
	}
	names := strings.Split(reportText(lang, key, "", nil), ",")
	if len(names) != 12 {
		return time.Date(2000, month, 1, 0, 0, 0, 0, time.UTC).Format(layout)
	}
	return names[month-1]
}

// reportPeriodName names months: "December 2026", "2026", "January – October 2025" or "November 2025 – October 2026"
func reportPeriodName(lang language.Tag, months []string) string {
	period := spendingExportPeriod(months)
	if len(period) == len("2006") {
		return period
	}
	first, _ := time.Parse(exportMonthLayout, months[0])
	last, _ := time.Parse(exportMonthLayout, months[len(months)-1])
	name := reportMonth(lang, last.Month(), false) + " " + last.Format("2006")
	switch {
	case first.Equal(last):
		return name
	case first.Year() == last.Year():
		return reportMonth(lang, first.Month(), false) + " – " + name
	}
	return reportMonth(lang, first.Month(), false) + " " + first.Format("2006") + " – " + name
}

// spendingFigures are the figures of a period, by category included (uuid.Nil: without category)
type spendingFigures struct {
	income, spending, invested decimal.Decimal
	categories, sources        map[uuid.UUID]decimal.Decimal // of the spending, of the income
}

func (f spendingFigures) saved() decimal.Decimal { return f.income.Sub(f.spending) }

func (f spendingFigures) empty() bool {
	return f.income.IsZero() && f.spending.IsZero() && f.invested.IsZero()
}

// spendingFiguresOf adds up the months [from, to) of a view, divided by divisor
func spendingFiguresOf(s models.Spending, from, to, divisor int) spendingFigures {
	sum := func(amounts []string) decimal.Decimal {
		total := decimal.Zero
		for i := from; i < to; i++ {
			total = total.Add(decimalAt(amounts, i))
		}
		return total.Div(decimal.NewFromInt(int64(divisor)))
	}
	byCategory := func(categories []models.SpendingCategoryTotal) map[uuid.UUID]decimal.Decimal {
		amounts := map[uuid.UUID]decimal.Decimal{}
		for _, c := range categories {
			amounts[categoryKey(c.CategoryID)] = sum(c.Amounts)
		}
		return amounts
	}
	return spendingFigures{income: sum(s.Income), spending: sum(s.Totals), invested: sum(s.Invested),
		categories: byCategory(s.Categories), sources: byCategory(s.IncomeCategories)}
}

func categoryKey(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

// firstMonth is the first of the months [from, to) with any amount: the ones before the bank was linked do not lower an average
func firstMonth(totals []string, from, to int) int {
	for from < to && decimalAt(totals, from).IsZero() {
		from++
	}
	return from
}

// reportRow is a category in the tables
type reportRow struct {
	id     uuid.UUID
	amount decimal.Decimal
}

func byAmount(a, b reportRow) int {
	return cmp.Or(b.amount.Cmp(a.amount), cmp.Compare(a.id.String(), b.id.String()))
}

func (r spendingReport) text(key, fallback string, data any) string {
	return reportText(r.options.Lang, key, fallback, data)
}

func (r spendingReport) categoryName(id uuid.UUID) string {
	if id == uuid.Nil {
		return r.category(nil)
	}
	return r.names[id]
}

// money writes an amount, with its decimals unless it is on an axis
func (r spendingReport) money(amount decimal.Decimal, currency string, decimals int) string {
	symbol, known := map[string]string{"EUR": "€", "USD": "$", "GBP": "£"}[currency]
	if !known {
		symbol = currency
	}
	sign := ""
	if amount.Round(2).IsNegative() {
		sign = "-"
	}
	text := message.NewPrinter(r.options.Lang).Sprint(number.Decimal(amount.Abs().InexactFloat64(),
		number.MinFractionDigits(decimals), number.MaxFractionDigits(decimals)))
	if known && r.options.Lang != language.French {
		return sign + symbol + text
	}
	return sign + text + "\u00a0" + symbol
}

func (r spendingReport) amount(amount decimal.Decimal) string {
	return r.money(amount, r.spending.Currency, 2)
}

func (r spendingReport) signed(amount decimal.Decimal) string {
	if amount.Round(2).IsPositive() {
		return "+" + r.amount(amount)
	}
	return r.amount(amount)
}

// percent is the change from before ("" when it was nothing, or a refund)
func percent(now, before decimal.Decimal) string {
	if !before.Round(2).IsPositive() {
		return ""
	}
	value := now.Sub(before).Mul(decimal.NewFromInt(100)).Div(before).Round(0)
	if value.IsPositive() {
		return "+" + value.String() + " %"
	}
	return value.String() + " %"
}

func (r spendingReport) date(date time.Time) string {
	month := reportMonth(r.options.Lang, date.Month(), true)
	if r.options.Lang == language.French {
		return fmt.Sprintf("%d %s %d", date.Day(), month, date.Year())
	}
	return fmt.Sprintf("%s %d, %d", month, date.Day(), date.Year())
}

// document builds the report
func (r spendingReport) document() *spit.HTMLDocument {
	months := r.spending.Months[min(12, len(r.spending.Months)):]
	end := 12 + len(months)
	yearly, now := len(months) > 1, spendingFiguresOf(r.spending, 12, end, 1)

	about := []string{r.text("made", "Made on {{.Date}} · Amounts in {{.Currency}}", map[string]any{"Date": r.date(r.now), "Currency": r.spending.Currency})}
	for _, check := range r.spending.Checks {
		if !yearly && !check.Changed && slices.Contains(months, check.Month) {
			about = append(about, r.text("checked", "Checked on {{.Date}}", map[string]any{"Date": r.date(check.CheckedAt)}))
		}
	}
	doc := spit.NewHTMLDocument(spit.HTMLOptions{Lang: r.options.Lang.String(), CustomCSS: reportCSS,
		Title: r.text("title", "Income and spending", nil) + " · " + r.label, Description: strings.Join(about, " · ")})

	doc.Add(spit.RawHTML(r.tiles(now, months)))
	rows := r.rows(now, months)
	if now.spending.IsPositive() {
		if yearly {
			doc.Add(spit.RawHTML(r.yearChart(rows, months)))
		} else {
			doc.Add(spit.RawHTML(r.monthCharts(rows, months[0])))
		}
	}
	if len(now.sources) > 0 {
		doc.Add(r.incomeTable(now, months))
	}
	doc.Add(r.categoryTable(now, rows, months))
	if yearly {
		doc.Add(r.monthTable(months))
	}
	if table := r.comparison(now, months); table != nil {
		doc.Add(table)
	}
	if table := r.payees(); table != nil {
		doc.Add(table)
	}
	if len(r.payments) > 0 {
		doc.Add(r.paymentTable())
	}
	return doc
}

// tiles are the main figures next to the previous month and the same one a year before, or next to the previous year
func (r spendingReport) tiles(now spendingFigures, months []string) string {
	type reference struct {
		name string
		spendingFigures
	}
	short := func(i int) string {
		month, _ := time.Parse(exportMonthLayout, r.spending.Months[i])
		return reportMonth(r.options.Lang, month.Month(), true) + " " + month.Format("2006")
	}
	references := []reference{{reportPeriodName(r.options.Lang, r.spending.Months[:len(months)]), spendingFiguresOf(r.spending, 0, len(months), 1)}}
	if len(months) == 1 {
		references = []reference{{short(11), spendingFiguresOf(r.spending, 11, 12, 1)}, {short(0), spendingFiguresOf(r.spending, 0, 1, 1)}}
	}
	var b strings.Builder
	b.WriteString(`<section class="tiles">`)
	for _, tile := range []struct {
		key, fallback string
		value         func(spendingFigures) decimal.Decimal
	}{
		{"income", "Income", func(f spendingFigures) decimal.Decimal { return f.income }},
		{"spending", "Spending", func(f spendingFigures) decimal.Decimal { return f.spending }},
		{"saved", "Saved", spendingFigures.saved},
		{"invested", "Invested", func(f spendingFigures) decimal.Decimal { return f.invested }},
	} {
		value := tile.value(now)
		fmt.Fprintf(&b, "<div><span>%s</span><strong>%s</strong>", html.EscapeString(i18n.T(r.options.Lang, "export.col."+tile.key, tile.fallback, nil)), html.EscapeString(r.amount(value)))
		if tile.key == "saved" && now.income.IsPositive() {
			rate := value.Mul(decimal.NewFromInt(100)).Div(now.income).Round(0).String()
			fmt.Fprintf(&b, "<small>%s</small>", html.EscapeString(r.text("saving-rate", "{{.Rate}} % of the income", map[string]any{"Rate": rate})))
		}
		for _, before := range references {
			if before.empty() {
				continue
			}
			change := percent(value, tile.value(before.spendingFigures))
			if change == "" {
				change = r.signed(value.Sub(tile.value(before.spendingFigures)))
			}
			fmt.Fprintf(&b, "<small>%s</small>", html.EscapeString(change+" vs "+before.name))
		}
		b.WriteString("</div>")
	}
	return b.String() + "</section>"
}

// rows are the categories with spending or a budget, the biggest first
func (r spendingReport) rows(now spendingFigures, months []string) []reportRow {
	rows := reportRows(now.categories)
	for id := range r.budgets {
		if budget, _ := r.budget(id, months); budget.IsPositive() && now.categories[id].IsZero() {
			rows = append(rows, reportRow{id: id})
		}
	}
	slices.SortFunc(rows, byAmount)
	return rows
}

func reportRows(amounts map[uuid.UUID]decimal.Decimal) []reportRow {
	rows := []reportRow{}
	for id, amount := range amounts {
		if !amount.IsZero() {
			rows = append(rows, reportRow{id, amount})
		}
	}
	return rows
}

// budget adds up the budgets of a category and what was spent of them: only the months with a budget count
func (r spendingReport) budget(id uuid.UUID, months []string) (budget, spent decimal.Decimal) {
	if id == r.investments {
		return
	}
	var amounts []string
	for _, c := range r.spending.Categories {
		if categoryKey(c.CategoryID) == id {
			amounts = c.Amounts
		}
	}
	for i, month := range months {
		current := decimal.Zero
		for _, b := range r.budgets[id] { // oldest first
			if b.Month <= month {
				current = decimalAt([]string{b.Amount}, 0)
			}
		}
		if current.IsPositive() {
			budget, spent = budget.Add(current), spent.Add(decimalAt(amounts, 12+i))
		}
	}
	return budget, spent
}

// withOthers keeps the count first rows, and adds up the others
func withOthers(rows []reportRow, count int) (kept, others []reportRow) {
	rows = slices.DeleteFunc(slices.Clone(rows), func(row reportRow) bool { return !row.amount.IsPositive() })
	if len(rows) <= count+1 { // a single one keeps its name
		return rows, nil
	}
	return rows[:count], rows[count:]
}

func (r spendingReport) axis(value float64) string {
	return r.money(decimal.NewFromFloat(value), r.spending.Currency, 0)
}

func reportColor(i int) string {
	if i < len(reportColors) {
		return reportColors[i]
	}
	return reportOthersColor
}

// monthCharts are the breakdown of a month, and its spending day after day next to the month before
func (r spendingReport) monthCharts(rows []reportRow, month string) string {
	kept, others := withOthers(rows, reportSlices)
	rest := decimal.Zero
	for _, row := range others {
		rest = rest.Add(row.amount)
	}
	total := rest
	for _, row := range kept {
		total = total.Add(row.amount)
	}
	slice := func(name, color string, amount decimal.Decimal) reportSeries {
		share := amount.Mul(decimal.NewFromInt(100)).Div(total)
		return reportSeries{label: name + " " + share.Round(0).String() + " %", color: color, values: []float64{share.InexactFloat64()}}
	}
	var shares []reportSeries
	for i, row := range kept {
		shares = append(shares, slice(r.categoryName(row.id), reportColor(i), row.amount))
	}
	if len(others) > 0 {
		shares = append(shares, slice(r.text("others", "Others", nil), reportOthersColor, rest))
	}

	first, _ := time.Parse(exportMonthLayout, month)
	before := first.AddDate(0, -1, 0)
	days := func(month time.Time) int { return month.AddDate(0, 1, -1).Day() }
	until := days(first)
	if first.Format(exportMonthLayout) == r.now.Format(exportMonthLayout) {
		until = r.now.Day()
	}
	name := func(month time.Time) string {
		return reportPeriodName(r.options.Lang, []string{month.Format(exportMonthLayout)})
	}
	pace := []reportSeries{
		{label: name(first), color: reportColor(0), values: dailySpending(r.payments, until)},
		{label: name(before), color: reportOthersColor, dashed: true, values: dailySpending(r.previous, days(before))},
	}
	return `<section class="charts">` + chartFigure(r.text("breakdown", "Spending breakdown", nil), donutChart(shares), shares) +
		chartFigure(r.text("pace", "Spending day by day", nil), lineChart(max(days(first), days(before)), pace, r.axis), pace) + "</section>"
}

// dailySpending adds up the payments of a month day after day, until a day
func dailySpending(payments []models.SpendingPayment, until int) []float64 {
	perDay := make([]decimal.Decimal, until)
	for _, p := range payments {
		if day := p.Date.UTC().Day(); p.Counted && day <= until {
			perDay[day-1] = perDay[day-1].Add(decimalAt([]string{p.Converted}, 0))
		}
	}
	total, values := decimal.Zero, make([]float64, until)
	for i, amount := range perDay {
		total = total.Add(amount)
		values[i] = total.InexactFloat64()
	}
	return values
}

// yearChart stacks the categories of each month
func (r spendingReport) yearChart(rows []reportRow, months []string) string {
	kept, others := withOthers(rows, len(reportColors))
	values := func(rows ...reportRow) []float64 {
		out := make([]float64, len(months))
		for _, c := range r.spending.Categories {
			if slices.ContainsFunc(rows, func(row reportRow) bool { return row.id == categoryKey(c.CategoryID) }) {
				for i := range out {
					out[i] += decimalAt(c.Amounts, 12+i).InexactFloat64()
				}
			}
		}
		return out
	}
	var series []reportSeries
	for i, row := range kept {
		series = append(series, reportSeries{label: r.categoryName(row.id), color: reportColor(i), values: values(row)})
	}
	if len(others) > 0 {
		series = append(series, reportSeries{label: r.text("others", "Others", nil), color: reportOthersColor, values: values(others...)})
	}
	labels := make([]string, len(months))
	for i, value := range months {
		month, _ := time.Parse(exportMonthLayout, value)
		labels[i] = reportMonth(r.options.Lang, month.Month(), true)
	}
	return `<section class="charts">` + chartFigure(r.text("by-month", "By month", nil), barChart(labels, series, r.axis), series) + "</section>"
}

// reportColumn is a column of a table, num for the amounts
type reportColumn struct {
	label string
	num   bool
}

// table is a section with a table of texts, whose last row may be a total
func (r spendingReport) table(title, note string, columns []reportColumn, rows [][]string, total bool) spit.HTMLBlock {
	data := make(spit.DataSlice, len(rows))
	for i, row := range rows {
		data[i] = spit.Data{}
		for c, text := range row {
			data[i][fmt.Sprint(c)] = text
		}
	}
	list, classes := make(spit.Columns, len(columns)), ""
	for i, column := range columns {
		list[i] = spit.NewColumn(fmt.Sprint(i), column.label)
		if column.num {
			classes += fmt.Sprintf(" num%d", i+1)
		}
	}
	if total {
		classes += " total"
	}
	// the style sheet replaces the default borders and background of the header
	header := spit.NewHeaderOptions().WithStyle(&spit.Style{Bold: true}).WithBorders(&spit.Borders{})
	section := spit.Section(2, title)
	if note != "" {
		section.Add(spit.Paragraph(note))
	}
	return section.Add(spit.RawHTML(`<div class="`+classes[min(1, len(classes)):]+`">`),
		spit.TableBlock(spit.NewTable(data, list, true).WithHeaderOptions(header)), spit.RawHTML("</div>"))
}

// column translates the label of a column already used by the other exports
func (r spendingReport) column(key, fallback string, num bool) reportColumn {
	return reportColumn{i18n.T(r.options.Lang, "export.col."+key, fallback, nil), num}
}

// shareTable returns the columns of the amounts by category, and how to write a line: totals are the ones of the months, total the one of the period.
// partial holds the figures of the month in progress, which would lower the averages: a line leaves its own out (empty: every month counts).
func (r spendingReport) shareTable(totals []string, total decimal.Decimal, months []string) (columns []reportColumn, partial spendingFigures, line func(string, decimal.Decimal, decimal.Decimal) []string) {
	columns = []reportColumn{r.column("category", "Category", false), r.column("amount", "Amount", true)}
	first, end := firstMonth(totals, 12, 12+len(months)), 12+len(months)
	yearly := len(months) > 1
	if yearly && end-first > 1 && months[len(months)-1] == r.now.Format(exportMonthLayout) {
		partial = spendingFiguresOf(r.spending, end-1, end, 1)
		end--
	}
	if yearly {
		columns = append(columns, reportColumn{r.text("monthly", "Per month", nil), true})
	}
	columns = append(columns, reportColumn{r.text("share", "Share", nil), true})
	return columns, partial, func(name string, amount, inProgress decimal.Decimal) []string {
		cells := []string{name, r.amount(amount)}
		if yearly {
			average := "—"
			if first < end {
				average = r.amount(amount.Sub(inProgress).Div(decimal.NewFromInt(int64(end - first))))
			}
			cells = append(cells, average)
		}
		share := "—"
		if total.IsPositive() && !amount.IsNegative() {
			share = amount.Mul(decimal.NewFromInt(100)).Div(total).Round(0).String() + " %"
		}
		return append(cells, share)
	}
}

func (r spendingReport) incomeTable(now spendingFigures, months []string) spit.HTMLBlock {
	columns, partial, line := r.shareTable(r.spending.Income, now.income, months)
	rows := reportRows(now.sources)
	slices.SortFunc(rows, byAmount)
	var cells [][]string
	for _, row := range rows {
		name := r.names[row.id]
		if row.id == uuid.Nil {
			name = r.incomeCategory(nil)
		}
		cells = append(cells, line(name, row.amount, partial.sources[row.id]))
	}
	return r.table(r.text("income-by-category", "Income by category", nil), "", columns, append(cells, line(r.column("total", "Total", false).label, now.income, partial.income)), true)
}

func (r spendingReport) categoryTable(now spendingFigures, rows []reportRow, months []string) spit.HTMLBlock {
	columns, partial, line := r.shareTable(r.spending.Totals, now.spending, months)
	budgeted := slices.ContainsFunc(rows, func(row reportRow) bool { budget, _ := r.budget(row.id, months); return budget.IsPositive() })
	if budgeted {
		columns = append(columns, reportColumn{r.text("budget", "Budget", nil), false})
	}
	var cells [][]string
	for _, row := range rows {
		c := line(r.categoryName(row.id), row.amount, partial.categories[row.id])
		if budgeted {
			c = append(c, r.budgetText(r.budget(row.id, months)))
		}
		cells = append(cells, c)
	}
	total := line(r.column("total", "Total", false).label, now.spending, partial.spending)
	if budgeted {
		total = append(total, "")
	}
	return r.table(r.text("by-category", "Spending by category", nil), r.text("hint", "Internal transfers, investments and income are left out; card refunds are deducted from their category.", nil),
		columns, append(cells, total), true)
}

func (r spendingReport) budgetText(budget, spent decimal.Decimal) string {
	if !budget.IsPositive() {
		return ""
	}
	left := budget.Sub(decimal.Max(spent, decimal.Zero)) // refunds may exceed the payments
	data := map[string]any{"Amount": r.amount(left.Abs()), "Budget": r.amount(budget)}
	if left.IsNegative() {
		return r.text("budget-over", "{{.Amount}} over {{.Budget}}", data)
	}
	return r.text("budget-left", "{{.Amount}} left of {{.Budget}}", data)
}

func (r spendingReport) monthTable(months []string) spit.HTMLBlock {
	checks := map[string]string{}
	for _, check := range r.spending.Checks {
		checks[check.Month] = r.checkName(check.Changed)
	}
	rows := make([][]string, len(months))
	for i, month := range months {
		f := spendingFiguresOf(r.spending, 12+i, 13+i, 1)
		rows[i] = []string{reportPeriodName(r.options.Lang, []string{month}), r.amount(f.income), r.amount(f.spending), r.amount(f.saved()), r.amount(f.invested), checks[month]}
	}
	return r.table(r.text("by-month", "By month", nil), "", []reportColumn{r.column("month", "Month", false), r.column("income", "Income", true),
		r.column("spending", "Spending", true), r.column("saved", "Saved", true), r.column("invested", "Invested", true), r.column("checked", "Checked", false)}, rows, false)
}

func (r spendingReport) checkName(changed bool) string {
	if changed {
		return i18n.T(r.options.Lang, "export.spending-check.changed", "changed", nil)
	}
	return i18n.T(r.options.Lang, "export.spending-check.yes", "yes", nil)
}

// comparison lists the categories which changed, the biggest change first (nil: nothing to compare with)
func (r spendingReport) comparison(now spendingFigures, months []string) spit.HTMLBlock {
	var before spendingFigures
	var name string
	switch first := firstMonth(r.spending.Totals, 0, 12); {
	case r.compared != nil:
		before, name = spendingFiguresOf(*r.compared, 0, len(r.compared.Months), 1), reportPeriodName(r.options.Lang, r.compared.Months)
	case len(months) > 1:
		before, name = spendingFiguresOf(r.spending, 0, len(months), 1), reportPeriodName(r.options.Lang, r.spending.Months[:len(months)])
	case first < 12:
		before, name = spendingFiguresOf(r.spending, first, 12, 12-first), r.text("average", "your average over 12 months", nil)
	}
	if before.empty() {
		return nil
	}
	changes := []reportRow{}
	for id, amount := range before.categories {
		if _, both := now.categories[id]; !both {
			changes = append(changes, reportRow{id, amount.Neg()})
		}
	}
	for id, amount := range now.categories {
		changes = append(changes, reportRow{id, amount.Sub(before.categories[id])})
	}
	changes = slices.DeleteFunc(changes, func(row reportRow) bool { return row.amount.Round(2).IsZero() })
	if len(changes) == 0 {
		return nil
	}
	slices.SortFunc(changes, func(a, b reportRow) int {
		return byAmount(reportRow{a.id, a.amount.Abs()}, reportRow{b.id, b.amount.Abs()})
	})
	rows := make([][]string, len(changes))
	for i, row := range changes {
		was, is := before.categories[row.id], now.categories[row.id]
		change := r.signed(row.amount)
		if p := percent(is, was); p != "" {
			change += " (" + p + ")"
		}
		rows[i] = []string{r.categoryName(row.id), r.amount(was), r.amount(is), change}
	}
	difference := now.spending.Sub(before.spending).Round(2)
	data := map[string]any{"Amount": r.amount(difference.Abs())}
	note := r.text("same", "You spent as much.", nil)
	if difference.IsPositive() {
		note = r.text("more", "You spent {{.Amount}} more.", data)
	} else if difference.IsNegative() {
		note = r.text("less", "You spent {{.Amount}} less.", data)
	}
	return r.table(r.text("comparison", "Comparison · {{.Period}} and {{.Other}}", map[string]any{"Period": r.label, "Other": name}), note,
		[]reportColumn{r.column("category", "Category", false), {r.text("before", "Before", nil), true}, {r.text("now", "Now", nil), true}, {r.text("change", "Change", nil), true}}, rows, false)
}

// payees are the ones who cost the most, their payments added up (nil: none)
func (r spendingReport) payees() spit.HTMLBlock {
	type payee struct {
		name   string
		amount decimal.Decimal
		count  int
	}
	byName, list := map[string]*payee{}, []*payee{}
	for _, p := range r.payments {
		name := strings.TrimSpace(cmp.Or(p.Counterparty, p.Description))
		if !p.Counted || name == "" || p.Converted == "" {
			continue
		}
		key := strings.ToLower(name)
		if byName[key] == nil {
			byName[key] = &payee{name: name}
			list = append(list, byName[key])
		}
		byName[key].amount = byName[key].amount.Add(decimalAt([]string{p.Converted}, 0))
		byName[key].count++
	}
	list = slices.DeleteFunc(list, func(p *payee) bool { return !p.amount.IsPositive() })
	if len(list) == 0 {
		return nil
	}
	slices.SortStableFunc(list, func(a, b *payee) int { return b.amount.Cmp(a.amount) })
	var rows [][]string
	for _, p := range list[:min(reportPayees, len(list))] {
		if p.count > 1 {
			p.name = fmt.Sprintf("%s × %d", p.name, p.count)
		}
		rows = append(rows, []string{p.name, r.amount(p.amount)})
	}
	return r.table(r.text("payees", "Top payees", nil), "", []reportColumn{r.column("payment", "Payment", false), r.column("amount", "Amount", true)}, rows, false)
}

func (r spendingReport) paymentTable() spit.HTMLBlock {
	payments, note := r.payments, ""
	if len(payments) > reportMaxPayments {
		payments = payments[:reportMaxPayments]
		note = r.text("payments-limit", "The {{.Count}} latest payments out of {{.Total}}. The Excel file has them all.",
			map[string]any{"Count": reportMaxPayments, "Total": len(r.payments)})
	}
	rows := make([][]string, len(payments))
	for i, p := range payments {
		// money in is negative for the service: a deduction from the spending
		value := decimalAt([]string{p.Amount}, 0)
		amount := r.money(value.Abs(), p.Currency, 2)
		if value.IsNegative() {
			amount = "+" + amount
		}
		rows[i] = []string{r.date(p.Date.UTC()), cmp.Or(p.Counterparty, p.Description, "—"), p.AccountName, r.paymentCategory(p), amount}
	}
	return r.table(r.text("payments", "Payments · {{.Period}}", map[string]any{"Period": r.label}), note, []reportColumn{r.column("date", "Date", false),
		r.column("payment", "Payment", false), r.column("account", "Account", false), r.column("category", "Category", false), r.column("amount", "Amount", true)}, rows, false)
}
