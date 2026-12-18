package goeval

import "strings"

// Keep these rules identical to examples/intended/router.ts.
func route(text, variant string) string {
	lower := strings.ToLower(text)
	matches := func(words ...string) bool {
		for _, word := range words {
			if strings.Contains(lower, word) {
				return true
			}
		}
		return false
	}
	if matches("invoice", "charge", "payment", "subscription") {
		return "billing"
	}
	order := func() bool { return matches("order", "shipping", "delivery", "tracking") }
	refund := func() bool { return matches("refund", "return", "reimburse") }
	if variant == "head" && order() {
		return "orders"
	}
	if refund() {
		return "refunds"
	}
	if order() {
		return "orders"
	}
	return "support"
}

func cost(text string) float64 { return float64(len(text)) / 1_000_000 }
