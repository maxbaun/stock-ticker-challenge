package httplimit

import "time"

type recordedWait struct {
	name     string
	duration time.Duration
}

type recordingMetrics struct {
	waits []recordedWait
}

func (metrics *recordingMetrics) RateLimitWaited(name string, duration time.Duration) {
	metrics.waits = append(metrics.waits, recordedWait{name: name, duration: duration})
}
