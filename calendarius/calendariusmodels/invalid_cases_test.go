package calendariusmodels

import (
	"strings"
	"testing"
)

// invalidCase mutates one field of an otherwise valid value and names the
// error text that identifies the rule expected to reject it.
type invalidCase[T any] struct {
	want   string
	mutate func(*T)
}

func assertRejected(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("accepted, want an error mentioning %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want it to mention %q", err, want)
	}
}

func runInvalidCases[T any](t *testing.T, valid func() T, validate func(T) error, cases map[string]invalidCase[T]) {
	t.Helper()
	if err := validate(valid()); err != nil {
		t.Fatalf("fixture is invalid: %v", err)
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			value := valid()
			c.mutate(&value)
			assertRejected(t, validate(value), c.want)
		})
	}
}

const invalidUTF8 = "\xff"

func ptr[T any](v T) *T { return &v }
