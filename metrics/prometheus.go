package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	RequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "iot_http_requests_total",
			Help: "Total HTTP requests",
		},
		[]string{"method", "endpoint", "status"},
	)

	RequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "iot_http_request_duration_seconds",
			Help: "HTTP request latency in seconds",
			Buckets: []float64{
				0.001, 0.0025, 0.005,
				0.01, 0.025, 0.05,
				0.1, 0.25, 0.5, 1, 2, 5,
			},
		},
		[]string{"method", "endpoint"},
	)

	EventsTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "iot_events_total",
			Help: "Total successfully processed events",
		},
	)

	AnalyzedEventsTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "iot_analyzed_events_total",
			Help: "Events analyzed with a full window",
		},
	)

	AnomaliesTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "iot_anomalies_total",
			Help: "Total detected anomalies",
		},
	)

	CacheHits = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "iot_cache_hits_total",
			Help: "Redis cache hits",
		},
	)

	CacheMisses = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "iot_cache_misses_total",
			Help: "Redis cache misses",
		},
	)

	ErrorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "iot_errors_total",
			Help: "Application errors",
		},
		[]string{"type"},
	)

	AnalysisDuration = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name: "iot_analysis_duration_seconds",
			Help: "Event processing duration including Redis",
			Buckets: []float64{
				0.0005, 0.001, 0.0025,
				0.005, 0.01, 0.025,
				0.05, 0.1, 0.25, 0.5, 1, 5,
			},
		},
	)
)

type responseRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *responseRecorder) WriteHeader(code int) {
	if r.wroteHeader {
		return
	}

	r.status = code
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}

	return r.ResponseWriter.Write(data)
}

func Instrument(
	endpoint string,
	next http.HandlerFunc,
) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		recorder := &responseRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		next.ServeHTTP(recorder, r)

		RequestsTotal.WithLabelValues(
			r.Method,
			endpoint,
			strconv.Itoa(recorder.status),
		).Inc()

		RequestDuration.WithLabelValues(
			r.Method,
			endpoint,
		).Observe(time.Since(start).Seconds())
	}
}
