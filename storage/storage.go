package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/sopranov911/forex-rate-analyzer/analyzer"
)

const (
	// SchemaVersion визначає поточну підтримувану версію JSON-контракту.
	SchemaVersion = 1

	// VariantID ідентифікує варіант завдання (Варіант 8 — курс валютної пари).
	VariantID = "variant-8"

	// SourceGenerator позначає, що первинний набір створено навчальним генератором.
	SourceGenerator = "generator"

	// RateUnit описує одиниці вимірювання курсу.
	RateUnit = "одиниць валюти котирування за 1 одиницю базової"

	// MaxInputBytes обмежує фактично прочитаний обсяг вхідного JSON (1 МіБ).
	MaxInputBytes = 1 << 20

	// DefaultInputPath — типовий шлях до файлу набору в режимі offline.
	DefaultInputPath = "dataset.json"
)

// Dataset описує JSON-контракт збереженого первинного набору даних.
type Dataset struct {
	SchemaVersion int       `json:"schemaVersion"`
	Variant       string    `json:"variant"`
	Subject       string    `json:"subject"`
	Unit          string    `json:"unit"`
	Source        string    `json:"source"`
	AcquiredAt    string    `json:"acquiredAt"`
	Seed          *int64    `json:"seed,omitempty"`
	Values        []float64 `json:"values"`
}

// rawDataset використовує вказівники під час декодування, щоб відрізняти
// пропущені поля та null від допустимих нульових значень.
type rawDataset struct {
	SchemaVersion *int       `json:"schemaVersion"`
	Variant       *string    `json:"variant"`
	Subject       *string    `json:"subject"`
	Unit          *string    `json:"unit"`
	Source        *string    `json:"source"`
	AcquiredAt    *string    `json:"acquiredAt"`
	Seed          *int64     `json:"seed"`
	Values        []*float64 `json:"values"`
}

// NewDataset формує первинний набір із валідованої серії та метаданих генерації.
func NewDataset(series analyzer.RateSeries, seed *int64, acquiredAt time.Time) Dataset {
	var seedCopy *int64
	if seed != nil {
		v := *seed
		seedCopy = &v
	}
	return Dataset{
		SchemaVersion: SchemaVersion,
		Variant:       VariantID,
		Subject:       series.Pair().String(),
		Unit:          RateUnit,
		Source:        SourceGenerator,
		AcquiredAt:    acquiredAt.Format(time.RFC3339),
		Seed:          seedCopy,
		Values:        series.Values(),
	}
}

// Marshal перевіряє набір і серіалізує його у відформатований JSON у пам'яті.
func Marshal(ds Dataset) ([]byte, error) {
	if _, err := validateFields(ds); err != nil {
		return nil, fmt.Errorf("підготовка JSON: %w", err)
	}
	data, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("кодування JSON: %w", err)
	}
	return append(data, '\n'), nil
}

// Load зчитує один JSON-документ із потоку (не більше 1 МіБ),
// перевіряє контракт і повертає відновлений набір та валідовану RateSeries.
func Load(r io.Reader) (Dataset, analyzer.RateSeries, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxInputBytes+1))
	if err != nil {
		return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("читання даних: %w", err)
	}
	if len(raw) > MaxInputBytes {
		return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("розмір файлу перевищує обмеження %d байтів (1 МіБ)", MaxInputBytes)
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	var doc rawDataset
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return Dataset{}, analyzer.RateSeries{}, errors.New("JSON-файл порожній")
		}
		return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("некоректний JSON: %w", err)
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Dataset{}, analyzer.RateSeries{}, errors.New("після JSON-об'єкта дозволено лише пробіли, без другого документа чи стороннього тексту")
	}

	if doc.SchemaVersion == nil {
		return Dataset{}, analyzer.RateSeries{}, errors.New("відсутнє обов'язкове поле schemaVersion")
	}
	if doc.Variant == nil {
		return Dataset{}, analyzer.RateSeries{}, errors.New("відсутнє обов'язкове поле variant")
	}
	if doc.Subject == nil {
		return Dataset{}, analyzer.RateSeries{}, errors.New("відсутнє обов'язкове поле subject")
	}
	if doc.Unit == nil {
		return Dataset{}, analyzer.RateSeries{}, errors.New("відсутнє обов'язкове поле unit")
	}
	if doc.Source == nil {
		return Dataset{}, analyzer.RateSeries{}, errors.New("відсутнє обов'язкове поле source")
	}
	if doc.AcquiredAt == nil {
		return Dataset{}, analyzer.RateSeries{}, errors.New("відсутнє обов'язкове поле acquiredAt")
	}
	if doc.Values == nil {
		return Dataset{}, analyzer.RateSeries{}, errors.New("відсутнє обов'язкове поле values")
	}

	values := make([]float64, len(doc.Values))
	for i, v := range doc.Values {
		if v == nil {
			return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("елемент values[%d] має значення null", i)
		}
		if math.IsNaN(*v) || math.IsInf(*v, 0) {
			return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("елемент values[%d] не є скінченним числом", i)
		}
		values[i] = *v
	}

	var seedCopy *int64
	if doc.Seed != nil {
		s := *doc.Seed
		seedCopy = &s
	}

	ds := Dataset{
		SchemaVersion: *doc.SchemaVersion,
		Variant:       *doc.Variant,
		Subject:       *doc.Subject,
		Unit:          *doc.Unit,
		Source:        *doc.Source,
		AcquiredAt:    *doc.AcquiredAt,
		Seed:          seedCopy,
		Values:        values,
	}

	series, err := validateFields(ds)
	if err != nil {
		return Dataset{}, analyzer.RateSeries{}, err
	}
	return ds, series, nil
}

// LoadFile відкриває вхідний файл, перевіряє, що це не каталог,
// і передає потік до Load.
func LoadFile(path string) (Dataset, analyzer.RateSeries, error) {
	f, err := os.Open(path)
	if err != nil {
		return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("не вдалося відкрити файл %q: %w", path, err)
	}

	info, statErr := f.Stat()
	if statErr != nil {
		closeErr := f.Close()
		return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("не вдалося перевірити файл %q: %w", path, errors.Join(statErr, closeErr))
	}
	if info.IsDir() {
		closeErr := f.Close()
		return Dataset{}, analyzer.RateSeries{}, errors.Join(
			fmt.Errorf("шлях %q є каталогом, очікувався JSON-файл", path),
			closeErr,
		)
	}

	ds, series, loadErr := Load(f)
	closeErr := f.Close()
	if err := errors.Join(loadErr, closeErr); err != nil {
		return Dataset{}, analyzer.RateSeries{}, fmt.Errorf("помилка читання набору з %q: %w", path, err)
	}
	return ds, series, nil
}

// WriteNew створює новий файл без перезапису наявного (O_CREATE | O_EXCL).
// Неповний файл, створений невдалим записом, прибирається з поверненням усіх помилок.
func WriteNew(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("файл %q уже існує (перезапис заборонено, вкажіть інше ім'я)", path)
		}
		return fmt.Errorf("не вдалося створити файл %q: %w", path, err)
	}

	n, writeErr := f.Write(content)
	if writeErr == nil && n != len(content) {
		writeErr = io.ErrShortWrite
	}

	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		cleanupErr := os.Remove(path)
		if cleanupErr != nil {
			return fmt.Errorf("помилка запису %q (%v) та помилка прибирання неповного файлу: %w", path, err, cleanupErr)
		}
		return fmt.Errorf("помилка запису %q (неповний файл видалено): %w", path, err)
	}
	return nil
}

func validateFields(ds Dataset) (analyzer.RateSeries, error) {
	if ds.SchemaVersion != SchemaVersion {
		return analyzer.RateSeries{}, fmt.Errorf("непідтримувана версія схеми %d (очікується %d)", ds.SchemaVersion, SchemaVersion)
	}
	if ds.Variant != VariantID {
		return analyzer.RateSeries{}, fmt.Errorf("чужий варіант %q (очікується %q)", ds.Variant, VariantID)
	}
	if ds.Source != SourceGenerator {
		return analyzer.RateSeries{}, fmt.Errorf("непідтримуване джерело даних %q (очікується %q)", ds.Source, SourceGenerator)
	}
	if strings.TrimSpace(ds.Unit) == "" {
		return analyzer.RateSeries{}, errors.New("поле unit не може бути порожнім")
	}
	if _, err := time.Parse(time.RFC3339, ds.AcquiredAt); err != nil {
		return analyzer.RateSeries{}, fmt.Errorf("поле acquiredAt має відповідати RFC 3339 із часовим поясом: %w", err)
	}
	series, err := analyzer.NewRateSeries(ds.Subject, ds.Values)
	if err != nil {
		return analyzer.RateSeries{}, fmt.Errorf("порушено предметні правила: %w", err)
	}
	return series, nil
}
