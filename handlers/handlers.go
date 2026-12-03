package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"time"

	"simple-service/analytics"
	"simple-service/cache"
	"simple-service/metrics"
	"simple-service/models"
)

var devicePattern = regexp.MustCompile(
	`^[a-zA-Z0-9_-]{1,64}$`,
)

type Handler struct {
	store  *cache.Store
	engine *analytics.Engine
}

func New(
	store *cache.Store,
	engine *analytics.Engine,
) *Handler {

	return &Handler{
		store:  store,
		engine: engine,
	}
}

func writeJSON(
	w http.ResponseWriter,
	status int,
	data any,
) {

	w.Header().Set(
		"Content-Type",
		"application/json",
	)

	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("response encoding error: %v", err)
	}
}

func writeError(
	w http.ResponseWriter,
	status int,
	message string,
) {

	writeJSON(w, status, map[string]string{
		"error": message,
	})
}

func (h *Handler) Ingest(
	w http.ResponseWriter,
	r *http.Request,
) {

	var metric models.Metric

	r.Body = http.MaxBytesReader(
		w, r.Body, 4096,
	)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&metric); err != nil {
		metrics.ErrorsTotal.
			WithLabelValues("invalid_json").Inc()

		writeError(
			w,
			http.StatusBadRequest,
			"invalid metric JSON",
		)
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		metrics.ErrorsTotal.
			WithLabelValues("invalid_json").Inc()

		writeError(
			w,
			http.StatusBadRequest,
			"unexpected trailing JSON data",
		)
		return
	}

	if !devicePattern.MatchString(metric.DeviceID) ||
		metric.CPU < 0 ||
		metric.CPU > 100 ||
		metric.RPS < 0 ||
		metric.RPS > 1e9 {

		metrics.ErrorsTotal.
			WithLabelValues("validation").Inc()

		writeError(
			w,
			http.StatusBadRequest,
			"invalid device_id, CPU or RPS",
		)
		return
	}

	if metric.Timestamp.IsZero() {
		metric.Timestamp = time.Now().UTC()
	}

	ctx, cancel := context.WithTimeout(
		r.Context(),
		3*time.Second,
	)
	defer cancel()

	start := time.Now()

	result, err := h.store.Process(
		ctx, metric, h.engine,
	)

	metrics.AnalysisDuration.Observe(
		time.Since(start).Seconds(),
	)

	if err != nil {
		metrics.ErrorsTotal.
			WithLabelValues("redis").Inc()

		log.Printf(
			"event processing failed: %v",
			err,
		)

		writeError(
			w,
			http.StatusServiceUnavailable,
			"metric processing failed",
		)
		return
	}

	metrics.EventsTotal.Inc()

	if result.Ready {
		metrics.AnalyzedEventsTotal.Inc()
	}

	if result.Anomaly {
		metrics.AnomaliesTotal.Inc()

		log.Printf(
			"[ANOMALY] device=%s cpu_z=%.2f rps_z=%.2f",
			result.DeviceID,
			result.CPU.ZScore,
			result.RPS.ZScore,
		)
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) Analyze(
	w http.ResponseWriter,
	r *http.Request,
) {

	deviceID := r.URL.Query().Get("device_id")

	if deviceID == "" {
		deviceID = "device-01"
	}

	if !devicePattern.MatchString(deviceID) {
		writeError(
			w,
			http.StatusBadRequest,
			"invalid device_id",
		)
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(),
		3*time.Second,
	)
	defer cancel()

	var result models.Analysis
	var err error

	useCache := r.URL.Query().Get("cache") != "false"

	if useCache {
		result, err = h.store.GetAnalysis(
			ctx, deviceID,
		)

		if err == nil {
			metrics.CacheHits.Inc()

			w.Header().Set("X-Cache", "HIT")

			writeJSON(w, http.StatusOK, result)
			return
		}

		if !errors.Is(err, cache.ErrNotFound) {
			metrics.ErrorsTotal.
				WithLabelValues("redis").Inc()

			writeError(
				w,
				http.StatusServiceUnavailable,
				"cache unavailable",
			)
			return
		}

		metrics.CacheMisses.Inc()
		w.Header().Set("X-Cache", "MISS")
	} else {
		w.Header().Set("X-Cache", "BYPASS")
	}

	result, err = h.store.Recalculate(
		ctx, deviceID, h.engine,
	)

	if errors.Is(err, cache.ErrNotFound) {
		writeError(
			w,
			http.StatusNotFound,
			"device not found",
		)
		return
	}

	if err != nil {
		metrics.ErrorsTotal.
			WithLabelValues("redis").Inc()

		writeError(
			w,
			http.StatusServiceUnavailable,
			"analysis unavailable",
		)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) Health(
	w http.ResponseWriter,
	r *http.Request,
) {

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (h *Handler) Ready(
	w http.ResponseWriter,
	r *http.Request,
) {

	ctx, cancel := context.WithTimeout(
		r.Context(),
		time.Second,
	)
	defer cancel()

	if err := h.store.Ping(ctx); err != nil {
		writeError(
			w,
			http.StatusServiceUnavailable,
			"redis unavailable",
		)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ready",
		"redis":  "connected",
	})
}
