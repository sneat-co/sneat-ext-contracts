package contract4debtus

import (
	"context"
	"fmt"
	"time"
)

const TransferDueDateContractVersion = 1

type SetTransferDueDateRequest struct {
	ContractVersion  int    `json:"contractVersion"`
	SpaceID          string `json:"spaceID"`
	TransferID       string `json:"transferID"`
	Title            string `json:"title"`
	DueDate          string `json:"dueDate,omitempty"`
	ExpectedRevision uint64 `json:"expectedRevision"`
	OperationKey     string `json:"operationKey"`
	TodoListID       string `json:"todoListID,omitempty"`
	ActorUserID      string `json:"-"`
}

func (r SetTransferDueDateRequest) Validate() error {
	if r.ContractVersion != TransferDueDateContractVersion {
		return fmt.Errorf("%w: unsupported transfer due-date contract version", ErrInvalidRequest)
	}
	for name, value := range map[string]string{"spaceID": r.SpaceID, "transferID": r.TransferID, "operation key": r.OperationKey} {
		if err := validateID(name, value); err != nil {
			return err
		}
	}
	return validateDueDateCommand(r.Title, r.DueDate, r.TodoListID, r.ExpectedRevision, r.ActorUserID)
}

type TransferDueDateResult struct {
	ContractVersion  int                          `json:"contractVersion"`
	SpaceID          string                       `json:"spaceID"`
	TransferID       string                       `json:"transferID"`
	Revision         uint64                       `json:"revision"`
	Title            string                       `json:"title,omitempty"`
	DueDate          string                       `json:"dueDate,omitempty"`
	HappeningID      string                       `json:"happeningID"`
	State            SourceObligationDueDateState `json:"state"`
	TodoListID       string                       `json:"todoListID,omitempty"`
	TodoItemID       string                       `json:"todoItemID,omitempty"`
	UpdatedAt        time.Time                    `json:"updatedAt"`
	UpdatedBy        string                       `json:"updatedBy"`
	Currency         string                       `json:"currency"`
	OutstandingMinor ExactMinorAmountString       `json:"outstandingMinor"`
}

func (r TransferDueDateResult) Validate() error {
	if r.ContractVersion != TransferDueDateContractVersion || r.Revision == 0 || r.Revision > maxBrowserSafeInteger {
		return fmt.Errorf("%w: invalid transfer due-date result version or revision", ErrInvalidRequest)
	}
	for name, value := range map[string]string{"spaceID": r.SpaceID, "transferID": r.TransferID, "happeningID": r.HappeningID, "updatedBy": r.UpdatedBy} {
		if err := validateID(name, value); err != nil {
			return err
		}
	}
	if err := validateOptionalTitle(r.Title); err != nil {
		return err
	}
	if r.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: updatedAt is required", ErrInvalidRequest)
	}
	if !isCurrencyCode(r.Currency) {
		return fmt.Errorf("%w: invalid currency", ErrInvalidRequest)
	}
	if _, err := r.OutstandingMinor.MinorUnits(); err != nil {
		return fmt.Errorf("%w: invalid outstandingMinor", ErrInvalidRequest)
	}
	if err := validateOptionalDueDate(r.DueDate); err != nil {
		return err
	}
	return validateDueDateState(r.State, r.DueDate)
}

type TransferDueDates interface {
	SetTransferDueDate(context.Context, SetTransferDueDateRequest) (TransferDueDateResult, error)
	GetTransferDueDate(context.Context, GetTransferDueDateRequest) (TransferDueDateResult, error)
	RecordTransferRepayment(context.Context, RecordTransferRepaymentRequest) (RecordTransferRepaymentResult, error)
}

type GetTransferDueDateRequest struct {
	SpaceID     string `json:"spaceID"`
	TransferID  string `json:"transferID"`
	ActorUserID string `json:"-"`
}

func (r GetTransferDueDateRequest) Validate() error {
	for name, value := range map[string]string{"spaceID": r.SpaceID, "transferID": r.TransferID, "actor": r.ActorUserID} {
		if err := validateID(name, value); err != nil {
			return err
		}
	}
	return nil
}

type RecordTransferRepaymentRequest struct {
	ContractVersion int                    `json:"contractVersion"`
	SpaceID         string                 `json:"spaceID"`
	TransferID      string                 `json:"transferID"`
	Currency        string                 `json:"currency"`
	AmountMinor     ExactMinorAmountString `json:"amountMinor"`
	RepaidAt        time.Time              `json:"repaidAt"`
	OperationKey    string                 `json:"operationKey"`
	ActorUserID     string                 `json:"-"`
}

func (r RecordTransferRepaymentRequest) Validate() error {
	if r.ContractVersion != TransferDueDateContractVersion {
		return fmt.Errorf("%w: unsupported transfer repayment contract version", ErrInvalidRequest)
	}
	for name, value := range map[string]string{"spaceID": r.SpaceID, "transferID": r.TransferID, "operationKey": r.OperationKey, "actor": r.ActorUserID} {
		if err := validateID(name, value); err != nil {
			return err
		}
	}
	if !isCurrencyCode(r.Currency) {
		return fmt.Errorf("%w: currency must be 3 uppercase letters", ErrInvalidRequest)
	}
	minor, err := r.AmountMinor.MinorUnits()
	if err != nil || minor <= 0 {
		return fmt.Errorf("%w: amountMinor must be positive: %v", ErrInvalidRequest, err)
	}
	if _, offset := r.RepaidAt.Zone(); r.RepaidAt.IsZero() || offset != 0 || r.RepaidAt.Nanosecond()%int(time.Millisecond) != 0 {
		return fmt.Errorf("%w: repaidAt must be UTC with millisecond precision", ErrInvalidRequest)
	}
	return nil
}

type RecordTransferRepaymentResult struct {
	ContractVersion  int                    `json:"contractVersion"`
	SpaceID          string                 `json:"spaceID"`
	TransferID       string                 `json:"transferID"`
	RepaymentID      string                 `json:"repaymentID"`
	OutstandingMinor ExactMinorAmountString `json:"outstandingMinor"`
	FullyRepaid      bool                   `json:"fullyRepaid"`
	DueDateTask      TransferDueDateResult  `json:"dueDateTask"`
}

// Validate checks the receipt invariants consumers rely on, including that
// the embedded due-date task belongs to the repaid transfer.
func (r RecordTransferRepaymentResult) Validate() error {
	if r.ContractVersion != TransferDueDateContractVersion {
		return fmt.Errorf("%w: unsupported transfer repayment contract version", ErrInvalidRequest)
	}
	for name, value := range map[string]string{"spaceID": r.SpaceID, "transferID": r.TransferID, "repaymentID": r.RepaymentID} {
		if err := validateID(name, value); err != nil {
			return err
		}
	}
	if _, err := r.OutstandingMinor.MinorUnits(); err != nil {
		return fmt.Errorf("%w: invalid outstandingMinor", ErrInvalidRequest)
	}
	if err := r.DueDateTask.Validate(); err != nil {
		return err
	}
	if r.DueDateTask.SpaceID != r.SpaceID {
		return fmt.Errorf("%w: due-date task spaceID differs from repayment", ErrInvalidRequest)
	}
	if r.DueDateTask.TransferID != r.TransferID {
		return fmt.Errorf("%w: due-date task transferID differs from repayment", ErrInvalidRequest)
	}
	return nil
}
