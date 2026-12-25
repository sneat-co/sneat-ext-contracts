package facade4calendariustest

import (
	"sync"
	"testing"
)

// conformanceT is the part of *testing.T the suites need. The checks take it
// instead of *testing.T so that this package's own tests can run them, in
// process, against deliberately broken implementations and assert which rule
// was reported.
type conformanceT interface {
	Helper()
	Errorf(format string, args ...any)
	Fatal(args ...any)
	Fatalf(format string, args ...any)
	Run(name string, check func(t conformanceT)) bool
}

// suiteT is the conformanceT of a real test run.
type suiteT struct{ *testing.T }

func (t suiteT) Run(name string, check func(t conformanceT)) bool {
	t.Helper()
	return t.T.Run(name, func(t *testing.T) { check(suiteT{t}) })
}

// runOn runs a suite as subtests of t, giving newSubject the *testing.T of the
// subtest that asks for it.
func runOn[S any](t *testing.T, newSubject func(t *testing.T) S, suite func(t conformanceT, newSubject func(t conformanceT) S)) {
	t.Helper()
	suite(suiteT{t}, func(t conformanceT) S { return newSubject(t.(suiteT).T) })
}

// concurrentCallers is how many goroutines a concurrency check starts.
const concurrentCallers = 12

// concurrently calls call from concurrentCallers goroutines released together.
// It returns every result, or one of the errors if any call failed.
func concurrently[R any](call func() (R, error)) ([]R, error) {
	results := make([]R, concurrentCallers)
	errs := make([]error, concurrentCallers)
	start := make(chan struct{})
	var done sync.WaitGroup
	for i := range concurrentCallers {
		done.Go(func() {
			<-start
			results[i], errs[i] = call()
		})
	}
	close(start)
	done.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

// withoutPanic runs check and reports a panic in it as a failure of what.
func withoutPanic(t conformanceT, what string, check func()) {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("%s: panicked: %v", what, p)
		}
	}()
	check()
}
