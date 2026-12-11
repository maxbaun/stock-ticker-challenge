package httpserver

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServer_Run(t *testing.T) {
	t.Run("opens a listener on the address and stops when the context is cancelled", func(t *testing.T) {
		logger := &recordingLogger{}
		server := &Server{
			Address:         "127.0.0.1:0",
			Handler:         http.NotFoundHandler(),
			Logger:          logger,
			PanicMetrics:    &recordingRecoveryMetrics{},
			ShutdownTimeout: time.Second,
			Settings: Settings{
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaximumBodyBytes:  1024,
			},
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := server.Run(ctx)

		require.NoError(t, err)
		require.Len(t, logger.messages, 2)
		assert.Contains(t, logger.messages[0], "http server started address=127.0.0.1:")
		assert.Equal(t, "http server stopped", logger.messages[1])
	})

	t.Run("returns an error when the address is in use", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		defer listener.Close()

		server := &Server{
			Address:         listener.Addr().String(),
			Handler:         http.NotFoundHandler(),
			Logger:          &recordingLogger{},
			PanicMetrics:    &recordingRecoveryMetrics{},
			ShutdownTimeout: time.Second,
			Settings: Settings{
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaximumBodyBytes:  1024,
			},
		}

		err = server.Run(context.Background())

		require.Error(t, err)
		assert.ErrorContains(t, err, "http server listen error")
	})
}

func TestServer_Serve(t *testing.T) {
	t.Run("sends requests to the handler and stops when the context is cancelled", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)

		logger := &recordingLogger{}
		server := &Server{
			Handler: http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
				response.WriteHeader(http.StatusTeapot)
			}),
			Logger:          logger,
			PanicMetrics:    &recordingRecoveryMetrics{},
			ShutdownTimeout: time.Second,
			Settings: Settings{
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaximumBodyBytes:  1024,
			},
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		serveErr := make(chan error, 1)
		go func() { serveErr <- server.Serve(ctx, listener) }()

		response, err := http.Get("http://" + listener.Addr().String())
		require.NoError(t, err)
		response.Body.Close()
		assert.Equal(t, http.StatusTeapot, response.StatusCode)

		cancel()

		select {
		case err := <-serveErr:
			assert.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("Serve did not return after the context was cancelled")
		}

		assert.Equal(t, []string{
			"http server started address=" + listener.Addr().String(),
			"http server stopped",
		}, logger.messages)
	})

	t.Run("returns an error when the listener fails", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		require.NoError(t, listener.Close())

		server := &Server{
			Handler:         http.NotFoundHandler(),
			Logger:          &recordingLogger{},
			PanicMetrics:    &recordingRecoveryMetrics{},
			ShutdownTimeout: time.Second,
			Settings: Settings{
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaximumBodyBytes:  1024,
			},
		}

		err = server.Serve(context.Background(), listener)

		require.Error(t, err)
		assert.ErrorContains(t, err, "http server error")
	})

	t.Run("returns an error when a request is open at the end of the shutdown timeout", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)

		started := make(chan struct{})
		release := make(chan struct{})
		defer close(release)

		server := &Server{
			Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				close(started)
				<-release
			}),
			Logger:          &recordingLogger{},
			PanicMetrics:    &recordingRecoveryMetrics{},
			ShutdownTimeout: 10 * time.Millisecond,
			Settings: Settings{
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaximumBodyBytes:  1024,
			},
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		serveErr := make(chan error, 1)
		go func() { serveErr <- server.Serve(ctx, listener) }()

		go func() {
			response, err := http.Get("http://" + listener.Addr().String())
			if err == nil {
				response.Body.Close()
			}
		}()

		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("the handler did not get the request")
		}

		cancel()

		select {
		case err := <-serveErr:
			require.Error(t, err)
			assert.ErrorContains(t, err, "http server shutdown error")
		case <-time.After(5 * time.Second):
			t.Fatal("Serve did not return after the context was cancelled")
		}
	})
}

func TestServer_Serve_Limits(t *testing.T) {
	t.Run("closes a connection that sends no complete headers when ReadHeaderTimeout ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler:         http.NotFoundHandler(),
				Logger:          &recordingLogger{},
				PanicMetrics:    &recordingRecoveryMetrics{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  1024,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			start := time.Now()
			_, err := connection.Write([]byte("GET / HTTP/1.1\r\n"))
			require.NoError(t, err)

			_, err = bufio.NewReader(connection).ReadByte()

			assert.ErrorIs(t, err, io.EOF)
			assert.Equal(t, 5*time.Second, time.Since(start))

			cancel()
			require.NoError(t, <-serveErr)
		})
	})

	t.Run("stops the read of a slow body when ReadTimeout ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			readErrors := make(chan error, 1)
			readEnds := make(chan time.Time, 1)

			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler: http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
					_, err := io.ReadAll(request.Body)
					readErrors <- err
					readEnds <- time.Now()
				}),
				Logger:          &recordingLogger{},
				PanicMetrics:    &recordingRecoveryMetrics{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  1024,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			start := time.Now()
			_, err := connection.Write([]byte("POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 10\r\n\r\nabc"))
			require.NoError(t, err)

			assert.ErrorIs(t, <-readErrors, os.ErrDeadlineExceeded)
			assert.Equal(t, 10*time.Second, (<-readEnds).Sub(start))

			require.NoError(t, connection.Close())
			cancel()
			require.NoError(t, <-serveErr)
		})
	})

	t.Run("closes the connection with no response when the handler writes after WriteTimeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler: http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
					time.Sleep(16 * time.Second)
					response.WriteHeader(http.StatusNoContent)
				}),
				Logger:          &recordingLogger{},
				PanicMetrics:    &recordingRecoveryMetrics{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  1024,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			_, err := connection.Write([]byte("GET / HTTP/1.1\r\nHost: test\r\n\r\n"))
			require.NoError(t, err)

			_, err = http.ReadResponse(bufio.NewReader(connection), nil)

			assert.ErrorIs(t, err, io.ErrUnexpectedEOF)

			cancel()
			require.NoError(t, <-serveErr)
		})
	})

	t.Run("closes a keep-alive connection when IdleTimeout ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler: http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
					response.WriteHeader(http.StatusNoContent)
				}),
				Logger:          &recordingLogger{},
				PanicMetrics:    &recordingRecoveryMetrics{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  1024,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			reader := bufio.NewReader(connection)
			_, err := connection.Write([]byte("GET / HTTP/1.1\r\nHost: test\r\n\r\n"))
			require.NoError(t, err)
			response, err := http.ReadResponse(reader, nil)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
			idleStart := time.Now()

			_, err = reader.ReadByte()

			assert.ErrorIs(t, err, io.EOF)
			assert.Equal(t, 120*time.Second, time.Since(idleStart))

			cancel()
			require.NoError(t, <-serveErr)
		})
	})

	t.Run("lets the handler read a body of MaximumBodyBytes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bodies := make(chan string, 1)
			readErrors := make(chan error, 1)

			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
					body, err := io.ReadAll(request.Body)
					bodies <- string(body)
					readErrors <- err
					response.WriteHeader(http.StatusNoContent)
				}),
				Logger:          &recordingLogger{},
				PanicMetrics:    &recordingRecoveryMetrics{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  4,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			_, err := connection.Write([]byte("POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 4\r\n\r\nabcd"))
			require.NoError(t, err)
			response, err := http.ReadResponse(bufio.NewReader(connection), nil)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())

			assert.Equal(t, "abcd", <-bodies)
			assert.NoError(t, <-readErrors)

			require.NoError(t, connection.Close())
			cancel()
			require.NoError(t, <-serveErr)
		})
	})

	t.Run("gives the handler http.MaxBytesError for a body larger than MaximumBodyBytes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			readErrors := make(chan error, 1)

			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
					_, err := io.ReadAll(request.Body)
					readErrors <- err
					response.WriteHeader(http.StatusRequestEntityTooLarge)
				}),
				Logger:          &recordingLogger{},
				PanicMetrics:    &recordingRecoveryMetrics{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  4,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			_, err := connection.Write([]byte("POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 5\r\n\r\nabcde"))
			require.NoError(t, err)
			response, err := http.ReadResponse(bufio.NewReader(connection), nil)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())

			var maximumBytesError *http.MaxBytesError
			require.True(t, errors.As(<-readErrors, &maximumBytesError))
			assert.Equal(t, int64(4), maximumBytesError.Limit)

			require.NoError(t, connection.Close())
			cancel()
			require.NoError(t, <-serveErr)
		})
	})
}

func TestServer_validate(t *testing.T) {
	t.Run("Serve returns each problem and closes the listener when the server has no handler, no logger, no panic metrics and no settings", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		server := &Server{}

		err = server.Serve(context.Background(), listener)

		assert.EqualError(t, err, "http server config: Handler is nil\n"+
			"Logger is nil\n"+
			"PanicMetrics is nil\n"+
			"ReadHeaderTimeout must be more than 0\n"+
			"WriteTimeout must be more than 0\n"+
			"IdleTimeout must be more than 0\n"+
			"MaximumBodyBytes must be more than 0")
		_, acceptErr := listener.Accept()
		assert.ErrorIs(t, acceptErr, net.ErrClosed)
	})

	t.Run("Serve returns an error when ReadTimeout is less than ReadHeaderTimeout or ShutdownTimeout is less than 0", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		server := &Server{
			Handler:         http.NotFoundHandler(),
			Logger:          &recordingLogger{},
			PanicMetrics:    &recordingRecoveryMetrics{},
			ShutdownTimeout: -time.Second,
			Settings: Settings{
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       4 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaximumBodyBytes:  1024,
			},
		}

		err = server.Serve(context.Background(), listener)

		assert.EqualError(t, err, "http server config: ShutdownTimeout must not be less than 0\n"+
			"ReadTimeout must not be less than ReadHeaderTimeout")
	})

	t.Run("Run returns the error before it opens the address when the settings are not valid", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		defer listener.Close()

		server := &Server{
			Address:         listener.Addr().String(),
			Handler:         http.NotFoundHandler(),
			Logger:          &recordingLogger{},
			PanicMetrics:    &recordingRecoveryMetrics{},
			ShutdownTimeout: time.Second,
			Settings: Settings{
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       120 * time.Second,
				MaximumBodyBytes:  0,
			},
		}

		err = server.Run(context.Background())

		assert.EqualError(t, err, "http server config: MaximumBodyBytes must be more than 0")
	})
}

func TestServer_Serve_ErrorLog(t *testing.T) {
	t.Run("gives each error that net/http logs to the Error method of the logger", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			logger := &recordingLogger{}
			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler: http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
					response.WriteHeader(http.StatusOK)
					response.WriteHeader(http.StatusTeapot)
				}),
				Logger:          logger,
				PanicMetrics:    &recordingRecoveryMetrics{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  1024,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			_, err := connection.Write([]byte("GET / HTTP/1.1\r\nHost: test\r\n\r\n"))
			require.NoError(t, err)
			response, err := http.ReadResponse(bufio.NewReader(connection), nil)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())

			logger.mutex.Lock()
			errorLines := append([]string(nil), logger.errors...)
			logger.mutex.Unlock()
			require.Len(t, errorLines, 1)
			assert.True(t, strings.HasPrefix(errorLines[0], "net/http error error=http: superfluous response.WriteHeader call from "))
			assert.False(t, strings.HasSuffix(errorLines[0], "\n"))

			require.NoError(t, connection.Close())
			cancel()
			require.NoError(t, <-serveErr)
		})
	})
}

func TestServer_Serve_Middleware(t *testing.T) {
	t.Run("recovers a panic in the handler with no middleware, returns a 500, and logs and counts the panic", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			logger := &recordingLogger{}
			metrics := &recordingRecoveryMetrics{}
			mux := http.NewServeMux()
			mux.HandleFunc("GET /orders/{id}", func(http.ResponseWriter, *http.Request) {
				panic("bug")
			})
			server := newTestServer(mux, logger, metrics)

			response := serveOneRequest(t, server, "GET /orders/42 HTTP/1.1\r\nHost: test\r\n\r\n")

			assert.Equal(t, http.StatusInternalServerError, response.StatusCode)
			require.Len(t, logger.recordedContextErrors(), 1)
			assert.Contains(t, logger.recordedContextErrors()[0], "handler panicked method=GET path=/orders/42 panic=bug")
			assert.Equal(t, []string{"GET /orders/{id}"}, metrics.panickedRoutes)
		})
	})

	t.Run("applies the middleware outside the recovery, with the first item as the outermost layer", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var calls []string
			named := func(name string) Middleware {
				return func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
						calls = append(calls, name)
						next.ServeHTTP(response, request)
					})
				}
			}
			server := newTestServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				calls = append(calls, "handler")
			}), &recordingLogger{}, &recordingRecoveryMetrics{})
			server.Middleware = []Middleware{named("first"), named("second")}

			serveOneRequest(t, server, "GET / HTTP/1.1\r\nHost: test\r\n\r\n")

			assert.Equal(t, []string{"first", "second", "handler"}, calls)
		})
	})

	t.Run("lets WithMetrics and WithRequestLog record the 500 of a panic", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			requestMetrics := &recordingMetrics{}
			requestLogger := &recordingRequestLogger{}
			mux := http.NewServeMux()
			mux.HandleFunc("GET /orders/{id}", func(http.ResponseWriter, *http.Request) {
				panic("bug")
			})
			server := newTestServer(mux, &recordingLogger{}, &recordingRecoveryMetrics{})
			server.Middleware = []Middleware{WithRequestLog(requestLogger), WithMetrics(requestMetrics)}

			serveOneRequest(t, server, "GET /orders/42 HTTP/1.1\r\nHost: test\r\n\r\n")

			require.Len(t, requestMetrics.requests, 1)
			assert.Equal(t, http.StatusInternalServerError, requestMetrics.requests[0].status)
			require.Len(t, requestLogger.messages, 2)
			assert.Contains(t, requestLogger.messages[1], "request completed method=GET path=/orders/42 status=500")
		})
	})

	t.Run("returns an error for a nil item in Middleware", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		server := newTestServer(http.NotFoundHandler(), &recordingLogger{}, &recordingRecoveryMetrics{})
		server.Middleware = []Middleware{WithRequestLog(&recordingRequestLogger{}), nil}

		err = server.Serve(context.Background(), listener)

		assert.EqualError(t, err, "http server config: Middleware item 1 is nil")
	})
}

func newTestServer(handler http.Handler, logger *recordingLogger, metrics *recordingRecoveryMetrics) *Server {
	return &Server{
		Handler:         handler,
		Logger:          logger,
		PanicMetrics:    metrics,
		ShutdownTimeout: time.Second,
		Settings: Settings{
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       120 * time.Second,
			MaximumBodyBytes:  1024,
		},
	}
}

func serveOneRequest(t *testing.T, server *Server, rawRequest string) *http.Response {
	t.Helper()

	listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(ctx, listener) }()

	connection := listener.dial()
	_, err := connection.Write([]byte(rawRequest))
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(connection), nil)
	require.NoError(t, err)
	_, err = io.ReadAll(response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.NoError(t, connection.Close())

	cancel()
	require.NoError(t, <-serveErr)

	return response
}
