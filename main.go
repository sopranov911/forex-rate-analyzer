package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/exchange"
	"github.com/sopranov911/forex-rate-analyzer/analyzer"
)

const (
	appName     = "forex-rate-analyzer"
	appVersion  = "1.0.0"
	variantInfo = "Варіант 8. Курс валютної пари (діапазон 0.500 - 2.000)"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Помилка: не вказано підкоманду. Використайте 'help' для перегляду довідки.")
		return 2
	}

	switch args[0] {
	case "help", "-h", "--help":
		if len(args) > 1 {
			fmt.Fprintln(stderr, "Помилка: підкоманда 'help' не приймає додаткових аргументів.")
			return 2
		}
		printHelp(stdout)
		return 0

	case "version":
		if len(args) > 1 {
			fmt.Fprintln(stderr, "Помилка: підкоманда 'version' не приймає додаткових аргументів.")
			return 2
		}
		fmt.Fprintf(stdout, "%s v%s (%s)\n", appName, appVersion, variantInfo)
		return 0

	case "analyze":
		return runAnalyze(args[1:], stdout, stderr)

	default:
		fmt.Fprintf(stderr, "Помилка: невідома підкоманда %q. Використайте 'help' для перегляду доступних команд.\n", args[0])
		return 2
	}
}

func printHelp(w io.Writer) {
	fmt.Fprintf(w, "%s — %s\n\n", appName, variantInfo)
	fmt.Fprintln(w, "Використання:")
	fmt.Fprintf(w, "  %s analyze --count <5..100> --subject <валютна_пара> [--seed <число>]\n", appName)
	fmt.Fprintf(w, "  %s help\n", appName)
	fmt.Fprintf(w, "  %s version\n\n", appName)
	fmt.Fprintln(w, "Підкоманди:")
	fmt.Fprintln(w, "  analyze   Згенерувати та проаналізувати серію курсів валютної пари")
	fmt.Fprintln(w, "  help      Показати цю довідку")
	fmt.Fprintln(w, "  version   Показати версію утиліти")
	fmt.Fprintln(w, "\nПриклади:")
	fmt.Fprintf(w, "  %s analyze --count 20 --subject \"EUR/USD\"\n", appName)
	fmt.Fprintf(w, "  %s analyze --count 20 --subject \"EUR/USD\" --seed 42\n", appName)
}

func runAnalyze(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	var flagOut bytes.Buffer
	fs.SetOutput(&flagOut)

	count := fs.Int("count", 0, "Кількість значень для генерації (від 5 до 100, обов'язковий)")
	subject := fs.String("subject", "", "Валютна пара, наприклад EUR/USD (до 100 символів, обов'язковий)")
	seed := fs.Int64("seed", 0, "Фіксований seed для відтворюваної генерації (необов'язковий)")

	fs.Usage = func() {
		fmt.Fprintf(&flagOut, "%s — %s\n\n", appName, variantInfo)
		fmt.Fprintf(&flagOut, "Використання: %s analyze --count <5..100> --subject <пара> [--seed <число>]\n\nПрапорці:\n", appName)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, flagOut.String())
			return 0
		}
		fmt.Fprintf(stderr, "Помилка аргументів: %s", flagOut.String())
		return 2
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "Помилка: виявлено зайві позиційні аргументи: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	hasCount := false
	hasSubject := false
	hasSeed := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "count":
			hasCount = true
		case "subject":
			hasSubject = true
		case "seed":
			hasSeed = true
		}
	})

	if !hasCount {
		fmt.Fprintln(stderr, "Помилка: відсутній обов'язковий прапорець --count.")
		return 2
	}
	if *count < analyzer.MinSamples || *count > analyzer.MaxSamples {
		fmt.Fprintf(stderr, "Помилка: --count має бути цілим числом від %d до %d (отримано %d).\n", analyzer.MinSamples, analyzer.MaxSamples, *count)
		return 2
	}

	if !hasSubject {
		fmt.Fprintln(stderr, "Помилка: відсутній обов'язковий прапорець --subject.")
		return 2
	}
	cleanedSubject := strings.TrimSpace(*subject)
	if cleanedSubject == "" {
		fmt.Fprintln(stderr, "Помилка: значення --subject не може бути порожнім.")
		return 2
	}
	if utf8.RuneCountInString(cleanedSubject) > analyzer.MaxPairLength {
		fmt.Fprintf(stderr, "Помилка: довжина --subject не повинна перевищувати %d символів.\n", analyzer.MaxPairLength)
		return 2
	}

	var (
		rawRates []float64
		err      error
	)
	if hasSeed {
		rawRates, err = exchange.GenerateWithSeed(*count, cleanedSubject, *seed)
	} else {
		rawRates, err = exchange.Generate(*count, cleanedSubject)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Помилка генератора: %v\n", err)
		return 1
	}

	series, err := analyzer.NewRateSeries(cleanedSubject, rawRates)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка валідації даних: %v\n", err)
		return 1
	}

	report := series.Analyze()
	printReport(stdout, report)
	return 0
}

func printReport(w io.Writer, report analyzer.AnalysisReport) {
	fmt.Fprintf(w, "Отримані курси для %s (%d елементів):\n", report.Pair, report.Count)
	for i, v := range report.Rates {
		fmt.Fprintf(w, "[%d] %.3f\n", i+1, v)
	}

	fmt.Fprintln(w, "\n--- РЕЗУЛЬТАТИ ---")
	fmt.Fprintf(w, "Мінімум: %.3f\n", report.Min)
	fmt.Fprintf(w, "Максимум: %.3f\n", report.Max)
	fmt.Fprintf(w, "Сума:     %.3f\n", report.Sum)
	fmt.Fprintf(w, "Середнє:  %.3f\n", report.Avg)

	fmt.Fprintln(w, "\nДинаміка курсу:")
	fmt.Fprintf(w, " - Зростання: %d разів\n", report.Trend.Increased)
	fmt.Fprintf(w, " - Спадання:  %d разів\n", report.Trend.Decreased)
	if report.Trend.Unchanged > 0 {
		fmt.Fprintf(w, " - Без змін:  %d разів\n", report.Trend.Unchanged)
	}

	fmt.Fprintln(w, "\nРозподіл за категоріями:")
	for _, cat := range report.Categories {
		fmt.Fprintf(w, " - %-16s: %d\n", cat.Name, cat.Count)
	}

	fmt.Fprintln(w, "\nПовтори:")
	if len(report.Repeats) == 0 {
		fmt.Fprintln(w, "Повторів немає.")
	} else {
		for _, dup := range report.Repeats {
			fmt.Fprintf(w, " - %.3f (зустрічається %d разів)\n", dup.Rate, dup.Count)
		}
	}
}
