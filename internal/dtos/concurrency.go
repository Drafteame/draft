package dtos

import "strings"

// splitConcurrency splits a reserved concurrency such as "medium.http" into its
// tier ("medium") and kind ("http" or "eventDriven").
func splitConcurrency(v string) (string, string) {
	tier, kind, _ := strings.Cut(v, ".")
	return tier, kind
}

// ConcurrencyTier returns the tier of the reserved concurrency ("medium" in "medium.http").
func (i ServiceInput) ConcurrencyTier() string {
	tier, _ := splitConcurrency(i.ReservedConcurrency)
	return tier
}

// ConcurrencyKind returns the kind of the reserved concurrency ("http" in "medium.http").
func (i ServiceInput) ConcurrencyKind() string {
	_, kind := splitConcurrency(i.ReservedConcurrency)
	return kind
}

// ConcurrencyTier returns the tier of the reserved concurrency ("medium" in "medium.http").
func (i LambdaInput) ConcurrencyTier() string {
	tier, _ := splitConcurrency(i.ReservedConcurrency)
	return tier
}

// ConcurrencyKind returns the kind of the reserved concurrency ("http" in "medium.http").
func (i LambdaInput) ConcurrencyKind() string {
	_, kind := splitConcurrency(i.ReservedConcurrency)
	return kind
}
