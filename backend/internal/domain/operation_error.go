package domain

// OperationError adds deliberately public diagnostic context without exposing
// the underlying cause. Errors.As/Is continue to work through Unwrap.
type OperationError struct {
	Cause                                     error
	Reason, Operation, Message, Field, Action string
}

func (e *OperationError) Error() string { return e.Message }
func (e *OperationError) Unwrap() error { return e.Cause }
