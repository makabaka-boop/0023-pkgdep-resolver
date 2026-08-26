package errcode

// Code is a stable machine-readable error code.
type Code string

const (
	InvalidInput  Code = "INVALID_INPUT"
	NotFound      Code = "NOT_FOUND"
	Conflict      Code = "CONFLICT"
	Unprocessable Code = "UNPROCESSABLE"
	Internal      Code = "INTERNAL"
	NotReady      Code = "NOT_READY"
)

// Error wraps an error code with a human message and optional details.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

func New(code Code, msg string) *Error { return &Error{Code: code, Message: msg} }

func WithDetails(code Code, msg string, details any) *Error {
	return &Error{Code: code, Message: msg, Details: details}
}
