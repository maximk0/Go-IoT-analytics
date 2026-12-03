package cache

import (
	"context"
	"hash/fnv"

	"simple-service/analytics"
	"simple-service/models"
)

const lockStripeCount = 256

type stripedLocker struct {
	stripes [lockStripeCount]chan struct{}
}

func newStripedLocker() *stripedLocker {
	locker := &stripedLocker{}

	for i := range locker.stripes {
		locker.stripes[i] = make(chan struct{}, 1)
	}

	return locker
}

func (l *stripedLocker) index(deviceID string) uint32 {
	hash := fnv.New32a()

	_, _ = hash.Write([]byte(deviceID))

	return hash.Sum32() % lockStripeCount
}

func (l *stripedLocker) acquire(
	ctx context.Context,
	deviceID string,
) (func(), error) {

	stripe := l.stripes[l.index(deviceID)]

	select {
	case <-ctx.Done():
		return nil, ctx.Err()

	case stripe <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-stripe
			return nil, err
		}

		return func() {
			<-stripe
		}, nil
	}
}

var deviceLocks = newStripedLocker()

func (s *Store) Process(
	ctx context.Context,
	metric models.Metric,
	engine *analytics.Engine,
) (models.Analysis, error) {

	release, err := deviceLocks.acquire(
		ctx,
		metric.DeviceID,
	)

	if err != nil {
		return models.Analysis{}, err
	}

	defer release()

	return s.processTransaction(
		ctx,
		metric,
		engine,
	)
}
