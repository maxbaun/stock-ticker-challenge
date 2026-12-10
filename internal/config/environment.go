package config

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const LIST_SEPARATOR = ","

func LoadFromEnvironment(target any) error {
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Ptr || value.Elem().Kind() != reflect.Struct {
		return errors.New("config must be a pointer to a struct")
	}

	return errors.Join(loadStruct(value.Elem(), "")...)
}

func loadStruct(structValue reflect.Value, prefix string) []error {
	var problems []error
	structType := structValue.Type()

	for index := range structValue.NumField() {
		field := structType.Field(index)
		value := structValue.Field(index)

		if !value.CanSet() {
			problems = append(problems, fmt.Errorf("cannot set field %s", field.Name))
			continue
		}

		if field.Type.Kind() == reflect.Struct {
			structPrefix, hasPrefix := field.Tag.Lookup("envPrefix")
			if !hasPrefix {
				problems = append(problems, fmt.Errorf("field %s has no envPrefix tag", field.Name))
				continue
			}

			problems = append(problems, loadStruct(value, prefix+structPrefix)...)
			continue
		}

		name := field.Tag.Get("env")
		if name == "" {
			problems = append(problems, fmt.Errorf("field %s has no env tag", field.Name))
			continue
		}

		envKey := prefix + name
		isOptional := field.Tag.Get("optional") == "true"

		envValue := valueFromEnvironment(envKey, field.Tag.Get("default"))
		if envValue == "" {
			if !isOptional {
				problems = append(problems, fmt.Errorf("%s is not set in the environment", envKey))
			}

			continue
		}

		if err := setField(value, envValue); err != nil {
			problems = append(problems, fmt.Errorf("failed to set field %s from env %s: %w", field.Name, envKey, err))
		}
	}

	return problems
}

func valueFromEnvironment(name string, defaultValue string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return defaultValue
}

func setField(field reflect.Value, value string) error {
	if field.Type() == reflect.TypeFor[time.Duration]() {
		duration, err := time.ParseDuration(value)
		if err != nil {
			return err
		}
		field.SetInt(int64(duration))
		return nil
	}

	if field.Type() == reflect.TypeFor[[]string]() {
		items, err := listItems(value)
		if err != nil {
			return err
		}
		field.Set(reflect.ValueOf(items))
		return nil
	}

	switch field.Kind() {
	case reflect.String:
		field.SetString(value)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		intVal, err := strconv.ParseInt(value, 10, field.Type().Bits())
		if err != nil {
			return err
		}
		field.SetInt(intVal)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		uintVal, err := strconv.ParseUint(value, 10, field.Type().Bits())
		if err != nil {
			return err
		}
		field.SetUint(uintVal)
	case reflect.Bool:
		boolVal, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		field.SetBool(boolVal)
	case reflect.Float32, reflect.Float64:
		floatVal, err := strconv.ParseFloat(value, field.Type().Bits())
		if err != nil {
			return err
		}
		field.SetFloat(floatVal)
	default:
		return fmt.Errorf("unsupported field type: %s", field.Kind())
	}
	return nil
}

func listItems(value string) ([]string, error) {
	var items []string
	for item := range strings.SplitSeq(value, LIST_SEPARATOR) {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			items = append(items, trimmed)
		}
	}

	if len(items) == 0 {
		return nil, errors.New("the list has no items")
	}

	return items, nil
}
