package dice_test

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/MadScienceZone/go-gma/v5/dice"
)

func TestCalculateStats(t *testing.T) {
	for _, tc := range []struct {
		name  string
		rolls []dice.StructuredResult
		want  *dice.ResultStats
	}{
		{"empty", nil, nil},
		{"single", []dice.StructuredResult{{Result: 2}}, nil},
		{"one visible", []dice.StructuredResult{
			{Result: 9, InvalidRequest: true}, {Result: 2}, {Result: 7, ResultSuppressed: true},
		}, nil},
		{"two visible", []dice.StructuredResult{
			{Result: 4}, {Result: 100, ResultSuppressed: true}, {Result: 1}, {InvalidRequest: true},
		}, &dice.ResultStats{N: 2, Sum: 5, Mean: 2.5, Median: 2.5, Mode: []int{1, 4}, StdDev: math.Sqrt(4.5)}},
		{"tied modes", []dice.StructuredResult{
			{Result: 3}, {Result: 1}, {Result: 2}, {Result: 1}, {Result: 3},
		}, &dice.ResultStats{N: 5, Sum: 10, Mean: 2, Median: 2, Mode: []int{1, 3}, StdDev: 1}},
		{"one mode", []dice.StructuredResult{
			{Result: -1}, {Result: 2}, {Result: 2},
		}, &dice.ResultStats{N: 3, Sum: 3, Mean: 1, Median: 2, Mode: []int{2}, StdDev: math.Sqrt(3)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.rolls)
			if got := dice.CalculateStats(tc.rolls); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(tc.rolls, before) {
				t.Error("CalculateStats modified the input rolls")
			}
		})
	}
}
