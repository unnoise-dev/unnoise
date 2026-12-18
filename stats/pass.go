package stats

import "math"

// PassAtK estimates the probability of at least one success in k trials.
// Invalid counts panic, including k outside [1, n].
func PassAtK(n, c, k int) float64 {
	validatePassCounts(n, c, k)
	if n-c < k {
		return 1
	}
	// Evaluate the failure product in log space; Expm1 avoids cancellation
	// when successes are rare.
	logFailure := 0.0
	for j := range c {
		logFailure += math.Log1p(-float64(k) / float64(n-j))
	}
	return -math.Expm1(logFailure)
}

// PassHatK estimates the probability that all k trials succeed.
// Invalid counts panic, including k outside [1, n].
func PassHatK(n, c, k int) float64 {
	validatePassCounts(n, c, k)
	if c < k {
		return 0
	}
	if c == n {
		return 1
	}
	p := 1.0
	for i := range k {
		p = float64(p * (float64(c-i) / float64(n-i)))
	}
	return p
}

func validatePassCounts(n, c, k int) {
	if n < 1 || c < 0 || c > n || k < 1 || k > n {
		panic("stats: invalid pass counts")
	}
}
