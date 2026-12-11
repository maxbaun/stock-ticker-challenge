package config

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func Test_setField(t *testing.T) {
	t.Run("returns an error for a value that is too large for an int8", func(t *testing.T) {
		var value int8
		field := reflect.ValueOf(&value).Elem()

		err := setField(field, "300")

		assert.EqualError(t, err, `strconv.ParseInt: parsing "300": value out of range`)
		assert.Equal(t, int8(0), value)
	})

	t.Run("returns an error for an unsupported type", func(t *testing.T) {
		unsupportedType := func() {}
		field := reflect.ValueOf(&unsupportedType).Elem()
		err := setField(field, "value")
		assert.EqualError(t, err, "unsupported field type: func")
	})

	t.Run("sets an int", func(t *testing.T) {
		var value int
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "1")
		assert.Nil(t, err)
		assert.Equal(t, int(1), value)
	})

	t.Run("returns an error for a value that is not an int", func(t *testing.T) {
		var value int
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "invalid int")
		assert.ErrorContains(t, err, "invalid syntax")
	})

	t.Run("sets an int8", func(t *testing.T) {
		var value int8
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "1")
		assert.Nil(t, err)
		assert.Equal(t, int8(1), value)
	})

	t.Run("returns an error for a value that is not an int8", func(t *testing.T) {
		var value int8
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "invalid int")
		assert.ErrorContains(t, err, "invalid syntax")
	})

	t.Run("sets an int16", func(t *testing.T) {
		var value int16
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "1")
		assert.Nil(t, err)
		assert.Equal(t, int16(1), value)
	})

	t.Run("returns an error for a value that is not an int16", func(t *testing.T) {
		var value int16
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "invalid int")
		assert.ErrorContains(t, err, "invalid syntax")
	})

	t.Run("sets an int32", func(t *testing.T) {
		var value int32
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "1")
		assert.Nil(t, err)
		assert.Equal(t, int32(1), value)
	})

	t.Run("returns an error for a value that is not an int32", func(t *testing.T) {
		var value int32
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "invalid int")
		assert.ErrorContains(t, err, "invalid syntax")
	})

	t.Run("sets an int64", func(t *testing.T) {
		var value int64
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "1")
		assert.Nil(t, err)
		assert.Equal(t, int64(1), value)
	})

	t.Run("returns an error for a value that is not an int64", func(t *testing.T) {
		var value int64
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "invalid int")
		assert.ErrorContains(t, err, "invalid syntax")
	})

	t.Run("sets a string", func(t *testing.T) {
		var value string
		field := reflect.ValueOf(&value).Elem()
		err := setField(field, "string value")
		assert.Nil(t, err)
		assert.Equal(t, "string value", value)
	})
}

func Test_valueFromEnvironment(t *testing.T) {
	t.Run("returns the value of the variable when it is set", func(t *testing.T) {
		t.Setenv("CONFIG_TEST_NAME", "orders")

		value := valueFromEnvironment("CONFIG_TEST_NAME", "default")

		assert.Equal(t, "orders", value)
	})

	t.Run("returns the default when the variable is not set", func(t *testing.T) {
		value := valueFromEnvironment("CONFIG_TEST_NOT_SET", "default")

		assert.Equal(t, "default", value)
	})

	t.Run("returns the default when the variable is empty", func(t *testing.T) {
		t.Setenv("CONFIG_TEST_EMPTY", "")

		value := valueFromEnvironment("CONFIG_TEST_EMPTY", "default")

		assert.Equal(t, "default", value)
	})

	t.Run("returns an empty string when the variable is not set and there is no default", func(t *testing.T) {
		value := valueFromEnvironment("CONFIG_TEST_NOT_SET", "")

		assert.Equal(t, "", value)
	})
}

func TestLoadFromEnvironment(t *testing.T) {
	t.Run("sets each field from the variable that its env tag names", func(t *testing.T) {
		var target struct {
			DatabaseURL string `env:"CONFIG_TEST_DATABASE_URL"`
			Port        int    `env:"CONFIG_TEST_PORT"`
		}
		t.Setenv("CONFIG_TEST_DATABASE_URL", "postgres://localhost")
		t.Setenv("CONFIG_TEST_PORT", "8080")

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
		assert.Equal(t, "postgres://localhost", target.DatabaseURL)
		assert.Equal(t, 8080, target.Port)
	})

	t.Run("returns an error that names a field with no env tag", func(t *testing.T) {
		var target struct {
			Port int
		}
		t.Setenv("CONFIG_TEST_PORT", "8080")

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, "field Port has no env tag")
		assert.Equal(t, 0, target.Port)
	})

	t.Run("uses the default when the variable is not set", func(t *testing.T) {
		var target struct {
			Host    string        `default:"localhost" env:"CONFIG_TEST_HOST"`
			Port    int           `default:"3000" env:"CONFIG_TEST_PORT"`
			Timeout time.Duration `default:"500ms" env:"CONFIG_TEST_TIMEOUT"`
		}

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
		assert.Equal(t, "localhost", target.Host)
		assert.Equal(t, 3000, target.Port)
		assert.Equal(t, 500*time.Millisecond, target.Timeout)
	})

	t.Run("uses the variable and not the default when the variable is set", func(t *testing.T) {
		var target struct {
			Port int `default:"3000" env:"CONFIG_TEST_PORT"`
		}
		t.Setenv("CONFIG_TEST_PORT", "8080")

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
		assert.Equal(t, 8080, target.Port)
	})

	t.Run("returns one error that names each required variable that is not set", func(t *testing.T) {
		var target struct {
			First  string `env:"CONFIG_TEST_FIRST"`
			Second int    `env:"CONFIG_TEST_SECOND"`
		}

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, "CONFIG_TEST_FIRST is not set in the environment\nCONFIG_TEST_SECOND is not set in the environment")
	})

	t.Run("sets a duration from a Go duration", func(t *testing.T) {
		var target struct {
			Timeout time.Duration `env:"CONFIG_TEST_TIMEOUT"`
		}
		t.Setenv("CONFIG_TEST_TIMEOUT", "1m30s")

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
		assert.Equal(t, 90*time.Second, target.Timeout)
	})

	t.Run("returns an error that names the field and the variable for a value that does not parse", func(t *testing.T) {
		var target struct {
			Timeout time.Duration `env:"CONFIG_TEST_TIMEOUT"`
		}
		t.Setenv("CONFIG_TEST_TIMEOUT", "30")

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, `failed to set field Timeout from env CONFIG_TEST_TIMEOUT: time: missing unit in duration "30"`)
	})

	t.Run("returns an error for a field type that it cannot set", func(t *testing.T) {
		var target struct {
			Items []int `env:"CONFIG_TEST_ITEMS"`
		}
		t.Setenv("CONFIG_TEST_ITEMS", "1,2")

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, "failed to set field Items from env CONFIG_TEST_ITEMS: unsupported field type: slice")
	})

	t.Run("sets each numeric type", func(t *testing.T) {
		var target struct {
			Int8  int8  `env:"CONFIG_TEST_INT8"`
			Int16 int16 `env:"CONFIG_TEST_INT16"`
			Int32 int32 `env:"CONFIG_TEST_INT32"`
			Int64 int64 `env:"CONFIG_TEST_INT64"`
		}
		t.Setenv("CONFIG_TEST_INT8", "127")
		t.Setenv("CONFIG_TEST_INT16", "32767")
		t.Setenv("CONFIG_TEST_INT32", "2147483647")
		t.Setenv("CONFIG_TEST_INT64", "9223372036854775807")

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
		assert.Equal(t, int8(127), target.Int8)
		assert.Equal(t, int16(32767), target.Int16)
		assert.Equal(t, int32(2147483647), target.Int32)
		assert.Equal(t, int64(9223372036854775807), target.Int64)
	})

	t.Run("loads a nested struct with the envPrefix of its field", func(t *testing.T) {
		type retrySettings struct {
			MaximumAttempts int           `env:"MAXIMUM_ATTEMPTS"`
			AttemptTimeout  time.Duration `default:"2s" env:"ATTEMPT_TIMEOUT"`
		}
		var target struct {
			OrdersRetry retrySettings `envPrefix:"CONFIG_TEST_ORDERS_API_RETRY_"`
		}
		t.Setenv("CONFIG_TEST_ORDERS_API_RETRY_MAXIMUM_ATTEMPTS", "4")

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
		assert.Equal(t, 4, target.OrdersRetry.MaximumAttempts)
		assert.Equal(t, 2*time.Second, target.OrdersRetry.AttemptTimeout)
	})

	t.Run("loads a nested struct with no prefix when its envPrefix is empty", func(t *testing.T) {
		type settings struct {
			Host string `env:"CONFIG_TEST_HOST"`
		}
		var target struct {
			Orders settings `envPrefix:""`
		}
		t.Setenv("CONFIG_TEST_HOST", "orders.internal")

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
		assert.Equal(t, "orders.internal", target.Orders.Host)
	})

	t.Run("returns an error that names a nested struct with no envPrefix tag", func(t *testing.T) {
		type settings struct {
			Host string `env:"CONFIG_TEST_HOST"`
		}
		var target struct {
			Orders settings
		}
		t.Setenv("CONFIG_TEST_HOST", "orders.internal")

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, "field Orders has no envPrefix tag")
		assert.Equal(t, "", target.Orders.Host)
	})

	t.Run("names the full variable of a missing nested value", func(t *testing.T) {
		type settings struct {
			TimeToLive time.Duration `env:"TIME_TO_LIVE"`
		}
		var target struct {
			Cache settings `envPrefix:"CONFIG_TEST_USERS_CACHE_"`
		}

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, "CONFIG_TEST_USERS_CACHE_TIME_TO_LIVE is not set in the environment")
	})

	t.Run("returns an error for a field that it cannot set", func(t *testing.T) {
		type targetWithHiddenField struct {
			hidden string
		}
		var target targetWithHiddenField

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, "cannot set field hidden")
		assert.Equal(t, "", target.hidden)
	})

	t.Run("returns no error for an empty struct", func(t *testing.T) {
		var target struct{}

		err := LoadFromEnvironment(&target)

		assert.NoError(t, err)
	})

	t.Run("returns an error when the target is not a pointer", func(t *testing.T) {
		var target struct {
			Port int `env:"CONFIG_TEST_PORT"`
		}

		err := LoadFromEnvironment(target)

		assert.EqualError(t, err, "config must be a pointer to a struct")
	})

	t.Run("returns an error when the target does not point to a struct", func(t *testing.T) {
		target := "not a struct"

		err := LoadFromEnvironment(&target)

		assert.EqualError(t, err, "config must be a pointer to a struct")
	})
}
