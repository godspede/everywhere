// internal/client/errors.go
package client

import "fmt"

// ErrorCode mirrors the CLI's exit codes for failures originating in the
// client. cmd/everywhere maps these directly to os.Exit values.
type ErrorCode int

const (
	CodeOK         ErrorCode = 0
	CodeGeneric    ErrorCode = 1
	CodeUsage      ErrorCode = 2
	CodeConfig     ErrorCode = 3
	CodeUnreach    ErrorCode = 4 // server not running / wrong port / DNS / timeout
	CodeAuth       ErrorCode = 5 // 401 from server
	CodeUnexpected ErrorCode = 6 // got a response, but not Everything's shape
)

// ClientError wraps an underlying error with an ErrorCode that the CLI
// translates to its exit code.
type ClientError struct {
	Code ErrorCode
	Msg  string
	Err  error
}

func (e *ClientError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Msg, e.Err)
	}
	return e.Msg
}

func (e *ClientError) Unwrap() error { return e.Err }

func unreach(host string, port int, cause error) *ClientError {
	return &ClientError{
		Code: CodeUnreach,
		Msg:  fmt.Sprintf("could not reach Everything at %s:%d", host, port),
		Err:  cause,
	}
}

func authFail(host string, port int) *ClientError {
	return &ClientError{
		Code: CodeAuth,
		Msg:  fmt.Sprintf("Everything at %s:%d rejected credentials (HTTP 401)", host, port),
	}
}

func unexpected(host string, port int, detail string) *ClientError {
	return &ClientError{
		Code: CodeUnexpected,
		Msg:  fmt.Sprintf("got a response from %s:%d but it doesn't look like Everything: %s", host, port, detail),
	}
}
