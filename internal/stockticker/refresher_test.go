package stockticker

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const REFRESH_INTERVAL = 30 * time.Minute

type refresherTest struct {
	logger    *recordingLogger
	metrics   *recordingRefreshMetrics
	refresher *Refresher
	upstream  *recordingPriceRefresher
}

func newRefresherTest(t *testing.T, errs map[string]error) refresherTest {
	t.Helper()

	return newRefresherTestWithInterval(t, REFRESH_INTERVAL, errs)
}

func newRefresherTestWithInterval(t *testing.T, interval time.Duration, errs map[string]error) refresherTest {
	t.Helper()

	test := refresherTest{
		logger:   &recordingLogger{},
		metrics:  &recordingRefreshMetrics{},
		upstream: &recordingPriceRefresher{errs: errs},
	}

	refresher, err := NewRefresher(RefresherConfig{
		Interval:  interval,
		Logger:    test.logger,
		Metrics:   test.metrics,
		Refresher: test.upstream,
		Symbols:   []Symbol{mustParseSymbol(t, "MSFT"), mustParseSymbol(t, "AAPL")},
	})
	require.NoError(t, err)
	test.refresher = refresher

	return test
}

func (test refresherTest) start(t *testing.T) (stop func() error) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() { result <- test.refresher.Run(ctx) }()
	synctest.Wait()

	return func() error {
		cancel()
		return <-result
	}
}

func mustParseSymbol(t *testing.T, value string) Symbol {
	t.Helper()

	symbol, err := ParseSymbol(value)
	require.NoError(t, err)

	return symbol
}

func TestNewRefresher(t *testing.T) {
	t.Run("returns an error when the interval is 0", func(t *testing.T) {
		_, err := NewRefresher(RefresherConfig{Symbols: []Symbol{mustParseSymbol(t, "MSFT")}})

		assert.EqualError(t, err, "the refresh interval must be more than 0")
	})

	t.Run("returns an error when there are no symbols", func(t *testing.T) {
		_, err := NewRefresher(RefresherConfig{Interval: REFRESH_INTERVAL})

		assert.EqualError(t, err, "the refresher has no symbols")
	})
}

func TestRefresher_Run(t *testing.T) {
	t.Run("refreshes each symbol once at start", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)

			stop := test.start(t)
			defer stop()

			assert.Equal(t, []string{"MSFT", "AAPL"}, test.upstream.refreshedSymbols())
			assert.Equal(t, 2, test.metrics.succeeded)
			assert.Len(t, test.metrics.passCompleted, 1)
		})
	})

	t.Run("refreshes each symbol again after the interval", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)
			stop := test.start(t)
			defer stop()

			time.Sleep(REFRESH_INTERVAL)
			synctest.Wait()

			assert.Equal(t, []string{"MSFT", "AAPL", "MSFT", "AAPL"}, test.upstream.refreshedSymbols())
			assert.Len(t, test.metrics.passCompleted, 2)
		})
	})

	t.Run("continues with the next symbol when one fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, map[string]error{"MSFT": errors.New("rejected")})

			stop := test.start(t)
			defer stop()

			assert.Equal(t, []string{"MSFT", "AAPL"}, test.upstream.refreshedSymbols())
			assert.Equal(t, 1, test.metrics.failed)
			assert.Equal(t, 1, test.metrics.succeeded)
		})
	})

	t.Run("logs each failed symbol once at error level", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, map[string]error{"MSFT": errors.New("rejected")})

			stop := test.start(t)
			defer stop()

			assert.Equal(t, []string{"refresh failed symbol=MSFT error=rejected"}, test.logger.errorLines())
		})
	})

	t.Run("returns nil when the context ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)
			stop := test.start(t)

			assert.NoError(t, stop())
		})
	})
}

func allSymbolsFail() map[string]error {
	rejected := errors.New("rejected")

	return map[string]error{"MSFT": rejected, "AAPL": rejected}
}

func sleepAndWait(duration time.Duration) {
	time.Sleep(duration)
	synctest.Wait()
}

func TestRefresher_Run_FirstLoadRetry(t *testing.T) {
	t.Run("retries the first pass after 5s, then 10s, then 20s, while each pass fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, allSymbolsFail())
			stop := test.start(t)
			defer stop()
			require.Equal(t, 1, test.metrics.passes())

			sleepAndWait(5*time.Second - time.Nanosecond)
			assert.Equal(t, 1, test.metrics.passes())
			sleepAndWait(time.Nanosecond)
			assert.Equal(t, 2, test.metrics.passes())

			sleepAndWait(10 * time.Second)
			assert.Equal(t, 3, test.metrics.passes())

			sleepAndWait(20 * time.Second)
			assert.Equal(t, 4, test.metrics.passes())
		})
	})

	t.Run("does not wait more than 5 minutes between first-load retries", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, allSymbolsFail())
			stop := test.start(t)
			defer stop()

			sleepAndWait((5 + 10 + 20 + 40 + 80 + 160) * time.Second)
			require.Equal(t, 7, test.metrics.passes())

			sleepAndWait(FIRST_LOAD_MAXIMUM_RETRY)
			assert.Equal(t, 8, test.metrics.passes())
			sleepAndWait(FIRST_LOAD_MAXIMUM_RETRY)
			assert.Equal(t, 9, test.metrics.passes())
		})
	})

	t.Run("does not wait more than the interval between first-load retries", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTestWithInterval(t, 7*time.Second, allSymbolsFail())
			stop := test.start(t)
			defer stop()

			sleepAndWait(5 * time.Second)
			require.Equal(t, 2, test.metrics.passes())

			sleepAndWait(7 * time.Second)
			assert.Equal(t, 3, test.metrics.passes())
		})
	})

	t.Run("waits the interval after the first pass that loads prices", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, allSymbolsFail())
			stop := test.start(t)
			defer stop()
			test.upstream.setErrors(nil)

			sleepAndWait(FIRST_LOAD_INITIAL_RETRY)
			require.Equal(t, 2, test.metrics.passes())

			sleepAndWait(REFRESH_INTERVAL - time.Nanosecond)
			assert.Equal(t, 2, test.metrics.passes())
			sleepAndWait(time.Nanosecond)
			assert.Equal(t, 3, test.metrics.passes())
		})
	})

	t.Run("waits the interval after a failed pass, once prices were loaded", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)
			stop := test.start(t)
			defer stop()
			test.upstream.setErrors(allSymbolsFail())

			sleepAndWait(REFRESH_INTERVAL)
			require.Equal(t, 2, test.metrics.passes())

			sleepAndWait(FIRST_LOAD_INITIAL_RETRY)
			assert.Equal(t, 2, test.metrics.passes())
			sleepAndWait(REFRESH_INTERVAL - FIRST_LOAD_INITIAL_RETRY)
			assert.Equal(t, 3, test.metrics.passes())
		})
	})

	t.Run("logs each first-load retry at warn level with the wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, allSymbolsFail())
			stop := test.start(t)
			defer stop()

			sleepAndWait(FIRST_LOAD_INITIAL_RETRY)

			assert.Equal(t, []string{
				"first refresh failed, retries retry_in=5s",
				"first refresh failed, retries retry_in=10s",
			}, test.logger.warnLines())
		})
	})
}

func TestRefresher_PricesLoaded(t *testing.T) {
	t.Run("returns an error before the first pass", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)

			assert.EqualError(t, test.refresher.PricesLoaded(t.Context()), "no refresh pass has loaded prices yet")
		})
	})

	t.Run("returns nil after a pass that loaded a symbol", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, map[string]error{"MSFT": errors.New("rejected")})
			stop := test.start(t)
			defer stop()

			assert.NoError(t, test.refresher.PricesLoaded(t.Context()))
		})
	})

	t.Run("returns nil after a retry that loads prices", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, allSymbolsFail())
			stop := test.start(t)
			defer stop()
			require.Error(t, test.refresher.PricesLoaded(t.Context()))
			test.upstream.setErrors(nil)

			sleepAndWait(FIRST_LOAD_INITIAL_RETRY)

			assert.NoError(t, test.refresher.PricesLoaded(t.Context()))
		})
	})

	t.Run("returns an error after a pass in which all symbols failed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rejected := errors.New("rejected")
			test := newRefresherTest(t, map[string]error{"MSFT": rejected, "AAPL": rejected})
			stop := test.start(t)
			defer stop()

			assert.EqualError(t, test.refresher.PricesLoaded(t.Context()), "no refresh pass has loaded prices yet")
		})
	})
}

func TestRefresher_LastPassIsRecent(t *testing.T) {
	t.Run("returns nil after a pass", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)
			stop := test.start(t)
			defer stop()

			time.Sleep(2 * REFRESH_INTERVAL)
			synctest.Wait()

			assert.NoError(t, test.refresher.LastPassIsRecent(t.Context()))
		})
	})

	t.Run("returns nil at start, before the first pass ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)

			assert.NoError(t, test.refresher.LastPassIsRecent(t.Context()))
		})
	})

	t.Run("returns an error when no pass ended for 2 intervals", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			test := newRefresherTest(t, nil)

			time.Sleep(2*REFRESH_INTERVAL + time.Second)

			assert.EqualError(t, test.refresher.LastPassIsRecent(t.Context()), "the last refresh pass ended 1h0m1s ago")
		})
	})
}
