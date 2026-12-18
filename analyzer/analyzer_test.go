package analyzer

import (
	"math"
	"strings"
	"testing"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/exchange"
)

const floatTolerance = 1e-9

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= floatTolerance
}

func TestRateSeriesAnalyze(t *testing.T) {
	tests := []struct {
		name           string
		rawPair        string
		values         []float64
		wantPair       CurrencyPair
		wantCount      int
		wantMin        float64
		wantMax        float64
		wantSum        float64
		wantAvg        float64
		wantTrend      TrendStats
		wantCategories []CategoryStat
		wantRepeats    []RateRepeat
	}{
		{
			name:      "valid_with_repeats_and_trend",
			rawPair:   "  EUR/USD  ",
			values:    []float64{1.000, 1.250, 1.000, 0.850, 0.950},
			wantPair:  "EUR/USD",
			wantCount: 5,
			wantMin:   0.850,
			wantMax:   1.250,
			wantSum:   5.050,
			wantAvg:   1.010,
			wantTrend: TrendStats{
				Increased: 2,
				Decreased: 2,
				Unchanged: 0,
			},
			wantCategories: []CategoryStat{
				{Name: CategoryLow, Count: 1},
				{Name: CategoryBelowParity, Count: 1},
				{Name: CategoryAboveParity, Count: 2},
				{Name: CategoryHigh, Count: 1},
			},
			wantRepeats: []RateRepeat{
				{Rate: 1.000, Count: 2},
			},
		},
		{
			name:      "category_and_domain_boundaries_no_repeats",
			rawPair:   "GBP/USD",
			values:    []float64{0.500, 0.899, 0.900, 0.999, 1.000, 1.199, 1.200, 2.000},
			wantPair:  "GBP/USD",
			wantCount: 8,
			wantMin:   0.500,
			wantMax:   2.000,
			wantSum:   8.697,
			wantAvg:   1.087125,
			wantTrend: TrendStats{
				Increased: 7,
				Decreased: 0,
				Unchanged: 0,
			},
			wantCategories: []CategoryStat{
				{Name: CategoryLow, Count: 2},
				{Name: CategoryBelowParity, Count: 2},
				{Name: CategoryAboveParity, Count: 2},
				{Name: CategoryHigh, Count: 2},
			},
			wantRepeats: nil,
		},
		{
			name:      "multiple_repeats_and_unchanged",
			rawPair:   "USD/CHF",
			values:    []float64{1.100, 1.100, 0.950, 1.100, 0.950},
			wantPair:  "USD/CHF",
			wantCount: 5,
			wantMin:   0.950,
			wantMax:   1.100,
			wantSum:   5.200,
			wantAvg:   1.040,
			wantTrend: TrendStats{
				Increased: 1,
				Decreased: 2,
				Unchanged: 1,
			},
			wantCategories: []CategoryStat{
				{Name: CategoryLow, Count: 0},
				{Name: CategoryBelowParity, Count: 2},
				{Name: CategoryAboveParity, Count: 3},
				{Name: CategoryHigh, Count: 0},
			},
			wantRepeats: []RateRepeat{
				{Rate: 1.100, Count: 3},
				{Rate: 0.950, Count: 2},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			series, err := NewRateSeries(tc.rawPair, tc.values)
			if err != nil {
				t.Fatalf("NewRateSeries(%q, %v) повернула неочікувану помилку: %v", tc.rawPair, tc.values, err)
			}

			got := series.Analyze()

			if got.Pair != tc.wantPair {
				t.Errorf("Pair = %q, очікувалося %q", got.Pair, tc.wantPair)
			}
			if got.Count != tc.wantCount {
				t.Errorf("Count = %d, очікувалося %d", got.Count, tc.wantCount)
			}
			if !almostEqual(got.Min, tc.wantMin) {
				t.Errorf("Min = %.6f, очікувалося %.6f", got.Min, tc.wantMin)
			}
			if !almostEqual(got.Max, tc.wantMax) {
				t.Errorf("Max = %.6f, очікувалося %.6f", got.Max, tc.wantMax)
			}
			if !almostEqual(got.Sum, tc.wantSum) {
				t.Errorf("Sum = %.6f, очікувалося %.6f", got.Sum, tc.wantSum)
			}
			if !almostEqual(got.Avg, tc.wantAvg) {
				t.Errorf("Avg = %.6f, очікувалося %.6f", got.Avg, tc.wantAvg)
			}
			if got.Trend != tc.wantTrend {
				t.Errorf("Trend = %+v, очікувалося %+v", got.Trend, tc.wantTrend)
			}

			if len(got.Categories) != len(tc.wantCategories) {
				t.Fatalf("len(Categories) = %d, очікувалося %d", len(got.Categories), len(tc.wantCategories))
			}
			for i := range tc.wantCategories {
				if got.Categories[i] != tc.wantCategories[i] {
					t.Errorf("Categories[%d] = %+v, очікувалося %+v", i, got.Categories[i], tc.wantCategories[i])
				}
			}

			if len(got.Repeats) != len(tc.wantRepeats) {
				t.Fatalf("len(Repeats) = %d (%+v), очікувалося %d (%+v)", len(got.Repeats), got.Repeats, len(tc.wantRepeats), tc.wantRepeats)
			}
			for i := range tc.wantRepeats {
				if !almostEqual(got.Repeats[i].Rate, tc.wantRepeats[i].Rate) || got.Repeats[i].Count != tc.wantRepeats[i].Count {
					t.Errorf("Repeats[%d] = %+v, очікувалося %+v", i, got.Repeats[i], tc.wantRepeats[i])
				}
			}
		})
	}
}

func TestNewRateSeriesValidation(t *testing.T) {
	validRates := []float64{0.900, 1.000, 1.100, 1.200, 1.300}
	tooManyRates := make([]float64, MaxSamples+1)
	for i := range tooManyRates {
		tooManyRates[i] = 1.000
	}

	tests := []struct {
		name    string
		pair    string
		values  []float64
		wantErr bool
	}{
		{
			name:    "valid_minimal_series",
			pair:    "EUR/USD",
			values:  validRates,
			wantErr: false,
		},
		{
			name:    "empty_slice",
			pair:    "EUR/USD",
			values:  []float64{},
			wantErr: true,
		},
		{
			name:    "insufficient_samples_4",
			pair:    "EUR/USD",
			values:  []float64{0.900, 1.000, 1.100, 1.200},
			wantErr: true,
		},
		{
			name:    "too_many_samples_101",
			pair:    "EUR/USD",
			values:  tooManyRates,
			wantErr: true,
		},
		{
			name:    "rate_below_domain_min",
			pair:    "EUR/USD",
			values:  []float64{0.499, 1.000, 1.100, 1.200, 1.300},
			wantErr: true,
		},
		{
			name:    "rate_above_domain_max",
			pair:    "EUR/USD",
			values:  []float64{0.900, 1.000, 1.100, 1.200, 2.001},
			wantErr: true,
		},
		{
			name:    "rate_nan",
			pair:    "EUR/USD",
			values:  []float64{0.900, math.NaN(), 1.100, 1.200, 1.300},
			wantErr: true,
		},
		{
			name:    "rate_inf",
			pair:    "EUR/USD",
			values:  []float64{0.900, math.Inf(1), 1.100, 1.200, 1.300},
			wantErr: true,
		},
		{
			name:    "empty_pair_after_trim",
			pair:    "   \t\n  ",
			values:  validRates,
			wantErr: true,
		},
		{
			name:    "pair_exceeds_max_length",
			pair:    strings.Repeat("A", MaxPairLength+1),
			values:  validRates,
			wantErr: true,
		},
		{
			name:    "pair_lowercase", //Перевірка формату XXX/YYY
			pair:    "eur/usd",
			values:  validRates,
			wantErr: true,
		},
		{
			name:    "pair_without_slash",
			pair:    "EURUSD",
			values:  validRates,
			wantErr: true,
		},
		{
			name:    "pair_wrong_letter_count",
			pair:    "EU/USD",
			values:  validRates,
			wantErr: true,
		},
		{
			name:    "pair_with_digits",
			pair:    "EUR/123",
			values:  validRates,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewRateSeries(tc.pair, tc.values)
			if tc.wantErr && err == nil {
				t.Errorf("очікувалася помилка валідації для %q, але отримано nil", tc.name)
			}
			if !tc.wantErr && err != nil {
				t.Errorf("помилка не очікувалася для %q, але отримано: %v", tc.name, err)
			}
		})
	}
}

func TestRateSeriesDefensiveCopy(t *testing.T) {
	input := []float64{1.000, 1.100, 1.200, 1.300, 1.400}
	series, err := NewRateSeries("EUR/USD", input)
	if err != nil {
		t.Fatalf("неочікувана помилка конструктора: %v", err)
	}

	// Зміна вихідного зрізу після створення RateSeries не повинна порушувати інваріанти.
	input[0] = -99.0

	exported := series.Values()
	exported[1] = -88.0

	report := series.Analyze()
	if !almostEqual(report.Min, 1.000) {
		t.Errorf("внутрішній стан було змінено ззовні: Min = %.3f, очікувалося 1.000", report.Min)
	}
}

func TestAnalyzeWithFixedSeedIntegration(t *testing.T) {
	const (
		count = 10
		pair  = "EUR/USD"
		seed  = int64(42)
	)

	firstRun, err := exchange.GenerateWithSeed(count, pair, seed)
	if err != nil {
		t.Fatalf("GenerateWithSeed повернула помилку: %v", err)
	}

	secondRun, err := exchange.GenerateWithSeed(count, pair, seed)
	if err != nil {
		t.Fatalf("повторний виклик GenerateWithSeed повернув помилку: %v", err)
	}

	series1, err := NewRateSeries(pair, firstRun)
	if err != nil {
		t.Fatalf("NewRateSeries відхилила згенеровані дані: %v", err)
	}
	series2, err := NewRateSeries(pair, secondRun)
	if err != nil {
		t.Fatalf("NewRateSeries відхилила повторно згенеровані дані: %v", err)
	}

	r1 := series1.Analyze()
	r2 := series2.Analyze()

	if r1.Count != count || !almostEqual(r1.Sum, r2.Sum) || r1.Trend != r2.Trend {
		t.Errorf("результати з однаковим seed відрізняються: %+v проти %+v", r1, r2)
	}
}
