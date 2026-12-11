package stockticker

import (
	"errors"
	"fmt"
)

var ErrInvalidNumberOfDays = errors.New("the number of days is not valid")

type NumberOfDays struct {
	value int
}

func NewNumberOfDays(value int, maximum int) (NumberOfDays, error) {
	if value < 1 || value > maximum {
		return NumberOfDays{}, fmt.Errorf("%w: it must be from 1 to %d, but it is %d", ErrInvalidNumberOfDays, maximum, value)
	}

	return NumberOfDays{value: value}, nil
}

func (days NumberOfDays) Int() int {
	return days.value
}
