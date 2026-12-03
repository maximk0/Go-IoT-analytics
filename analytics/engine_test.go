package analytics

import (
	"math"
	"sync"
	"testing"

	"simple-service/models"
)

func testHistory() []models.Metric {
	history := make([]models.Metric, WindowSize)

	for i := range history {
		history[i] = models.Metric{
			DeviceID: "device-01",
			CPU:      40 + float64(i%5),
			RPS:      500 + float64(i%5)*10,
		}
	}

	return history
}

func TestRollingAverage(t *testing.T) {
	result := Analyze(
		testHistory(),
		models.Metric{
			CPU: 42,
			RPS: 520,
		},
	)

	if math.Abs(result.CPU.Mean-42) > 1e-9 {
		t.Fatalf(
			"CPU mean: got %.2f, want 42",
			result.CPU.Mean,
		)
	}

	if math.Abs(result.RPS.Mean-520) > 1e-9 {
		t.Fatalf(
			"RPS mean: got %.2f, want 520",
			result.RPS.Mean,
		)
	}
}

func TestNormalMetric(t *testing.T) {
	result := Analyze(
		testHistory(),
		models.Metric{
			CPU: 42,
			RPS: 520,
		},
	)

	if result.Anomaly {
		t.Fatal("unexpected anomaly")
	}
}

func TestAnomalyDetection(t *testing.T) {
	result := Analyze(
		testHistory(),
		models.Metric{
			CPU: 95,
			RPS: 2500,
		},
	)

	if !result.CPU.Anomaly {
		t.Fatal("CPU anomaly not detected")
	}

	if !result.RPS.Anomaly {
		t.Fatal("RPS anomaly not detected")
	}
}

func TestSlidingWindow(t *testing.T) {
	history := append(
		[]models.Metric{
			{CPU: 100, RPS: 9999},
		},
		testHistory()...,
	)

	result := Analyze(
		history,
		models.Metric{
			CPU: 42,
			RPS: 520,
		},
	)

	if result.SampleCount != WindowSize {
		t.Fatal("invalid window size")
	}

	if math.Abs(result.CPU.Mean-42) > 1e-9 {
		t.Fatal("old sample was not removed")
	}
}

func TestColdStart(t *testing.T) {
	result := Analyze(
		testHistory()[:10],
		models.Metric{
			CPU: 95,
			RPS: 2500,
		},
	)

	if result.Ready || result.Anomaly {
		t.Fatal("incomplete window")
	}
}

func TestZeroVariance(t *testing.T) {
	history := make([]models.Metric, WindowSize)

	for i := range history {
		history[i] = models.Metric{
			CPU: 40,
			RPS: 500,
		}
	}

	result := Analyze(
		history,
		models.Metric{
			CPU: 90,
			RPS: 500,
		},
	)

	if !result.CPU.Anomaly {
		t.Fatal("CPU anomaly not detected")
	}

	if result.RPS.Anomaly {
		t.Fatal("unexpected RPS anomaly")
	}
}

func TestWorkerPool(t *testing.T) {
	engine := NewEngine(4, 1024)

	result := engine.Process(
		testHistory(),
		models.Metric{
			CPU: 95,
			RPS: 2500,
		},
	)

	if !result.Anomaly {
		t.Fatal("worker missed anomaly")
	}
}

func TestConcurrentProcessing(t *testing.T) {
	engine := NewEngine(4, 1024)
	history := testHistory()

	var wg sync.WaitGroup

	for i := 0; i < 1000; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			result := engine.Process(
				history,
				models.Metric{
					CPU: 95,
					RPS: 2500,
				},
			)

			if !result.Anomaly {
				t.Error("concurrent analysis failed")
			}
		}()
	}

	wg.Wait()
}

func TestRobustForecast(t *testing.T) {
	history := testHistory()

	history[0].CPU = 95
	history[0].RPS = 2500

	result := Analyze(
		history,
		models.Metric{
			CPU: 42,
			RPS: 520,
		},
	)

	rawError := math.Abs(
		result.RPS.Mean - 520,
	)

	forecastError := math.Abs(
		result.RPS.Forecast - 520,
	)

	if forecastError >= rawError {
		t.Fatal(
			"filtered forecast did not improve",
		)
	}

	t.Logf(
		"Raw average: %.2f",
		result.RPS.Mean,
	)

	t.Logf(
		"Filtered forecast: %.2f",
		result.RPS.Forecast,
	)
}
