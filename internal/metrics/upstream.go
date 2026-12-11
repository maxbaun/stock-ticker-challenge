package metrics

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Upstream struct {
	requests           *prometheus.CounterVec
	requestDuration    *prometheus.HistogramVec
	attemptsPerRequest *prometheus.HistogramVec
	attempts           *prometheus.CounterVec
	attemptDuration    *prometheus.HistogramVec
	responses          *prometheus.CounterVec
	rateLimitWait      *prometheus.HistogramVec
}

func (metrics *Metrics) Upstream() *Upstream {
	return metrics.upstream
}

func newUpstream(registry *prometheus.Registry) *Upstream {
	return &Upstream{
		requests: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "upstream_requests_total",
			Help: "Requests to an upstream, by result: completed, failed after all possible attempts, or canceled by the caller.",
		}, []string{"upstream", "result"}),
		requestDuration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name:    "upstream_request_duration_seconds",
			Help:    "Time of a completed or failed request to an upstream, including the waits between attempts.",
			Buckets: prometheus.ExponentialBuckets(0.05, 2, 10),
		}, []string{"upstream"}),
		attemptsPerRequest: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name:    "upstream_request_attempts_per_request",
			Help:    "Attempts of a completed or failed request to an upstream.",
			Buckets: []float64{1, 2, 3, 4, 5, 10},
		}, []string{"upstream"}),
		attempts: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "upstream_request_attempts_total",
			Help: "Attempts to send a request to an upstream, by status: the HTTP status, no_response, or canceled by the caller.",
		}, []string{"upstream", "status"}),
		attemptDuration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name: "upstream_request_attempt_duration_seconds",
			Help: "Time from the send of an attempt to the response headers or the failure. Canceled attempts are not included.",
		}, []string{"upstream"}),
		responses: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "upstream_responses_total",
			Help: "Upstream responses with status 200, by the result in the body: succeeded, rejected, symbol_not_found or not_valid.",
		}, []string{"upstream", "result"}),
		rateLimitWait: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name:    "upstream_rate_limit_wait_seconds",
			Help:    "Time that an attempt to an upstream waits for the rate limit before it is sent.",
			Buckets: []float64{0, 0.5, 1, 2, 4, 8, 16},
		}, []string{"upstream"}),
	}
}

func (upstream *Upstream) RequestCompleted(name string, attempts int, duration time.Duration) {
	upstream.requests.WithLabelValues(name, "completed").Inc()
	upstream.requestDuration.WithLabelValues(name).Observe(duration.Seconds())
	upstream.attemptsPerRequest.WithLabelValues(name).Observe(float64(attempts))
}

func (upstream *Upstream) RequestFailed(name string, attempts int, duration time.Duration) {
	upstream.requests.WithLabelValues(name, "failed").Inc()
	upstream.requestDuration.WithLabelValues(name).Observe(duration.Seconds())
	upstream.attemptsPerRequest.WithLabelValues(name).Observe(float64(attempts))
}

func (upstream *Upstream) RequestCanceled(name string, _ int, _ time.Duration) {
	upstream.requests.WithLabelValues(name, "canceled").Inc()
}

func (upstream *Upstream) AttemptCompleted(name string, statusCode int, duration time.Duration) {
	upstream.attempts.WithLabelValues(name, strconv.Itoa(statusCode)).Inc()
	upstream.attemptDuration.WithLabelValues(name).Observe(duration.Seconds())
}

func (upstream *Upstream) AttemptFailed(name string, duration time.Duration) {
	upstream.attempts.WithLabelValues(name, "no_response").Inc()
	upstream.attemptDuration.WithLabelValues(name).Observe(duration.Seconds())
}

func (upstream *Upstream) AttemptCanceled(name string, _ time.Duration) {
	upstream.attempts.WithLabelValues(name, "canceled").Inc()
}

func (upstream *Upstream) ResponseSucceeded(name string) {
	upstream.responses.WithLabelValues(name, "succeeded").Inc()
}

func (upstream *Upstream) ResponseRejected(name string) {
	upstream.responses.WithLabelValues(name, "rejected").Inc()
}

func (upstream *Upstream) SymbolNotFound(name string) {
	upstream.responses.WithLabelValues(name, "symbol_not_found").Inc()
}

func (upstream *Upstream) ResponseNotValid(name string) {
	upstream.responses.WithLabelValues(name, "not_valid").Inc()
}

func (upstream *Upstream) RateLimitWaited(name string, duration time.Duration) {
	upstream.rateLimitWait.WithLabelValues(name).Observe(duration.Seconds())
}
