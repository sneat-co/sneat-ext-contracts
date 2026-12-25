package contract4competiostest

import (
	"iter"
	"maps"
	"slices"

	"github.com/sneat-co/sneat-ext-contracts/competios/contract4competios"
)

// must returns the value of a constructor whose input this package controls.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// inOrder yields the entries of a table by name, so that a suite reports the
// same violations in the same order on every run.
func inOrder[T any](table map[string]T) iter.Seq2[string, T] {
	return func(yield func(string, T) bool) {
		for _, name := range slices.Sorted(maps.Keys(table)) {
			if !yield(name, table[name]) {
				return
			}
		}
	}
}

func slotCount(profile contract4competios.ExecutionProfile) int {
	if profile.ProviderExecuted != nil {
		return len(profile.ProviderExecuted.Slots)
	}
	return len(profile.ParticipantScheduled.Slots)
}
