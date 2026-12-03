package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"simple-service/analytics"
	"simple-service/models"
)

var ErrNotFound = errors.New("analysis not found")

type Store struct {
	client *redis.Client
	ttl    time.Duration
}

func New(
	addr string,
	password string,
	ttl time.Duration,
) *Store {

	return &Store{
		client: redis.NewClient(&redis.Options{
			Addr:         addr,
			Password:     password,
			DB:           0,
			PoolSize:     32,
			MinIdleConns: 4,
			DialTimeout:  3 * time.Second,
			ReadTimeout:  2 * time.Second,
			WriteTimeout: 2 * time.Second,
		}),
		ttl: ttl,
	}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

func (s *Store) Close() error {
	return s.client.Close()
}

func historyKey(deviceID string) string {
	return "iot:history:" + deviceID
}

func analysisKey(deviceID string) string {
	return "iot:analysis:" + deviceID
}

func decodeHistory(
	data []string,
) ([]models.Metric, error) {

	history := make(
		[]models.Metric, 0, len(data),
	)

	for _, item := range data {

		var metric models.Metric

		if err := json.Unmarshal(
			[]byte(item), &metric,
		); err != nil {

			return nil, err
		}

		history = append(history, metric)
	}

	return history, nil
}

func (s *Store) GetHistory(
	ctx context.Context,
	deviceID string,
) ([]models.Metric, error) {

	data, err := s.client.LRange(
		ctx, historyKey(deviceID), 0, -1,
	).Result()

	if err != nil {
		return nil, err
	}

	return decodeHistory(data)
}

func (s *Store) GetAnalysis(
	ctx context.Context,
	deviceID string,
) (models.Analysis, error) {

	var result models.Analysis

	data, err := s.client.Get(
		ctx, analysisKey(deviceID),
	).Bytes()

	if errors.Is(err, redis.Nil) {
		return result, ErrNotFound
	}

	if err != nil {
		return result, err
	}

	err = json.Unmarshal(data, &result)

	return result, err
}

func (s *Store) processTransaction(
	ctx context.Context,
	metric models.Metric,
	engine *analytics.Engine,
) (models.Analysis, error) {

	var result models.Analysis

	key := historyKey(metric.DeviceID)

	metricData, err := json.Marshal(metric)

	if err != nil {
		return result, err
	}

	for attempt := 0; attempt < 20; attempt++ {

		err = s.client.Watch(
			ctx,
			func(tx *redis.Tx) error {

				data, err := tx.LRange(
					ctx, key, 0, -1,
				).Result()

				if err != nil {
					return err
				}

				history, err := decodeHistory(data)

				if err != nil {
					return err
				}

				result = engine.Process(
					history, metric,
				)

				resultData, err := json.Marshal(
					result,
				)

				if err != nil {
					return err
				}

				_, err = tx.TxPipelined(
					ctx,
					func(pipe redis.Pipeliner) error {

						pipe.RPush(
							ctx, key, metricData,
						)

						pipe.LTrim(
							ctx,
							key,
							-int64(analytics.WindowSize+1),
							-1,
						)

						pipe.Set(
							ctx,
							analysisKey(metric.DeviceID),
							resultData,
							s.ttl,
						)

						return nil
					},
				)

				return err
			},
			key,
		)

		if err == nil {
			return result, nil
		}

		if !errors.Is(err, redis.TxFailedErr) {
			return result, err
		}

		select {
		case <-ctx.Done():
			return result, ctx.Err()

		case <-time.After(
			time.Duration(attempt+1) *
				100 * time.Microsecond,
		):
		}
	}

	return result, fmt.Errorf(
		"transaction retry limit exceeded",
	)
}

func (s *Store) Recalculate(
	ctx context.Context,
	deviceID string,
	engine *analytics.Engine,
) (models.Analysis, error) {

	history, err := s.GetHistory(
		ctx, deviceID,
	)

	if err != nil {
		return models.Analysis{}, err
	}

	if len(history) == 0 {
		return models.Analysis{}, ErrNotFound
	}

	current := history[len(history)-1]

	return engine.Process(
		history[:len(history)-1],
		current,
	), nil
}
