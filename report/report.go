package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"time"

	"github.com/sopranov911/forex-rate-analyzer/analyzer"
	"github.com/sopranov911/forex-rate-analyzer/storage"
)

const variantTitle = "Варіант 8. Курс валютної пари (діапазон 0.500–2.000)"

//go:embed report.tmpl.html
var defaultTemplate string

// RateRow представляє один рядок таблиці вихідних значень у звіті.
type RateRow struct {
	Number   int
	Value    float64
	Category string
}

// ViewModel містить підготовлені до безпечної підстановки дані HTML-звіту.
type ViewModel struct {
	Title        string
	VariantLabel string
	VariantID    string
	Subject      string
	Unit         string
	Source       string
	Mode         string
	SeedText     string
	AcquiredAt   string
	GeneratedAt  string
	Count        int
	Min          float64
	Max          float64
	Sum          float64
	Avg          float64
	Trend        analyzer.TrendStats
	Categories   []analyzer.CategoryStat
	Repeats      []analyzer.RateRepeat
	Rows         []RateRow
}

// DefaultTemplate повертає вбудований текст HTML-шаблону.
func DefaultTemplate() string {
	return defaultTemplate
}

// BuildViewModel формує модель представлення на основі первинного набору й результату аналізу.
// Час отримання набору (ds.AcquiredAt) не змінюється, час формування звіту передається окремо.
func BuildViewModel(mode string, ds storage.Dataset, analysis analyzer.AnalysisReport, generatedAt time.Time) ViewModel {
	seedText := "не задано"
	if ds.Seed != nil {
		seedText = fmt.Sprintf("%d", *ds.Seed)
	}

	rows := make([]RateRow, len(analysis.Rates))
	for i, v := range analysis.Rates {
		rows[i] = RateRow{
			Number:   i + 1,
			Value:    v,
			Category: analyzer.ClassifyRate(v),
		}
	}

	return ViewModel{
		Title:        fmt.Sprintf("Звіт аналізу курсу %s", analysis.Pair.String()),
		VariantLabel: variantTitle,
		VariantID:    ds.Variant,
		Subject:      ds.Subject,
		Unit:         ds.Unit,
		Source:       ds.Source,
		Mode:         mode,
		SeedText:     seedText,
		AcquiredAt:   ds.AcquiredAt,
		GeneratedAt:  generatedAt.Format(time.RFC3339),
		Count:        analysis.Count,
		Min:          analysis.Min,
		Max:          analysis.Max,
		Sum:          analysis.Sum,
		Avg:          analysis.Avg,
		Trend:        analysis.Trend,
		Categories:   analysis.Categories,
		Repeats:      analysis.Repeats,
		Rows:         rows,
	}
}

// Render виконує переданий HTML-шаблон у пам'яті через html/template (із контекстним екрануванням).
func Render(tmplSource string, vm ViewModel) ([]byte, error) {
	tmpl, err := template.New("report").Option("missingkey=error").Parse(tmplSource)
	if err != nil {
		return nil, fmt.Errorf("розбір шаблону: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, vm); err != nil {
		return nil, fmt.Errorf("виконання шаблону: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderDefault виконує вбудований шаблон проєкту у буфер.
func RenderDefault(vm ViewModel) ([]byte, error) {
	return Render(defaultTemplate, vm)
}

// WriteTo виконує шаблон і записує результат у довільний io.Writer.
func WriteTo(w io.Writer, tmplSource string, vm ViewModel) error {
	rendered, err := Render(tmplSource, vm)
	if err != nil {
		return err
	}
	_, err = w.Write(rendered)
	return err
}
