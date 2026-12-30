package dice

import (
	"math"
	"slices"
)

// ResultStats summarizes statistics about a collection of multiple die rolls.
// This does not include the results themselves, but rather the characteristics
// of the overall dataset itself--the total of all the rolls if they were to
// be added together, how many rolls there were in the set, the average roll, etc.
type ResultStats struct {
	N      int     // Number of results included.
	Mean   float64 // Arithmetic mean.
	Median float64 // Median value (middle value if odd number, or mean of middle two if even number).
	Mode   []int   // All values tied for the highest frequency, in ascending order.
	StdDev float64 // Sample standard deviation (divisor N-1).
	Sum    int64   // Sum of all roll results.
}

// CalculateStats analyzes the slice of StructuredResult values returned by a call such
// as Roll or Dieroller.DoRoll, and returns a pointer to a ResultStats structure with a set
// of statistics characterizing that result dataset as a collection. Using this data, you
// can easily take die-roll averages and add together multiple rolls, both common use cases
// in table-top gaming, among other analyses you may desire.
//
// Any invalid or suppressed results in the set are ignored.
// Since meaningful statistical results can't be gleaned with sample sizes less than 2,
// result sets smaller than that will not be analyzed, and nil will be returned instead.
func CalculateStats(results []StructuredResult) *ResultStats {
	if len(results) < 2 {
		return nil
	}

	data := make([]int, 0, len(results))
	var sum int64
	for _, res := range results {
		if res.InvalidRequest || res.ResultSuppressed {
			continue
		}
		data = append(data, res.Result)
		sum += int64(res.Result)
	}
	n := len(data)
	if n < 2 {
		return nil
	}

	slices.Sort(data)
	stats := &ResultStats{N: n, Sum: sum, Mean: float64(sum) / float64(n)}
	mid := n / 2
	stats.Median = float64(data[mid])
	if n%2 == 0 {
		stats.Median = (float64(data[mid-1]) + float64(data[mid])) / 2
	}

	var squaredDeviations float64
	var count, highest int
	for i, x := range data {
		delta := float64(x) - stats.Mean
		squaredDeviations += delta * delta
		count++
		if i+1 < n && data[i+1] == x {
			continue
		}
		if count > highest {
			highest = count
			stats.Mode = stats.Mode[:0]
		}
		if count == highest {
			stats.Mode = append(stats.Mode, x)
		}
		count = 0
	}
	stats.StdDev = math.Sqrt(squaredDeviations / float64(n-1))
	return stats
}
