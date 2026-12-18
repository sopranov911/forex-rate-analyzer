package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixedGenerator(rates []float64, calls *int) rateGenerator {
	return func(count int, subject string, seed *int64) ([]float64, error) {
		*calls++
		out := make([]float64, len(rates))
		copy(out, rates)
		return out, nil
	}
}

func fixedClock(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func extractAnalysisSection(t *testing.T, output string) string {
	t.Helper()
	idx := strings.Index(output, "Отримані курси для")
	if idx == -1 {
		t.Fatalf("не знайдено блок аналізу у виводі:\n%s", output)
	}
	return output[idx:]
}

func TestLegacyOnlineCallWithoutMode(t *testing.T) {
	rates := []float64{0.950, 1.000, 1.250, 0.950, 0.850}
	calls := 0
	t1 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("EET", 2*3600))

	var stdout, stderr bytes.Buffer
	code := runWith(
		[]string{"analyze", "--count", "5", "--subject", "EUR/USD", "--seed", "42"},
		&stdout, &stderr,
		fixedGenerator(rates, &calls),
		fixedClock(t1),
	)
	if code != 0 {
		t.Fatalf("очікувався код 0, отримано %d; stderr=%s", code, stderr.String())
	}
	if calls != 1 {
		t.Fatalf("очікувався 1 виклик генератора, отримано %d", calls)
	}
	out := stdout.String()
	for _, want := range []string{
		"Режим запуску: online",
		"Походження даних: generator",
		"Seed: 42",
		"Мінімум: 0.850",
		"Максимум: 1.250",
		"Сума:     5.000",
		"Середнє:  1.000",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("у виводі відсутній рядок %q:\n%s", want, out)
		}
	}
}

func TestOnlineSaveAndOfflineReadWithoutGenerator(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	rates := []float64{0.950, 1.000, 1.250, 0.950, 0.850, 1.100}
	onlineCalls := 0
	t1 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("EET", 2*3600))
	t2 := time.Date(2026, 12, 18, 15, 0, 0, 0, time.FixedZone("EET", 2*3600))

	// 1. Збереження у типовий dataset.json у режимі online.
	var outOnline, errOnline bytes.Buffer
	code := runWith(
		[]string{"analyze", "--mode", "online", "--count", "6", "--subject", "EUR/USD", "--seed", "7", "--save", "dataset.json"},
		&outOnline, &errOnline,
		fixedGenerator(rates, &onlineCalls),
		fixedClock(t1),
	)
	if code != 0 || onlineCalls != 1 {
		t.Fatalf("online failed: code=%d, calls=%d, stderr=%s", code, onlineCalls, errOnline.String())
	}

	// 2. Окремий запуск offline БЕЗ --input: генератор не повинен викликатися.
	offlineCalls := 0
	var outOffline, errOffline bytes.Buffer
	code = runWith(
		[]string{"analyze", "--mode", "offline"},
		&outOffline, &errOffline,
		fixedGenerator(nil, &offlineCalls),
		fixedClock(t2),
	)
	if code != 0 {
		t.Fatalf("offline без --input failed: code=%d, stderr=%s", code, errOffline.String())
	}
	if offlineCalls != 0 {
		t.Fatalf("у режимі offline генератор викликано %d разів (очікувалося 0)", offlineCalls)
	}

	offlineText := outOffline.String()
	if !strings.Contains(offlineText, "Режим запуску: offline") ||
		!strings.Contains(offlineText, "Походження даних: generator") ||
		!strings.Contains(offlineText, "Час отримання набору: 2026-12-18T10:00:00+02:00") {
		t.Fatalf("неправильні метадані offline:\n%s", offlineText)
	}

	onlineSection := extractAnalysisSection(t, outOnline.String())
	offlineSection := extractAnalysisSection(t, offlineText)
	if onlineSection != offlineSection {
		t.Fatalf("аналіз відрізняється між online та offline:\n--- ONLINE ---\n%s\n--- OFFLINE ---\n%s", onlineSection, offlineSection)
	}

	// 3. Явний --input і генерація HTML-звіту у режимі offline.
	reportPath := filepath.Join(dir, "report-offline.html")
	var outReport, errReport bytes.Buffer
	code = runWith(
		[]string{"analyze", "--mode", "offline", "--input", filepath.Join(dir, "dataset.json"), "--report", reportPath},
		&outReport, &errReport,
		fixedGenerator(nil, &offlineCalls),
		fixedClock(t2),
	)
	if code != 0 || offlineCalls != 0 {
		t.Fatalf("offline з --input/--report failed: code=%d, calls=%d, stderr=%s", code, offlineCalls, errReport.String())
	}
	htmlBytes, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("HTML-звіт не створено: %v", err)
	}
	htmlStr := string(htmlBytes)
	if !strings.Contains(htmlStr, "2026-12-18T10:00:00&#43;02:00") ||
		!strings.Contains(htmlStr, "2026-12-18T15:00:00&#43;02:00") {
		t.Fatalf("у HTML мають бути окремі часи отримання набору та створення звіту")
	}
}

func TestCLIValidationErrorsExitCode2(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	cases := map[string][]string{
		"offline_with_seed":       {"analyze", "--mode", "offline", "--seed", "42"},
		"offline_with_seed_zero":  {"analyze", "--mode", "offline", "--seed", "0"},
		"offline_with_count":      {"analyze", "--mode", "offline", "--count", "5"},
		"offline_with_subject":    {"analyze", "--mode", "offline", "--subject", "EUR/USD"},
		"offline_with_save":       {"analyze", "--mode", "offline", "--save", "out.json"},
		"online_with_input":       {"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--input", "dataset.json"},
		"online_with_empty_input": {"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--input="},
		"offline_empty_input":     {"analyze", "--mode", "offline", "--input="},
		"online_empty_save":       {"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--save="},
		"online_empty_report":     {"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--report="},
		"unknown_mode":            {"analyze", "--mode", "batch"},
		"extra_positional":        {"analyze", "--mode", "offline", "extra"},
		"same_save_and_report":    {"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--save", "same.out", "--report", "same.out"},
		"same_input_and_report":   {"analyze", "--mode", "offline", "--input", "dataset.json", "--report", "dataset.json"},
	}

	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			calls := 0
			var stdout, stderr bytes.Buffer
			code := runWith(args, &stdout, &stderr, fixedGenerator(nil, &calls), fixedClock(time.Now()))
			if code != 2 {
				t.Errorf("очікувався код 2, отримано %d; stderr=%s", code, stderr.String())
			}
			if calls != 0 {
				t.Errorf("генератор не повинен викликатися при помилці CLI")
			}
		})
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("при помилках CLI не мають створюватися файли, знайдено: %v", entries)
	}
}

func TestCLIFileAndPartialFailureScenarios(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	rates := []float64{0.950, 1.000, 1.100, 1.200, 0.850}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	// 1. Відсутній вхідний файл -> код 1
	calls := 0
	var stdout, stderr bytes.Buffer
	if code := runWith([]string{"analyze", "--mode", "offline", "--input", "missing.json"}, &stdout, &stderr, fixedGenerator(nil, &calls), fixedClock(now)); code != 1 {
		t.Fatalf("відсутній файл: очікувався код 1, отримано %d", code)
	}

	// 2. Каталог замість файла -> код 1
	subDir := filepath.Join(dir, "folder")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runWith([]string{"analyze", "--mode", "offline", "--input", subDir}, &stdout, &stderr, fixedGenerator(nil, &calls), fixedClock(now)); code != 1 {
		t.Fatalf("каталог замість файла: очікувався код 1, отримано %d", code)
	}

	// 3. Існуючий файл для --save не перезаписується -> код 1
	existing := filepath.Join(dir, "keep.json")
	original := []byte("ORIGINAL")
	if err := os.WriteFile(existing, original, 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runWith([]string{"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--save", existing}, &stdout, &stderr, fixedGenerator(rates, &calls), fixedClock(now)); code != 1 {
		t.Fatalf("наявний файл: очікувався код 1, отримано %d", code)
	}
	after, err := os.ReadFile(existing)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatalf("наявний файл пошкоджено: got=%q, err=%v", after, err)
	}

	// 4. Часткова невдача: JSON збережено, але шлях HTML недоступний (відсутній каталог) -> код 1 + явне повідомлення.
	savedJSON := filepath.Join(dir, "saved.json")
	badHTML := filepath.Join(dir, "no-such-dir", "report.html")
	stdout.Reset()
	stderr.Reset()
	if code := runWith(
		[]string{"analyze", "--mode", "online", "--count", "5", "--subject", "EUR/USD", "--save", savedJSON, "--report", badHTML},
		&stdout, &stderr, fixedGenerator(rates, &calls), fixedClock(now),
	); code != 1 {
		t.Fatalf("часткова невдача: очікувався код 1, отримано %d", code)
	}
	if _, err := os.Stat(savedJSON); err != nil {
		t.Fatalf("JSON-файл мав бути збережений: %v", err)
	}
	if !strings.Contains(stderr.String(), fmt.Sprintf("%q", savedJSON)) || !strings.Contains(stderr.String(), "уже створено") {
		t.Fatalf("у stderr має бути явно повідомлено про вже створений JSON %q:\n%s", savedJSON, stderr.String())
	}
	if strings.Contains(stdout.String(), "HTML-звіт збережено") {
		t.Fatalf("не можна повідомляти про успіх запису HTML:\n%s", stdout.String())
	}
}
