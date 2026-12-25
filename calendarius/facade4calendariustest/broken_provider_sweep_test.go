package facade4calendariustest

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

var errInjected = errors.New("injected failure")

// anyErrorPasses are the checks that accept any error as a refusal.
var anyErrorPasses = []string{"GetNonExistentEventReturnsError", "UpdateNonExistentEventReturnsError"}

// TestSuitesReportEveryWrongError breaks one call at a time: whichever call a
// check makes, it must report an error it does not expect, and a refusal the
// provider swallowed.
func TestSuitesReportEveryWrongError(t *testing.T) {
	t.Parallel()
	for suite, run := range suites {
		probe, rec := &probe{}, newRecordingT("no such check")
		run(t, rec, probe)
		for _, check := range *rec.names {
			t.Run(suite+"/"+check, func(t *testing.T) {
				t.Parallel()
				failures, calls := runBroken(t, suite, check, nil)
				if len(failures) != 0 {
					t.Fatalf("the reference implementation fails: %q", failures)
				}
				for i := range calls {
					// The two checks that fill a whole day repeat one call
					// hundreds of times; what differs is at either end.
					if calls > 100 && i > 4 && i < calls-15 {
						continue
					}
					sweepCall(t, suite, check, i)
				}
			})
		}
	}
}

func sweepCall(t *testing.T, suite, check string, i int) {
	t.Helper()
	var broken call
	refused := false
	failures, _ := runBroken(t, suite, check, func(c call, result any, err error) (any, error) {
		if c.index != i {
			return result, err
		}
		broken, refused = c, err != nil
		return nil, errInjected
	})
	// Observe has no error to return; the table below covers what it reports.
	if broken.method != "Observe" && !slices.Contains(anyErrorPasses, check) &&
		!strings.Contains(strings.Join(failures, "\n"), errInjected.Error()) {
		t.Errorf("call %d (%s %d) returned an unexpected error; reported %q", i, broken.method, broken.nth, failures)
	}
	if !refused {
		return
	}
	failures, _ = runBroken(t, suite, check, func(c call, result any, err error) (any, error) {
		if c.index == i && err != nil {
			refused = false
			return nil, nil
		}
		return result, err
	})
	// A check that ranges over a map may make another call in this place.
	if !refused && len(failures) == 0 {
		t.Errorf("call %d (%s %d) swallowed its error; nothing reported", i, broken.method, broken.nth)
	}
}
