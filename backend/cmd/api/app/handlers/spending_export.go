package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers/render"
	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/Zapharaos/fihub-backend/internal/i18n"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/go-spit"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/text/language"
)

const exportMonthLayout = "2006-01"

// spendingExportPresets are the columns of the payments of the spending export
var spendingExportPresets = map[string][]string{
	exportPresetFull: {"date", "payment", "description", "account", "category", "kind", "amount", "currency", "amount_converted"},
}

// isMonth tells whether the key of a column is a month (YYYY-MM): a column of amounts
func isMonth(key string) bool {
	_, err := time.Parse(exportMonthLayout, key)
	return err == nil
}

// ExportSpending godoc
//
// @Id 				ExportSpending
//
// @Summary 		Export the spending of a period
// @Description 	Recap of the bank accounts over a period (see GetSpending), without the months to come. XLSX: four sheets, the
// @Description 	summary (month, income, spending, saved, invested, checked), the categories of the spending then of the income (one
// @Description 	column per month) and the payments
// @Description 	(date, payment, description, account, category, kind, amount, currency, amount_converted; money out is negative).
// @Description 	JSON: {"summary": [...], "categories": [...], "income": [...], "payments": [...]}. CSV holds a single table: the payments.
// @Description 	Amounts are in the analysis currency of the user, except amount. PDF and HTML: a report to read, with the main
// @Description 	figures, charts, categories and their budgets, a comparison, the top payees and the payments.
// @Tags 			Export
// @Produce 		application/pdf
// @Produce 		text/html
// @Produce 		text/csv
// @Produce 		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Produce 		json
// @Param 			format 		query 	string 		true 	"pdf | html | xlsx | csv | json" Enums(pdf, html, xlsx, csv, json)
// @Param 			month 		query 	string 		false 	"last month of the period (YYYY-MM, default: the current one)"
// @Param 			months 		query 	int 		false 	"number of months (1 to 240, 120 for a report, default 1)"
// @Param 			compare 	query 	string 		false 	"report: last month of the period to compare with (YYYY-MM, default: the usual average of a month, else the year before)"
// @Param 			lang 		query 	string 		false 	"language of the headers (en | fr)"
// @Security 		Bearer
// @Success 		200 {file} 		file 						"spending-YYYY-MM.pdf|html|xlsx|csv|json"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (spending-period-invalid, format-invalid, ...)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Failure 		501 {object} 	render.ErrorResponse 		"Not Implemented (export-pdf-unavailable: no PDF engine on the server)"
// @Router /api/v1/export/spending [get]
func ExportSpending(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := spendingRequest(w, r, false)
	if !ok {
		return
	}
	if format := strings.ToLower(r.URL.Query().Get("format")); format == exportFormatPDF || format == exportFormatHTML {
		if month, months, ok := spendingPeriod(w, r); ok {
			exportSpendingReport(w, r, userID, format, month, max(months, 1))
		}
		return
	}
	options, err := parseExportOptionsFor(r, spendingExportPresets, nil)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	month, months, ok := spendingPeriod(w, r)
	if !ok {
		return
	}
	months = max(months, 1)
	currency, client := analysisCurrency(r, userID), clients.C().Transaction()
	response, err := client.GetSpending(r.Context(), &transactionpb.GetSpendingRequest{UserId: userID, Month: month, Months: months, Currency: currency})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	payments, err := client.ListSpendingPayments(r.Context(), &transactionpb.ListSpendingPaymentsRequest{UserId: userID, Month: month, Months: months, Currency: currency})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}
	categories, err := client.ListSpendingCategories(r.Context(), &transactionpb.ListSpendingCategoriesRequest{UserId: userID})
	if err != nil {
		spendingFailed(w, r, err)
		return
	}

	export := spendingExport{options: options, spending: mappers.SpendingFromProto(response)}
	export.names, export.investments = spendingCategoryNames(categories, options.Lang)
	content, err := export.build(spendingPayments(payments), time.Now().UTC().Format(exportMonthLayout))
	if err != nil {
		render.Error(w, r, err, "Export spending")
		return
	}
	writeExportFile(w, exportFileName(options.Format, i18n.T(options.Lang, "export.filename.spending", "spending", nil),
		spendingExportPeriod(export.spending.Months)), options.Format, content)
}

// spendingCategoryNames returns the displayed name of each category, and the id of the investments
func spendingCategoryNames(categories *transactionpb.ListSpendingCategoriesResponse, lang language.Tag) (names map[uuid.UUID]string, investments uuid.UUID) {
	names = map[uuid.UUID]string{}
	for _, c := range categories.GetCategories() {
		category := mappers.SpendingCategoryFromProto(c)
		if category.Key == models.SpendingInvestmentsKey {
			investments = category.ID
		}
		names[category.ID] = category.Name
		if category.Name == "" {
			names[category.ID] = i18n.T(lang, "spending-category."+category.Key, category.Key, nil)
		}
	}
	return names, investments
}

func spendingPayments(response *transactionpb.ListSpendingPaymentsResponse) []models.SpendingPayment {
	list := make([]models.SpendingPayment, 0, len(response.GetPayments()))
	for _, p := range response.GetPayments() {
		list = append(list, mappers.SpendingPaymentFromProto(p))
	}
	return list
}

// spendingExportPeriod names a period: a month, a whole year, else its first and last months
func spendingExportPeriod(months []string) string {
	if len(months) == 0 {
		return ""
	}
	first, last := months[0], months[len(months)-1]
	switch {
	case first == last:
		return first
	case len(months) == 12 && strings.HasSuffix(first, "-01"):
		return first[:4]
	}
	return first + "_" + last
}

// spendingExport builds the tables of the spending export
type spendingExport struct {
	options     exportOptions
	spending    models.Spending
	names       map[uuid.UUID]string
	investments uuid.UUID
}

// incomeCategory names a category of the money in
func (e spendingExport) incomeCategory(id *uuid.UUID) string {
	if id == nil {
		return i18n.T(e.options.Lang, "spending-category.other-income", "Other income", nil)
	}
	return e.names[*id]
}

// paymentCategory names the category of a payment: the ones which are not counted without category are income
func (e spendingExport) paymentCategory(p models.SpendingPayment) string {
	if p.Counted {
		return e.category(p.CategoryID)
	}
	return e.incomeCategory(p.CategoryID)
}

func (e spendingExport) category(id *uuid.UUID) string {
	if id == nil {
		return i18n.T(e.options.Lang, "spending-category.none", "Uncategorized", nil)
	}
	return e.names[*id]
}

// build writes the file. The months after currentMonth are left out: a year in progress has no figures for them.
func (e spendingExport) build(payments []models.SpendingPayment, currentMonth string) ([]byte, error) {
	lang := e.options.Lang
	paymentRows := e.paymentRows(payments)
	if e.options.Format == exportFormatCSV {
		return buildExport(paymentRows, e.options, "")
	}

	months := e.spending.Months
	for len(months) > 0 && months[len(months)-1] > currentMonth {
		months = months[:len(months)-1]
	}
	total := i18n.T(lang, "export.col.total", "Total", nil)
	summary := e.summaryRows(months, total)
	rows := func(categories []models.SpendingCategoryTotal, totals []string, name func(*uuid.UUID) string) []map[string]string {
		out := make([]map[string]string, 0, len(categories)+1)
		for _, c := range categories {
			out = append(out, monthColumns(name(c.CategoryID), months, c.Amounts))
		}
		return append(out, monthColumns(total, months, totals))
	}
	columns := append(append([]string{"category"}, months...), "total")

	tables := []struct {
		name    string
		columns []string
		rows    []map[string]string
	}{
		{"summary", []string{"month", "income", "spending", "saved", "invested", "checked"}, summary},
		{"categories", columns, rows(e.spending.Categories, e.spending.Totals, e.category)},
		{"income", columns, rows(e.spending.IncomeCategories, e.spending.Income, e.incomeCategory)},
		{"payments", e.options.Columns, paymentRows},
	}
	if e.options.Format == exportFormatJSON {
		out := map[string][]map[string]string{}
		for _, table := range tables {
			out[table.name] = append([]map[string]string{}, table.rows...)
		}
		return json.Marshal(out)
	}
	sheets := make([]spit.Spreadsheet, len(tables))
	for i, table := range tables {
		options := e.options
		options.Columns = table.columns
		sheets[i] = spit.NewSpreadsheetExcelize(i18n.T(lang, "export.sheet.spending-"+table.name, table.name, nil), exportTable(table.rows, options))
	}
	return writeExportXLSX(sheets)
}

func (e spendingExport) summaryRows(months []string, total string) []map[string]string {
	checks := map[string]string{}
	for _, c := range e.spending.Checks {
		checks[c.Month] = "yes"
		if c.Changed {
			checks[c.Month] = "changed"
		}
	}
	row := func(month string, income, spending, invested decimal.Decimal) map[string]string {
		return map[string]string{"month": month, "income": income.String(), "spending": spending.String(),
			"saved": income.Sub(spending).String(), "invested": invested.String(), "checked": ""}
	}
	var income, spending, invested decimal.Decimal
	rows := make([]map[string]string, 0, len(months)+1)
	for i, month := range months {
		in, out, inv := decimalAt(e.spending.Income, i), decimalAt(e.spending.Totals, i), decimalAt(e.spending.Invested, i)
		income, spending, invested = income.Add(in), spending.Add(out), invested.Add(inv)
		values, check := row(month, in, out, inv), checks[month]
		if check == "" {
			check = "no"
		}
		values["checked"] = i18n.T(e.options.Lang, "export.spending-check."+check, check, nil)
		rows = append(rows, values)
	}
	if len(months) > 1 {
		rows = append(rows, row(total, income, spending, invested))
	}
	return rows
}

func (e spendingExport) paymentRows(payments []models.SpendingPayment) []map[string]string {
	negate := func(amount string) string { return decimalAt([]string{amount}, 0).Neg().String() }
	rows := make([]map[string]string, len(payments))
	for i, p := range payments {
		kind := "income"
		if p.Counted {
			kind = "spending"
		} else if p.CategoryID != nil && *p.CategoryID == e.investments {
			kind = "investment"
		}
		rows[i] = map[string]string{"date": p.Date.UTC().Format(time.DateOnly), "payment": p.Counterparty, "description": p.Description,
			"account": p.AccountName, "category": e.paymentCategory(p), "kind": i18n.T(e.options.Lang, "export.spending-kind."+kind, kind, nil),
			"amount": negate(p.Amount), "currency": p.Currency}
		if p.Converted != "" { // absent: no exchange rate, not zero
			rows[i]["amount_converted"] = negate(p.Converted)
		}
	}
	return rows
}

// monthColumns is a row with one column per month and their total
func monthColumns(name string, months, amounts []string) map[string]string {
	values, total := map[string]string{"category": name}, decimal.Zero
	for i, month := range months {
		amount := decimalAt(amounts, i)
		values[month], total = amount.String(), total.Add(amount)
	}
	values["total"] = total.String()
	return values
}

// decimalAt parses an amount of the service (0 when absent)
func decimalAt(amounts []string, i int) decimal.Decimal {
	if i >= len(amounts) {
		return decimal.Zero
	}
	amount, _ := decimal.NewFromString(amounts[i])
	return amount
}
