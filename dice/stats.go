package dice

import (
	"math"
	"slices"
)

// ResultStats summarizes the visible, valid results of a die-roll request.
type ResultStats struct {
	N      int     // Number of results included.
	Mean   float64 // Arithmetic mean.
	Median float64
	Mode   []int   // All values tied for the highest frequency, in ascending order.
	StdDev float64 // Sample standard deviation (divisor N-1).
	Sum    int64
}

// CalculateStats summarizes the results returned by Roll or DieRoller.DoRoll.
// It ignores invalid and suppressed results and returns nil if fewer than
// two results remain. It does not modify the input.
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
