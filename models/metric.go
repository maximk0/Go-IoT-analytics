package models

import "time"

type Metric struct {
	DeviceID  string    `json:"device_id"`
	Timestamp time.Time `json:"timestamp"`
	CPU       float64   `json:"cpu"`
	RPS       float64   `json:"rps"`
}

type Statistics struct {
	Mean     float64 `json:"mean"`
	Forecast float64 `json:"forecast"`
	StdDev   float64 `json:"stddev"`
	ZScore   float64 `json:"z_score"`
	Anomaly  bool    `json:"anomaly"`
}

type Analysis struct {
	DeviceID    string     `json:"device_id"`
	Timestamp   time.Time  `json:"timestamp"`
	SampleCount int        `json:"sample_count"`
	WindowSize  int        `json:"window_size"`
	Ready       bool       `json:"ready"`
	CPU         Statistics `json:"cpu"`
	RPS         Statistics `json:"rps"`
	Anomaly     bool       `json:"anomaly"`
}
