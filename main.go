package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/exchange"
	"github.com/sopranov911/forex-rate-analyzer/analyzer"
)

const (
	appName     = "forex-rate-analyzer"
	appVersion  = "1.0.0"
	variantInfo = "Варіант 8. Курс валютної пари (діапазон 0.500 - 2.000)"
)

// ExchangeRequest містить провалідовані параметри запуску аналізу.
type ExchangeRequest struct {
	Subject string
	Count   int
	Seed    *int64
}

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
	fmt.Fprintf(w, "  %s analyze --count <5..100> --subject <XXX/YYY> [--seed <число>]\n", appName)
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

func printAnalyzeHelp(w io.Writer) {
	fmt.Fprintf(w, "%s — %s\n\n", appName, variantInfo)
	fmt.Fprintf(w, "Використання: %s analyze --count <5..100> --subject <XXX/YYY> [--seed <число>]\n\n", appName)
	fmt.Fprintln(w, "Прапорці:")
	fmt.Fprintln(w, "  --count int       Кількість значень для генерації (від 5 до 100, обов'язковий)")
	fmt.Fprintln(w, "  --subject string  Валютна пара у форматі XXX/YYY, наприклад EUR/USD (обов'язковий)")
	fmt.Fprintln(w, "  --seed int        Фіксований seed для відтворюваної генерації (необов'язковий)")
}

// validate розбирає прапорці підкоманди analyze, перевіряє їх коректність
// та повертає готовий ExchangeRequest або помилку.
func validate(args []string) (ExchangeRequest, error) {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	count := fs.Int("count", 0, "Кількість значень для генерації (від 5 до 100, обов'язковий)")
	subject := fs.String("subject", "", "Валютна пара у форматі XXX/YYY, наприклад EUR/USD (обов'язковий)")
	seed := fs.Int64("seed", 0, "Фіксований seed для відтворюваної генерації (необов'язковий)")

	if err := fs.Parse(args); err != nil {
		return ExchangeRequest{}, err
	}

	if fs.NArg() > 0 {
		return ExchangeRequest{}, fmt.Errorf("виявлено зайві позиційні аргументи: %s", strings.Join(fs.Args(), " "))
	}

	var hasCount, hasSubject, hasSeed bool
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
		return ExchangeRequest{}, errors.New("відсутній обов'язковий прапорець --count")
	}
	if *count < analyzer.MinSamples || *count > analyzer.MaxSamples {
		return ExchangeRequest{}, fmt.Errorf(
			"--count має бути цілим числом від %d до %d (отримано %d)",
			analyzer.MinSamples, analyzer.MaxSamples, *count,
		)
	}

	if !hasSubject {
		return ExchangeRequest{}, errors.New("відсутній обов'язковий прапорець --subject")
	}
	pair, err := analyzer.NewCurrencyPair(*subject)
	if err != nil {
		return ExchangeRequest{}, fmt.Errorf("некоректний --subject: %w", err)
	}

	var seedPtr *int64
	if hasSeed {
		seedVal := *seed
		seedPtr = &seedVal
	}

	return ExchangeRequest{
		Subject: pair.String(),
		Count:   *count,
		Seed:    seedPtr,
	}, nil
}

func runAnalyze(args []string, stdout, stderr io.Writer) int {
	req, err := validate(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printAnalyzeHelp(stdout)
			return 0
		}
		fmt.Fprintf(stderr, "Помилка аргументів: %v\n", err)
		return 2
	}

	var rawRates []float64
	if req.Seed != nil {
		rawRates, err = exchange.GenerateWithSeed(req.Count, req.Subject, *req.Seed)
	} else {
		rawRates, err = exchange.Generate(req.Count, req.Subject)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Помилка генератора: %v\n", err)
		return 1
	}

	series, err := analyzer.NewRateSeries(req.Subject, rawRates)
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