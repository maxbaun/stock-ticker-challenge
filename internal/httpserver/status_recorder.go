package httpserver

import "net/http"

type statusRecorder struct {
	http.ResponseWriter
	status     int
	statusSent bool
}

func (recorder *statusRecorder) WriteHeader(status int) {
	if !recorder.statusSent && status >= http.StatusOK {
		recorder.status = status
		recorder.statusSent = true
	}

	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *statusRecorder) Write(body []byte) (int, error) {
	recorder.statusSent = true

	return recorder.ResponseWriter.Write(body)
}

func (recorder *statusRecorder) Unwrap() http.ResponseWriter {
	return recorder.ResponseWriter
}
