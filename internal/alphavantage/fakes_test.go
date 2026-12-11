package alphavantage

type recordingMetrics struct {
	calls []string
}

func (metrics *recordingMetrics) ResponseSucceeded(upstream string) {
	metrics.calls = append(metrics.calls, "ResponseSucceeded "+upstream)
}

func (metrics *recordingMetrics) ResponseRejected(upstream string) {
	metrics.calls = append(metrics.calls, "ResponseRejected "+upstream)
}

func (metrics *recordingMetrics) SymbolNotFound(upstream string) {
	metrics.calls = append(metrics.calls, "SymbolNotFound "+upstream)
}

func (metrics *recordingMetrics) ResponseNotValid(upstream string) {
	metrics.calls = append(metrics.calls, "ResponseNotValid "+upstream)
}
