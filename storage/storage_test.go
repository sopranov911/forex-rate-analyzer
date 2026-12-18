package storage

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sopranov911/forex-rate-analyzer/analyzer"
)

func validJSONFixture() string {
	return `{
  "schemaVersion": 1,
  "variant": "variant-8",
  "subject": "EUR/USD",
  "unit": "одиниць валюти котирування за 1 одиницю базової",
  "source": "generator",
  "acquiredAt": "2026-12-18T10:00:00+02:00",
  "seed": 42,
  "values": [0.950, 1.000, 1.250, 0.950, 0.850]
}`
}

func replaceOnce(t *testing.T, base, oldStr, newStr string) string {
	t.Helper()
	out := strings.Replace(base, oldStr, newStr, 1)
	if out == base {
		t.Fatalf("не вдалося замінити %q у фікстурі", oldStr)
	}
	return out
}

func TestMarshalAndLoadRoundTrip(t *testing.T) {
	inputValues := []float64{0.950, 1.000, 1.250, 0.950, 0.850}
	series, err := analyzer.NewRateSeries("EUR/USD", inputValues)
	if err != nil {
		t.Fatalf("NewRateSeries повернула помилку: %v", err)
	}

	seed := int64(42)
	acquired := time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("EET", 2*3600))
	ds := NewDataset(series, &seed, acquired)

	raw, err := Marshal(ds)
	if err != nil {
		t.Fatalf("Marshal повернула помилку: %v", err)
	}

	loadedDS, loadedSeries, err := Load(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("Load повернула помилку: %v", err)
	}

	if loadedDS.SchemaVersion != SchemaVersion || loadedDS.Variant != VariantID {
		t.Fatalf("метадані схеми/варіанта не збігаються: %+v", loadedDS)
	}
	if loadedDS.Subject != "EUR/USD" || loadedDS.Source != SourceGenerator {
		t.Fatalf("subject або source не збігаються: %+v", loadedDS)
	}
	if loadedDS.AcquiredAt != "2026-12-18T10:00:00+02:00" {
		t.Fatalf("acquiredAt змінився: %q", loadedDS.AcquiredAt)
	}
	if loadedDS.Seed == nil || *loadedDS.Seed != 42 {
		t.Fatalf("очікувався seed 42, отримано: %v", loadedDS.Seed)
	}

	origReport := series.Analyze()
	loadedReport := loadedSeries.Analyze()
	if origReport.Count != loadedReport.Count ||
		math.Abs(origReport.Sum-loadedReport.Sum) > 1e-9 ||
		origReport.Trend != loadedReport.Trend ||
		len(origReport.Repeats) != len(loadedReport.Repeats) {
		t.Fatalf("результат повторного аналізу відрізняється: %+v проти %+v", origReport, loadedReport)
	}

	for i, v := range inputValues {
		if loadedReport.Rates[i] != v {
			t.Errorf("порядок/значення[%d]: отримано %.3f, очікувалося %.3f", i, loadedReport.Rates[i], v)
		}
	}
}

func TestSeedZeroVsOmitted(t *testing.T) {
	series, err := analyzer.NewRateSeries("EUR/USD", []float64{0.9, 1.0, 1.1, 1.2, 1.3})
	if err != nil {
		t.Fatal(err)
	}
	acquired := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	// Випадок 1: явний seed = 0
	zero := int64(0)
	rawZero, err := Marshal(NewDataset(series, &zero, acquired))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawZero), `"seed": 0`) {
		t.Fatalf("у JSON має бути явний \"seed\": 0, отримано:\n%s", rawZero)
	}
	dsZero, _, err := Load(bytes.NewReader(rawZero))
	if err != nil {
		t.Fatal(err)
	}
	if dsZero.Seed == nil || *dsZero.Seed != 0 {
		t.Fatalf("очікувався ненульовий вказівник на 0, отримано %v", dsZero.Seed)
	}

	// Випадок 2: seed відсутній
	rawNil, err := Marshal(NewDataset(series, nil, acquired))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawNil), `"seed"`) {
		t.Fatalf("поле seed не повинно записуватися, якщо не задано:\n%s", rawNil)
	}
	dsNil, _, err := Load(bytes.NewReader(rawNil))
	if err != nil {
		t.Fatal(err)
	}
	if dsNil.Seed != nil {
		t.Fatalf("очікувався nil для відсутнього seed, отримано %v", *dsNil.Seed)
	}
}

func TestSampleCountBoundaries(t *testing.T) {
	makeRates := func(n int) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = 1.000
		}
		return out
	}

	acquired := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	for _, n := range []int{analyzer.MinSamples, analyzer.MaxSamples} {
		series, err := analyzer.NewRateSeries("EUR/USD", makeRates(n))
		if err != nil {
			t.Fatalf("набір із %d значень має прийматися: %v", n, err)
		}
		raw, err := Marshal(NewDataset(series, nil, acquired))
		if err != nil {
			t.Fatalf("Marshal(%d): %v", n, err)
		}
		if _, loaded, err := Load(bytes.NewReader(raw)); err != nil || len(loaded.Values()) != n {
			t.Fatalf("Load(%d) не пройшов: err=%v", n, err)
		}
	}

	// 4 та 101 значення мають відхилятися під час Load.
	fourJSON := replaceOnce(t, validJSONFixture(),
		`[0.950, 1.000, 1.250, 0.950, 0.850]`,
		`[0.950, 1.000, 1.250, 0.950]`,
	)
	if _, _, err := Load(strings.NewReader(fourJSON)); err == nil {
		t.Error("набір із 4 значень мав бути відхилений")
	}

	many := strings.TrimSuffix(strings.Repeat("1.0, ", analyzer.MaxSamples+1), ", ")
	hundredOneJSON := replaceOnce(t, validJSONFixture(),
		`[0.950, 1.000, 1.250, 0.950, 0.850]`,
		"["+many+"]",
	)
	if _, _, err := Load(strings.NewReader(hundredOneJSON)); err == nil {
		t.Error("набір із 101 значення мав бути відхилений")
	}
}

func TestLoadAllowsTrailingWhitespace(t *testing.T) {
	withSpaces := validJSONFixture() + "\n   \t\r\n"
	if _, _, err := Load(strings.NewReader(withSpaces)); err != nil {
		t.Fatalf("пробіли після єдиного JSON-документа мають бути дозволені: %v", err)
	}
}

func TestLoadInvalidCases(t *testing.T) {
	base := validJSONFixture()

	cases := map[string]string{
		"empty":         "",
		"broken":        "{",
		"null_doc":      "null",
		"second_doc":    base + " {}",
		"trailing_text": base + " зайвий текст",
		"unknown_field": replaceOnce(t, base, `"schemaVersion": 1,`, `"schemaVersion": 1, "extra": 123,`),
		"bad_schema":    replaceOnce(t, base, `"schemaVersion": 1`, `"schemaVersion": 2`),
		"bad_variant":   replaceOnce(t, base, `"variant-8"`, `"variant-9"`),
		"bad_source":    replaceOnce(t, base, `"generator"`, `"api"`),
		"empty_unit":    replaceOnce(t, base, `"одиниць валюти котирування за 1 одиницю базової"`, `"   "`),
		"bad_time":      replaceOnce(t, base, `"2026-12-18T10:00:00+02:00"`, `"2026-12-18 10:00:00"`),
		"missing_time":  replaceOnce(t, base, `"acquiredAt": "2026-12-18T10:00:00+02:00",`, ""),
		"missing_subj":  replaceOnce(t, base, `"subject": "EUR/USD",`, ""),
		"wrong_type":    replaceOnce(t, base, `"schemaVersion": 1`, `"schemaVersion": "1"`),
		"string_value":  replaceOnce(t, base, `0.950`, `"0.950"`),
		"null_value":    replaceOnce(t, base, `0.950`, `null`),
		"below_range":   replaceOnce(t, base, `0.850`, `0.499`),
		"above_range":   replaceOnce(t, base, `1.250`, `2.001`),
		"bad_subject":   replaceOnce(t, base, `"EUR/USD"`, `"eur/usd"`),
		"too_large":     strings.Repeat(" ", MaxInputBytes+1),
	}

	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := Load(strings.NewReader(payload)); err == nil {
				t.Errorf("кейс %q мав бути відхилений, але помилку не повернуто", name)
			}
		})
	}
}

func TestMarshalRejectsNonFinite(t *testing.T) {
	ds := Dataset{
		SchemaVersion: SchemaVersion,
		Variant:       VariantID,
		Subject:       "EUR/USD",
		Unit:          RateUnit,
		Source:        SourceGenerator,
		AcquiredAt:    "2026-12-18T10:00:00Z",
		Values:        []float64{1.0, math.NaN(), 1.1, 1.2, 1.3},
	}
	if _, err := Marshal(ds); err == nil {
		t.Error("Marshal мала відхилити NaN")
	}
}

func TestLoadFileErrorsAndWriteNewProtection(t *testing.T) {
	dir := t.TempDir()

	// Відсутній файл
	if _, _, err := LoadFile(filepath.Join(dir, "absent.json")); err == nil {
		t.Error("очікувалася помилка для відсутнього файлу")
	}

	// Каталог замість файла
	if _, _, err := LoadFile(dir); err == nil {
		t.Error("очікувалася помилка для каталогу замість файлу")
	}

	// Захист наявного файла від перезапису
	existing := filepath.Join(dir, "existing.json")
	original := []byte("попередній вміст")
	if err := WriteNew(existing, original); err != nil {
		t.Fatalf("первинний запис не вдався: %v", err)
	}
	if err := WriteNew(existing, []byte("новий вміст")); err == nil {
		t.Fatal("очікувалася відмова при спробі перезапису")
	}
	got, err := os.ReadFile(existing)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("попередній файл змінено: got=%q, err=%v", got, err)
	}

	// Відсутній батьківський каталог
	missingParent := filepath.Join(dir, "no-such-dir", "out.json")
	if err := WriteNew(missingParent, []byte("data")); err == nil {
		t.Fatal("очікувалася помилка для відсутнього батьківського каталогу")
	}
	if _, err := os.Stat(missingParent); !os.IsNotExist(err) {
		t.Fatalf("файл у відсутньому каталозі не мав створюватися: %v", err)
	}
}
