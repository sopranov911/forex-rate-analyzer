package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/exchange"
	"github.com/sopranov911/forex-rate-analyzer/analyzer"
	"github.com/sopranov911/forex-rate-analyzer/report"
	"github.com/sopranov911/forex-rate-analyzer/storage"
)

const (
	appName     = "forex-rate-analyzer"
	appVersion  = "1.0.0"
	variantInfo = "Варіант 8. Курс валютної пари (діапазон 0.500 - 2.000)"

	modeOnline  = "online"
	modeOffline = "offline"
)

// ExchangeRequest містить провалідовані параметри запуску підкоманди analyze.
type ExchangeRequest struct {
	Mode       string
	Subject    string
	Count      int
	Seed       *int64
	SavePath   string
	InputPath  string
	ReportPath string
}

type rateGenerator func(count int, subject string, seed *int64) ([]float64, error)

func defaultGenerator(count int, subject string, seed *int64) ([]float64, error) {
	if seed != nil {
		return exchange.GenerateWithSeed(count, subject, *seed)
	}
	return exchange.Generate(count, subject)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWith(args, stdout, stderr, defaultGenerator, time.Now)
}

func runWith(args []string, stdout, stderr io.Writer, gen rateGenerator, clock func() time.Time) int {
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
		return runAnalyzeWith(args[1:], stdout, stderr, gen, clock)

	default:
		fmt.Fprintf(stderr, "Помилка: невідома підкоманда %q. Використайте 'help' для перегляду доступних команд.\n", args[0])
		return 2
	}
}

func printHelp(w io.Writer) {
	fmt.Fprintf(w, "%s — %s\n\n", appName, variantInfo)
	fmt.Fprintln(w, "Використання:")
	fmt.Fprintf(w, "  %s analyze [--mode online] --count <5..100> --subject <XXX/YYY> [--seed <число>] [--save <шлях.json>] [--report <шлях.html>]\n", appName)
	fmt.Fprintf(w, "  %s analyze --mode offline [--input <шлях.json>] [--report <шлях.html>]\n", appName)
	fmt.Fprintf(w, "  %s help\n", appName)
	fmt.Fprintf(w, "  %s version\n\n", appName)
	fmt.Fprintln(w, "Підкоманди:")
	fmt.Fprintln(w, "  analyze   Отримати або завантажити з JSON серію курсів і проаналізувати її")
	fmt.Fprintln(w, "  help      Показати цю довідку")
	fmt.Fprintln(w, "  version   Показати версію утиліти")
	fmt.Fprintln(w, "\nРежими analyze:")
	fmt.Fprintln(w, "  online    Типовий режим: генерує набір навчальним генератором (за замовчуванням без --mode)")
	fmt.Fprintf(w, "  offline   Читає первинний JSON-набір без генератора (типовий шлях: %s від поточного каталогу)\n", storage.DefaultInputPath)
	fmt.Fprintln(w, "  Наявні файли для --save і --report не перезаписуються.")
	fmt.Fprintln(w, "\nПриклади:")
	fmt.Fprintf(w, "  %s analyze --count 20 --subject \"EUR/USD\" --seed 42\n", appName)
	fmt.Fprintf(w, "  %s analyze --mode online --count 20 --subject \"EUR/USD\" --seed 42 --save dataset.json\n", appName)
	fmt.Fprintf(w, "  %s analyze --mode offline\n", appName)
	fmt.Fprintf(w, "  %s analyze --mode offline --input dataset.json --report report-offline.html\n", appName)
}

func printAnalyzeHelp(w io.Writer) {
	fmt.Fprintf(w, "%s — %s\n\n", appName, variantInfo)
	fmt.Fprintln(w, "Використання:")
	fmt.Fprintf(w, "  %s analyze [--mode online] --count <5..100> --subject <XXX/YYY> [--seed <число>] [--save <шлях.json>] [--report <шлях.html>]\n", appName)
	fmt.Fprintf(w, "  %s analyze --mode offline [--input <шлях.json>] [--report <шлях.html>]\n\n", appName)
	fmt.Fprintln(w, "Прапорці:")
	fmt.Fprintln(w, "  --mode string     Режим роботи: online (за замовчуванням) або offline")
	fmt.Fprintln(w, "  --count int       [online] Кількість значень (від 5 до 100, обов'язковий)")
	fmt.Fprintln(w, "  --subject string  [online] Валютна пара XXX/YYY, наприклад EUR/USD (обов'язковий)")
	fmt.Fprintln(w, "  --seed int        [online] Фіксований seed для відтворюваної генерації (необов'язковий)")
	fmt.Fprintln(w, "  --save string     [online] Шлях до нового JSON-файла (перезапис заборонено)")
	fmt.Fprintf(w, "  --input string    [offline] Шлях до JSON-файла (за замовчуванням %s від поточного каталогу)\n", storage.DefaultInputPath)
	fmt.Fprintln(w, "  --report string   [online/offline] Шлях до нового HTML-звіту (перезапис заборонено)")
	fmt.Fprintln(w, "\nПримітка: неіснуючі батьківські каталоги автоматично не створюються; наявні вихідні файли не перезаписуються.")
}

// validate розбирає прапорці підкоманди analyze, перевіряє їх сумісність
// із режимом та повертає готовий ExchangeRequest або помилку.
func validate(args []string) (ExchangeRequest, error) {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	modeFlag := fs.String("mode", modeOnline, "Режим роботи: online або offline")
	count := fs.Int("count", 0, "Кількість значень для генерації (від 5 до 100)")
	subject := fs.String("subject", "", "Валютна пара у форматі XXX/YYY")
	seed := fs.Int64("seed", 0, "Фіксований seed для генерації")
	savePath := fs.String("save", "", "Шлях нового JSON-файла")
	inputPath := fs.String("input", "", "Шлях вхідного JSON-файла")
	reportPath := fs.String("report", "", "Шлях нового HTML-файла")

	if err := fs.Parse(args); err != nil {
		return ExchangeRequest{}, err
	}

	if fs.NArg() > 0 {
		return ExchangeRequest{}, fmt.Errorf("виявлено зайві позиційні аргументи: %s", strings.Join(fs.Args(), " "))
	}

	var hasMode, hasCount, hasSubject, hasSeed, hasSave, hasInput, hasReport bool
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "mode":
			hasMode = true
		case "count":
			hasCount = true
		case "subject":
			hasSubject = true
		case "seed":
			hasSeed = true
		case "save":
			hasSave = true
		case "input":
			hasInput = true
		case "report":
			hasReport = true
		}
	})

	mode := modeOnline
	if hasMode {
		mode = *modeFlag
	}

	if hasReport && strings.TrimSpace(*reportPath) == "" {
		return ExchangeRequest{}, errors.New("шлях --report не може бути порожнім")
	}

	switch mode {
	case modeOnline:
		if hasInput {
			return ExchangeRequest{}, errors.New("прапорець --input заборонений у режимі online")
		}
		if hasSave && strings.TrimSpace(*savePath) == "" {
			return ExchangeRequest{}, errors.New("шлях --save не може бути порожнім")
		}
		if !hasCount {
			return ExchangeRequest{}, errors.New("відсутній обов'язковий прапорець --count для режиму online")
		}
		if *count < analyzer.MinSamples || *count > analyzer.MaxSamples {
			return ExchangeRequest{}, fmt.Errorf(
				"--count має бути цілим числом від %d до %d (отримано %d)",
				analyzer.MinSamples, analyzer.MaxSamples, *count,
			)
		}
		if !hasSubject {
			return ExchangeRequest{}, errors.New("відсутній обов'язковий прапорець --subject для режиму online")
		}
		pair, err := analyzer.NewCurrencyPair(*subject)
		if err != nil {
			return ExchangeRequest{}, fmt.Errorf("некоректний --subject: %w", err)
		}
		if hasSave && hasReport && samePath(*savePath, *reportPath) {
			return ExchangeRequest{}, errors.New("шляхи --save та --report не можуть збігатися")
		}

		var seedPtr *int64
		if hasSeed {
			seedVal := *seed
			seedPtr = &seedVal
		}

		return ExchangeRequest{
			Mode:       modeOnline,
			Subject:    pair.String(),
			Count:      *count,
			Seed:       seedPtr,
			SavePath:   *savePath,
			ReportPath: *reportPath,
		}, nil

	case modeOffline:
		if hasCount {
			return ExchangeRequest{}, errors.New("прапорець --count заборонений у режимі offline")
		}
		if hasSubject {
			return ExchangeRequest{}, errors.New("прапорець --subject заборонений у режимі offline")
		}
		if hasSeed {
			return ExchangeRequest{}, errors.New("прапорець --seed заборонений у режимі offline")
		}
		if hasSave {
			return ExchangeRequest{}, errors.New("прапорець --save заборонений у режимі offline")
		}
		if hasInput && strings.TrimSpace(*inputPath) == "" {
			return ExchangeRequest{}, errors.New("шлях --input не може бути порожнім")
		}

		resolvedInput := storage.DefaultInputPath
		if hasInput {
			resolvedInput = *inputPath
		}
		if hasReport && samePath(resolvedInput, *reportPath) {
			return ExchangeRequest{}, errors.New("шляхи --input та --report не можуть збігатися")
		}

		return ExchangeRequest{
			Mode:       modeOffline,
			InputPath:  resolvedInput,
			ReportPath: *reportPath,
		}, nil

	default:
		return ExchangeRequest{}, fmt.Errorf("невідомий режим %q (допустимі: online, offline)", mode)
	}
}

func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	if errA != nil {
		absA = filepath.Clean(a)
	}
	absB, errB := filepath.Abs(b)
	if errB != nil {
		absB = filepath.Clean(b)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(absA), filepath.Clean(absB))
	}
	return filepath.Clean(absA) == filepath.Clean(absB)
}

func runAnalyzeWith(args []string, stdout, stderr io.Writer, gen rateGenerator, clock func() time.Time) int {
	req, err := validate(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printAnalyzeHelp(stdout)
			return 0
		}
		fmt.Fprintf(stderr, "Помилка аргументів: %v\n", err)
		return 2
	}

	var (
		ds     storage.Dataset
		series analyzer.RateSeries
	)

	if req.Mode == modeOnline {
		rawRates, genErr := gen(req.Count, req.Subject, req.Seed)
		if genErr != nil {
			fmt.Fprintf(stderr, "Помилка генератора: %v\n", genErr)
			return 1
		}
		series, err = analyzer.NewRateSeries(req.Subject, rawRates)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка валідації даних: %v\n", err)
			return 1
		}
		ds = storage.NewDataset(series, req.Seed, clock())
	} else {
		ds, series, err = storage.LoadFile(req.InputPath)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка завантаження даних: %v\n", err)
			return 1
		}
	}

	analysis := series.Analyze()

	// Підготовка обох вихідних файлів у пам'яті до будь-якого запису на диск.
	var jsonBytes []byte
	if req.SavePath != "" {
		jsonBytes, err = storage.Marshal(ds)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка підготовки JSON: %v\n", err)
			return 1
		}
	}

	var htmlBytes []byte
	if req.ReportPath != "" {
		vm := report.BuildViewModel(req.Mode, ds, analysis, clock())
		htmlBytes, err = report.RenderDefault(vm)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка підготовки HTML-звіту: %v\n", err)
			return 1
		}
	}

	// Запис JSON першим, потім HTML (без гарантії транзакційності).
	jsonSaved := false
	if req.SavePath != "" {
		if writeErr := storage.WriteNew(req.SavePath, jsonBytes); writeErr != nil {
			fmt.Fprintf(stderr, "Помилка збереження JSON: %v\n", writeErr)
			return 1
		}
		jsonSaved = true
	}

	if req.ReportPath != "" {
		if writeErr := storage.WriteNew(req.ReportPath, htmlBytes); writeErr != nil {
			if jsonSaved {
				fmt.Fprintf(stderr, "Помилка збереження HTML-звіту %q: %v. Увага: JSON-файл %q уже створено (операція виконана частково).\n", req.ReportPath, writeErr, req.SavePath)
			} else {
				fmt.Fprintf(stderr, "Помилка збереження HTML-звіту: %v\n", writeErr)
			}
			return 1
		}
	}

	if req.SavePath != "" {
		fmt.Fprintf(stdout, "JSON-набір збережено: %s\n", req.SavePath)
	}
	if req.ReportPath != "" {
		fmt.Fprintf(stdout, "HTML-звіт збережено: %s\n", req.ReportPath)
	}

	printReport(stdout, req.Mode, ds, analysis)
	return 0
}

func printReport(w io.Writer, mode string, ds storage.Dataset, report analyzer.AnalysisReport) {
	fmt.Fprintf(w, "Режим запуску: %s\n", mode)
	fmt.Fprintf(w, "Походження даних: %s\n", ds.Source)
	fmt.Fprintf(w, "Час отримання набору: %s\n", ds.AcquiredAt)
	if ds.Seed != nil {
		fmt.Fprintf(w, "Seed: %d\n", *ds.Seed)
	} else {
		fmt.Fprintln(w, "Seed: не задано")
	}

	fmt.Fprintf(w, "\nОтримані курси для %s (%d елементів):\n", report.Pair, report.Count)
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
