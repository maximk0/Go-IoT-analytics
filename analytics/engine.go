package analytics

import (
	"math"

	"simple-service/models"
)

const (
	WindowSize = 50
	Threshold  = 2.0
)

func calculate(
	values []float64,
	current float64,
) models.Statistics {

	if len(values) == 0 {
		return models.Statistics{
			Mean:     current,
			Forecast: current,
		}
	}

	var sum float64

	for _, value := range values {
		sum += value
	}

	mean := sum / float64(len(values))

	var variance float64

	for _, value := range values {
		diff := value - mean
		variance += diff * diff
	}

	variance /= float64(len(values))
	stddev := math.Sqrt(variance)

	var zscore float64

	if stddev > 1e-9 {
		zscore = (current - mean) / stddev
	} else if math.Abs(current-mean) > 1e-9 {
		zscore = math.Copysign(
			Threshold+1,
			current-mean,
		)
	}

	var filteredSum float64
	var filteredCount int

	for _, value := range values {
		if math.Abs(value-mean) <=
			Threshold*stddev {

			filteredSum += value
			filteredCount++
		}
	}

	forecast := mean

	if filteredCount > 0 {
		forecast = filteredSum /
			float64(filteredCount)
	}

	return models.Statistics{
		Mean:     mean,
		Forecast: forecast,
		StdDev:   stddev,
		ZScore:   zscore,
		Anomaly: len(values) >= WindowSize &&
			math.Abs(zscore) > Threshold,
	}
}

func Analyze(
	history []models.Metric,
	current models.Metric,
) models.Analysis {

	if len(history) > WindowSize {
		history = history[len(history)-WindowSize:]
	}

	cpuValues := make(
		[]float64, 0, len(history),
	)

	rpsValues := make(
		[]float64, 0, len(history),
	)

	for _, metric := range history {
		cpuValues = append(
			cpuValues, metric.CPU,
		)

		rpsValues = append(
			rpsValues, metric.RPS,
		)
	}

	cpu := calculate(
		cpuValues, current.CPU,
	)

	rps := calculate(
		rpsValues, current.RPS,
	)

	return models.Analysis{
		DeviceID:    current.DeviceID,
		Timestamp:   current.Timestamp,
		SampleCount: len(history),
		WindowSize:  WindowSize,
		Ready:       len(history) >= WindowSize,
		CPU:         cpu,
		RPS:         rps,
		Anomaly:     cpu.Anomaly || rps.Anomaly,
	}
}

type Job struct {
	History []models.Metric
	Current models.Metric
	Result  chan models.Analysis
}

type Engine struct {
	jobs chan Job
}

func NewEngine(
	workers int,
	queueSize int,
) *Engine {

	engine := &Engine{
		jobs: make(chan Job, queueSize),
	}

	for i := 0; i < workers; i++ {
		go engine.worker()
	}

	return engine
}

func (e *Engine) worker() {

	for job := range e.jobs {

		result := Analyze(
			job.History,
			job.Current,
		)

		job.Result <- result
	}
}

func (e *Engine) Process(
	history []models.Metric,
	current models.Metric,
) models.Analysis {

	result := make(
		chan models.Analysis, 1,
	)

	e.jobs <- Job{
		History: history,
		Current: current,
		Result:  result,
	}

	return <-result
}
