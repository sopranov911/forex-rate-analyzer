package analyzer

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

const (
	// MinSamples і MaxSamples визначають допустиму кількість курсів у вибірці.
	MinSamples = 5
	MaxSamples = 100

	// MinRate і MaxRate визначають предметний діапазон курсу валютної пари (Варіант 8).
	MinRate = 0.500
	MaxRate = 2.000

	// MaxPairLength обмежує довжину назви валютної пари.
	MaxPairLength = 100
)

const (
	CategoryLow         = "низький"
	CategoryBelowParity = "нижче паритету"
	CategoryAboveParity = "вище паритету"
	CategoryHigh        = "високий"
)

var currencyPairPattern = regexp.MustCompile(`^[A-Z]{3}/[A-Z]{3}$`)

// CurrencyPair подає валідовану назву валютної пари (наприклад, "EUR/USD").
type CurrencyPair string

// NewCurrencyPair очищає рядок від крайніх пробілів та перевіряє обмеження довжини.
func NewCurrencyPair(raw string) (CurrencyPair, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", errors.New("валютна пара не може бути порожньою")
	}
	if !currencyPairPattern.MatchString(cleaned) {
		return "", errors.New("валютна пара має бути у форматі XXX/YYY з великих латинських літер (наприклад, EUR/USD)")
	}
	return CurrencyPair(cleaned), nil
}

// String повертає рядкове подання валютної пари.
func (p CurrencyPair) String() string {
	return string(p)
}

// RateSeries інкапсулює валідовану серію курсів для конкретної валютної пари.
type RateSeries struct {
	pair   CurrencyPair
	values []float64
}

// NewRateSeries перевіряє інваріанти вибірки та створює безпечну копію серії курсів.
func NewRateSeries(rawPair string, values []float64) (RateSeries, error) {
	pair, err := NewCurrencyPair(rawPair)
	if err != nil {
		return RateSeries{}, err
	}

	if len(values) < MinSamples || len(values) > MaxSamples {
		return RateSeries{}, fmt.Errorf(
			"кількість курсів (%d) має бути в межах від %d до %d",
			len(values), MinSamples, MaxSamples,
		)
	}

	copied := make([]float64, len(values))
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return RateSeries{}, fmt.Errorf("елемент [%d] має некоректне числове значення", i+1)
		}
		if v < MinRate || v > MaxRate {
			return RateSeries{}, fmt.Errorf(
				"курс [%d] = %.3f виходить за межі предметного діапазону [%.3f..%.3f]",
				i+1, v, MinRate, MaxRate,
			)
		}
		copied[i] = v
	}

	return RateSeries{
		pair:   pair,
		values: copied,
	}, nil
}

// Pair повертає валютну пару серії.
func (s RateSeries) Pair() CurrencyPair {
	return s.pair
}

// Values повертає захисну копію зрізу курсів.
func (s RateSeries) Values() []float64 {
	out := make([]float64, len(s.values))
	copy(out, s.values)
	return out
}

// TrendStats зберігає підрахунок переходів курсу між сусідніми вимірами.
type TrendStats struct {
	Increased int
	Decreased int
	Unchanged int
}

// CategoryStat зберігає кількість курсів у конкретній предметній категорії.
type CategoryStat struct {
	Name  string
	Count int
}

// RateRepeat зберігає курс, що повторюється, та кількість його появ.
type RateRepeat struct {
	Rate  float64
	Count int
}

// AnalysisReport містить повний результат предметного аналізу серії курсів.
type AnalysisReport struct {
	Pair       CurrencyPair
	Rates      []float64
	Count      int
	Min        float64
	Max        float64
	Sum        float64
	Avg        float64
	Trend      TrendStats
	Categories []CategoryStat
	Repeats    []RateRepeat
}

// Analyze виконує обчислення статистики, динаміки, категорій і повторів без зміни стану серії.
func (s RateSeries) Analyze() AnalysisReport {
	minVal, maxVal, sum, avg := computeSummary(s.values)

	return AnalysisReport{
		Pair:       s.pair,
		Rates:      s.Values(),
		Count:      len(s.values),
		Min:        minVal,
		Max:        maxVal,
		Sum:        sum,
		Avg:        avg,
		Trend:      computeTrend(s.values),
		Categories: countCategories(s.values),
		Repeats:    findRepeats(s.values),
	}
}

func computeSummary(values []float64) (minVal, maxVal, sum, avg float64) {
	if len(values) == 0 {
		return 0, 0, 0, 0
	}

	minVal, maxVal = values[0], values[0]
	for _, v := range values {
		sum += v
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	avg = sum / float64(len(values))
	return minVal, maxVal, sum, avg
}

func computeTrend(values []float64) TrendStats {
	var trend TrendStats
	for i := 1; i < len(values); i++ {
		switch {
		case values[i] > values[i-1]:
			trend.Increased++
		case values[i] < values[i-1]:
			trend.Decreased++
		default:
			trend.Unchanged++
		}
	}
	return trend
}

func classifyRate(rate float64) string {
	switch {
	case rate < 0.900:
		return CategoryLow
	case rate <= 0.999:
		return CategoryBelowParity
	case rate <= 1.199:
		return CategoryAboveParity
	default:
		return CategoryHigh
	}
}

func countCategories(values []float64) []CategoryStat {
	counts := map[string]int{
		CategoryLow:         0,
		CategoryBelowParity: 0,
		CategoryAboveParity: 0,
		CategoryHigh:        0,
	}

	for _, v := range values {
		counts[classifyRate(v)]++
	}

	order := []string{
		CategoryLow,
		CategoryBelowParity,
		CategoryAboveParity,
		CategoryHigh,
	}

	stats := make([]CategoryStat, 0, len(order))
	for _, name := range order {
		stats = append(stats, CategoryStat{
			Name:  name,
			Count: counts[name],
		})
	}
	return stats
}

func findRepeats(values []float64) []RateRepeat {
	freq := make(map[float64]int, len(values))
	order := make([]float64, 0, len(values))

	for _, v := range values {
		if freq[v] == 0 {
			order = append(order, v)
		}
		freq[v]++
	}

	var repeats []RateRepeat
	for _, v := range order {
		if freq[v] > 1 {
			repeats = append(repeats, RateRepeat{
				Rate:  v,
				Count: freq[v],
			})
		}
	}
	return repeats
}

// ClassifyRate повертає назву предметної категорії для заданого курсу.
func ClassifyRate(rate float64) string {
	return classifyRate(rate)
}
