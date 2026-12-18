package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sopranov911/forex-rate-analyzer/analyzer"
	"github.com/sopranov911/forex-rate-analyzer/storage"
)

func TestRenderDefaultContentAndFormatting(t *testing.T) {
	series, err := analyzer.NewRateSeries("EUR/USD", []float64{0.950, 1.000, 1.000, 1.250, 0.850})
	if err != nil {
		t.Fatal(err)
	}

	seed := int64(42)
	acquired := time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("EET", 2*3600))
	generated := time.Date(2026, 12, 18, 12, 30, 0, 0, time.UTC)

	ds := storage.NewDataset(series, &seed, acquired)
	vm := BuildViewModel("offline", ds, series.Analyze(), generated)

	htmlBytes, err := RenderDefault(vm)
	if err != nil {
		t.Fatalf("RenderDefault повернула помилку: %v", err)
	}
	htmlStr := string(htmlBytes)

	expectedSubstrings := []string{
		`lang="uk"`,
		"EUR/USD",
		"variant-8",
		"Варіант 8",
		"offline",
		"generator",
		"42",
		// html/template екранує '+' у часовому поясі як &#43;.
		"2026-12-18T10:00:00&#43;02:00",
		"2026-12-18T12:30:00Z",
		"5.050", // сума
		"0.850", // мінімум
		"1.250", // максимум
		"1.010", // середнє
		analyzer.CategoryLow,
		analyzer.CategoryBelowParity,
		analyzer.CategoryAboveParity,
		analyzer.CategoryHigh,
		"1.000", // повтор
	}
	for _, want := range expectedSubstrings {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("у HTML-звіті відсутній очікуваний фрагмент %q", want)
		}
	}

	// Перевіряємо автономність: без зовнішніх посилань і вбудованих <script>.
	lower := strings.ToLower(htmlStr)
	for _, forbidden := range []string{"http://", "https://", "<script"} {
		if strings.Contains(lower, forbidden) {
			t.Errorf("у автономному шаблоні знайдено заборонений фрагмент %q", forbidden)
		}
	}
}

func TestRenderNoRepeatsZeroCategoriesAndLongText(t *testing.T) {
	// Усі значення унікальні, категорії "низький" та "високий" мають кількість 0.
	series, err := analyzer.NewRateSeries("GBP/USD", []float64{0.910, 0.999, 1.000, 1.050, 1.199})
	if err != nil {
		t.Fatal(err)
	}

	longUnit := strings.Repeat("ДовгаНазваОдиниціВимірювання", 6)
	ds := storage.NewDataset(series, nil, time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC))
	ds.Unit = longUnit

	vm := BuildViewModel("online", ds, series.Analyze(), time.Date(2026, 12, 18, 9, 5, 0, 0, time.UTC))

	var buf bytes.Buffer
	if err := WriteTo(&buf, DefaultTemplate(), vm); err != nil {
		t.Fatalf("WriteTo повернула помилку: %v", err)
	}

	htmlStr := buf.String()
	for _, want := range []string{
		"Повторів немає",
		"не задано",
		longUnit,
		analyzer.CategoryLow,
		analyzer.CategoryHigh,
		`<td class="num">0</td>`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("очікувався фрагмент %q у звіті без повторів і з нульовими категоріями", want)
		}
	}
}

func TestRenderEscapingAndScriptInjection(t *testing.T) {
	series, err := analyzer.NewRateSeries("EUR/USD", []float64{0.9, 1.0, 1.1, 1.2, 1.3})
	if err != nil {
		t.Fatal(err)
	}
	ds := storage.NewDataset(series, nil, time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC))
	vm := BuildViewModel("offline", ds, series.Analyze(), time.Date(2026, 12, 18, 9, 1, 0, 0, time.UTC))

	// Локальний безпековий експеримент: недовірені рядки потрапляють у модель представлення.
	vm.Subject = `<script>document.title='НЕБЕЗПЕЧНО'</script>`
	vm.Unit = `<b>Тест</b> & "дані"`

	htmlBytes, err := RenderDefault(vm)
	if err != nil {
		t.Fatalf("RenderDefault повернула помилку: %v", err)
	}
	htmlStr := string(htmlBytes)

	for _, escaped := range []string{
		`&lt;script&gt;document.title=&#39;НЕБЕЗПЕЧНО&#39;&lt;/script&gt;`,
		`&lt;b&gt;Тест&lt;/b&gt; &amp; &#34;дані&#34;`,
	} {
		if !strings.Contains(htmlStr, escaped) {
			t.Errorf("текст не екрановано належним чином; очікувалося %q", escaped)
		}
	}

	if strings.Contains(strings.ToLower(htmlStr), "<script") {
		t.Fatal("виявлено неекранований тег <script> у згенерованому HTML")
	}
	if strings.Contains(htmlStr, `<b>Тест</b>`) {
		t.Fatal("виявлено неекрановану розмітку <b>Тест</b> у згенерованому HTML")
	}
}

func TestRenderBrokenTemplateAndNoPartialFile(t *testing.T) {
	series, err := analyzer.NewRateSeries("EUR/USD", []float64{0.9, 1.0, 1.1, 1.2, 1.3})
	if err != nil {
		t.Fatal(err)
	}
	ds := storage.NewDataset(series, nil, time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC))
	vm := BuildViewModel("online", ds, series.Analyze(), time.Date(2026, 12, 18, 9, 1, 0, 0, time.UTC))

	dir := t.TempDir()
	for name, badTmpl := range map[string]string{
		"syntax_error":  "{{if .Title}}",
		"unknown_field": "{{.UnknownField}}",
	} {
		t.Run(name, func(t *testing.T) {
			outPath := filepath.Join(dir, name+".html")
			htmlBytes, err := Render(badTmpl, vm)
			if err == nil {
				_ = storage.WriteNew(outPath, htmlBytes)
				t.Fatalf("очікувалася помилка шаблону %q", name)
			}
			if _, statErr := os.Stat(outPath); !os.IsNotExist(statErr) {
				t.Fatalf("неповний HTML-файл %q не мав створюватися", outPath)
			}
		})
	}
}

func TestAnalysisIndependentOfModeAndGeneratedAt(t *testing.T) {
	series, err := analyzer.NewRateSeries("EUR/USD", []float64{0.950, 1.000, 1.100, 1.000, 1.250})
	if err != nil {
		t.Fatal(err)
	}
	ds := storage.NewDataset(series, nil, time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC))
	analysis := series.Analyze()

	onlineVM := BuildViewModel("online", ds, analysis, time.Date(2026, 12, 18, 8, 0, 5, 0, time.UTC))
	offlineVM := BuildViewModel("offline", ds, analysis, time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC))

	if onlineVM.AcquiredAt != offlineVM.AcquiredAt {
		t.Fatalf("acquiredAt не повинен змінюватися: %q проти %q", onlineVM.AcquiredAt, offlineVM.AcquiredAt)
	}
	if onlineVM.GeneratedAt == offlineVM.GeneratedAt {
		t.Fatal("generatedAt мав відрізнятися між запусками")
	}
	if onlineVM.Count != offlineVM.Count ||
		onlineVM.Sum != offlineVM.Sum ||
		onlineVM.Min != offlineVM.Min ||
		onlineVM.Max != offlineVM.Max ||
		onlineVM.Avg != offlineVM.Avg ||
		onlineVM.Trend != offlineVM.Trend {
		t.Fatalf("показники аналізу відрізняються між online та offline")
	}
}
