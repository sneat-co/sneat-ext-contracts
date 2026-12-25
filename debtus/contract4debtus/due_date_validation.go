package contract4debtus

import (
	"fmt"
	"strings"
	"time"
)

// The rules in this file are shared by the source-obligation and direct
// transfer due-date contracts so the two cannot drift apart.

const (
	maxDueDateTitleBytes = 100
	// maxBrowserSafeInteger is JavaScript's Number.MAX_SAFE_INTEGER.
	maxBrowserSafeInteger = 9_007_199_254_740_991
)

// validateDueDateCommand checks the fields every "set due date" command has.
func validateDueDateCommand(title, dueDate, todoListID string, expectedRevision uint64, actorUserID string) error {
	if title == "" || !isBoundedTitle(title) {
		return fmt.Errorf("%w: title must be trimmed and 1..%d bytes", ErrInvalidRequest, maxDueDateTitleBytes)
	}
	if err := validateOptionalDueDate(dueDate); err != nil {
		return err
	}
	if todoListID != "" {
		if err := validateID("todoListID", todoListID); err != nil {
			return err
		}
	}
	if expectedRevision > maxBrowserSafeInteger {
		return fmt.Errorf("%w: expectedRevision exceeds browser safe integer", ErrInvalidRequest)
	}
	if actorUserID == "" {
		return fmt.Errorf("%w: authenticated actor is required", ErrInvalidRequest)
	}
	return nil
}

func isBoundedTitle(title string) bool {
	return title == strings.TrimSpace(title) && len(title) <= maxDueDateTitleBytes
}

func validateOptionalTitle(title string) error {
	if !isBoundedTitle(title) {
		return fmt.Errorf("%w: title must be trimmed and at most %d bytes", ErrInvalidRequest, maxDueDateTitleBytes)
	}
	return nil
}

func validateOptionalDueDate(dueDate string) error {
	if dueDate == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, dueDate); err != nil {
		return fmt.Errorf("%w: dueDate must be YYYY-MM-DD", ErrInvalidRequest)
	}
	return nil
}

func validateDueDateState(state SourceObligationDueDateState, dueDate string) error {
	switch state {
	case SourceObligationDueDateActive:
		if dueDate == "" {
			return fmt.Errorf("%w: active due-date task requires dueDate", ErrInvalidRequest)
		}
	case SourceObligationDueDateCompleted, SourceObligationDueDateCanceled:
	default:
		return fmt.Errorf("%w: unsupported due-date task state", ErrInvalidRequest)
	}
	return nil
}
