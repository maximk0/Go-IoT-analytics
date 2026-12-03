package main

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"simple-service/analytics"
	"simple-service/models"
)

const (
	totalEvents = 10000
	tolerance   = 0.15
)

func percentage(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}

	return float64(numerator) /
		float64(denominator) * 100
}

func relativeError(predicted, actual float64) float64 {
	return math.Abs(predicted-actual) /
		math.Max(math.Abs(actual), 1e-9)
}

func main() {
	rng := rand.New(rand.NewSource(42))

	engine := analytics.NewEngine(4, 1024)

	history := make(
		[]models.Metric,
		0,
		analytics.WindowSize,
	)

	var tp, tn, fp, fn int

	var correctForecasts int
	var forecastCount int

	var cpuErrorSum float64
	var rpsErrorSum float64

	start := time.Now()

	for i := 0; i < totalEvents; i++ {

		trend := math.Sin(float64(i) / 250)

		cpu := 45 + 3*trend +
			rng.NormFloat64()*2

		rps := 600 + 40*trend +
			rng.NormFloat64()*20

		isAnomaly := i >= analytics.WindowSize &&
			rng.Float64() < 0.05

		if isAnomaly {
			cpu = 85 + rng.Float64()*10
			rps = 1800 + rng.Float64()*400
		}

		metric := models.Metric{
			DeviceID: "synthetic-device",
			Timestamp: start.Add(
				time.Duration(i) * time.Millisecond,
			),
			CPU: cpu,
			RPS: rps,
		}

		result := engine.Process(history, metric)

		if result.Ready {

			switch {
			case isAnomaly && result.Anomaly:
				tp++

			case !isAnomaly && !result.Anomaly:
				tn++

			case !isAnomaly && result.Anomaly:
				fp++

			case isAnomaly && !result.Anomaly:
				fn++
			}

			if !isAnomaly {
				cpuError := relativeError(
					result.CPU.Forecast,
					metric.CPU,
				)

				rpsError := relativeError(
					result.RPS.Forecast,
					metric.RPS,
				)

				cpuErrorSum += cpuError
				rpsErrorSum += rpsError

				forecastCount++

				if cpuError <= tolerance &&
					rpsError <= tolerance {

					correctForecasts++
				}
			}
		}

		history = append(history, metric)

		if len(history) > analytics.WindowSize {
			history = history[1:]
		}
	}

	elapsed := time.Since(start)

	accuracy := percentage(
		tp+tn, tp+tn+fp+fn,
	)

	precision := percentage(tp, tp+fp)
	recall := percentage(tp, tp+fn)
	fpr := percentage(fp, fp+tn)

	var f1 float64

	if precision+recall > 0 {
		f1 = 2 * precision * recall /
			(precision + recall)
	}

	forecastAccuracy := percentage(
		correctForecasts,
		forecastCount,
	)

	fmt.Println("=== SYNTHETIC DATA EXPERIMENT ===")

	fmt.Printf("Random seed: 42\n")
	fmt.Printf("Total events: %d\n", totalEvents)
	fmt.Printf("Warm-up events: %d\n",
		analytics.WindowSize)
	fmt.Printf("Evaluated events: %d\n",
		tp+tn+fp+fn)
	fmt.Printf("Window size: %d\n",
		analytics.WindowSize)
	fmt.Printf("Z-score threshold: %.1f\n",
		analytics.Threshold)

	fmt.Println("\n=== CONFUSION MATRIX ===")

	fmt.Printf("True Positive:  %d\n", tp)
	fmt.Printf("True Negative:  %d\n", tn)
	fmt.Printf("False Positive: %d\n", fp)
	fmt.Printf("False Negative: %d\n", fn)

	fmt.Println("\n=== ANOMALY DETECTION ===")

	fmt.Printf("Accuracy:            %.2f%%\n",
		accuracy)
	fmt.Printf("Precision:           %.2f%%\n",
		precision)
	fmt.Printf("Recall:              %.2f%%\n",
		recall)
	fmt.Printf("F1-score:            %.2f%%\n",
		f1)
	fmt.Printf("False Positive Rate: %.2f%%\n",
		fpr)

	fmt.Println("\n=== FORECAST QUALITY ===")

	fmt.Printf("Error tolerance:     %.2f%%\n",
		tolerance*100)
	fmt.Printf("Evaluated forecasts: %d\n",
		forecastCount)
	fmt.Printf("Correct forecasts:   %d\n",
		correctForecasts)
	fmt.Printf("Forecast accuracy:   %.2f%%\n",
		forecastAccuracy)

	if forecastCount > 0 {
		fmt.Printf("CPU MAPE:            %.2f%%\n",
			cpuErrorSum/float64(forecastCount)*100)

		fmt.Printf("RPS MAPE:            %.2f%%\n",
			rpsErrorSum/float64(forecastCount)*100)
	}

	fmt.Println("\n=== COMPUTATION PERFORMANCE ===")

	fmt.Printf("Execution time: %s\n", elapsed)

	fmt.Printf("Events/sec: %.2f\n",
		float64(totalEvents)/elapsed.Seconds())

	fmt.Println("\n=== REQUIREMENTS CHECK ===")

	fmt.Printf("Forecast accuracy > 70%%: %t\n",
		forecastAccuracy > 70)

	fmt.Printf("Detection accuracy > 70%%: %t\n",
		accuracy > 70)

	fmt.Printf("False positive rate < 10%%: %t\n",
		fpr < 10)
}
