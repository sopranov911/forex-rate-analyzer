package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/exchange"
)

func main() {
	fmt.Println("Варіант 8. Курс валютної пари (діапазон 0.500 - 2.000)")

	scanner := bufio.NewScanner(os.Stdin)

	fmt.Print("Введіть кількість значень (від 5 до 100): ")
	scanner.Scan()
	count, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
	if err != nil || count < 5 || count > 100 {
		fmt.Println("Помилка: кількість має бути цілим числом від 5 до 100.")
		return
	}

	fmt.Print("Введіть валютну пару (наприклад, EUR/USD): ")
	scanner.Scan()
	pair := strings.TrimSpace(scanner.Text())
	if pair == "" {
		fmt.Println("Помилка: валютна пара не може бути порожньою.")
		return
	}

	values, err := exchange.Generate(count, pair)
	if err != nil {
		fmt.Printf("Помилка генератора: %v\n", err)
		return
	}

	fmt.Printf("\n Отримані курси для %s (%d елементів):\n", pair, len(values))
	for i, v := range values {
		fmt.Printf("[%d] %.3f\n", i+1, v)
	}

	min, max, sum := values[0], values[0], 0.0
	for _, v := range values {
		sum += v
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	avg := sum / float64(len(values))

	increasedCount := 0 // (Зростання/Спадання)
	decreasedCount := 0
	unchangedCount := 0

	for i := 1; i < len(values); i++ {
		if values[i] > values[i-1] {
			increasedCount++
		} else if values[i] < values[i-1] {
			decreasedCount++
		} else {
			unchangedCount++
		}
	}

	categories := map[string]int{
		"низький":        0,
		"нижче паритету": 0,
		"вище паритету":  0,
		"високий":        0,
	}

	for _, v := range values {
		switch {
		case v < 0.900:
			categories["низький"]++
		case v <= 0.999:
			categories["нижче паритету"]++
		case v <= 1.199:
			categories["вище паритету"]++
		default:
			categories["високий"]++
		}
	}

	var duplicates []float64
	for i := 0; i < len(values); i++ {

		alreadyAdded := false
		for _, d := range duplicates {
			if d == values[i] {
				alreadyAdded = true
				break
			}
		}
		if alreadyAdded {
			continue
		}

		repeatCount := 0
		for j := 0; j < len(values); j++ {
			if values[i] == values[j] {
				repeatCount++
			}
		}
		if repeatCount > 1 {
			duplicates = append(duplicates, values[i])
		}
	}

	freqMap := make(map[float64]int)
	for _, v := range values {
		freqMap[v]++
	}

	fmt.Println("\n--- РЕЗУЛЬТАТИ ---")
	fmt.Printf("Мінімум: %.3f\n", min)
	fmt.Printf("Максимум: %.3f\n", max)
	fmt.Printf("Сума:     %.3f\n", sum)
	fmt.Printf("Середнє:  %.3f\n", avg)

	fmt.Println("\n Динаміка курсу:")
	fmt.Printf(" - Зростання: %d разів\n", increasedCount)
	fmt.Printf(" - Спадання:  %d разів\n", decreasedCount)
	if unchangedCount > 0 {
		fmt.Printf(" - Без змін:  %d разів\n", unchangedCount)
	}

	fmt.Println("\n Розподіл за категоріями:")
	order := []string{"низький", "нижче паритету", "вище паритету", "високий"}
	for _, cat := range order {
		fmt.Printf(" - %-16s: %d\n", cat, categories[cat])
	}

	fmt.Println("\n Повтори:")
	if len(duplicates) == 0 {
		fmt.Println("Повторів немає.")
	} else {
		for _, dup := range duplicates {
			fmt.Printf(" - %.3f (зустрічається %d разів)\n", dup, freqMap[dup])
		}
	}
}
