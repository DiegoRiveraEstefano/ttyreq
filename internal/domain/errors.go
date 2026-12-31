package domain

import "errors"

var (
	// ErrNotFound indicates a requested entity does not exist.
	ErrNotFound = errors.New("not found")
	// ErrAlreadyExists indicates an entity with the same identifier already exists.
	ErrAlreadyExists = errors.New("already exists")
	// ErrInvalidFormat indicates a .ttyreq file or expression could not be parsed.
	ErrInvalidFormat = errors.New("invalid format")
	// ErrValidation indicates invalid domain input.
	ErrValidation = errors.New("validation error")
	// ErrScriptTimeout indicates a Lua script exceeded its execution deadline.
	ErrScriptTimeout = errors.New("script execution timed out")
	// ErrRequestAborted indicates a pre-request script or middleware aborted the request.
	ErrRequestAborted = errors.New("request aborted")
	// ErrInvalidPath indicates an unsafe or malformed relative path or slug.
	ErrInvalidPath = errors.New("invalid path")
)
