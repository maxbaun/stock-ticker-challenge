package health

import "net/http"

const (
	LivenessPath = "/livez"

	ReadinessPath = "/readyz"
)

func Probes(liveness, readiness http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET "+LivenessPath, liveness)
	mux.Handle("GET "+ReadinessPath, readiness)

	return mux
}
