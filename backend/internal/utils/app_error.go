package utils

import "fmt"

type AppError struct {
	Code       string
	Message    string
	HTTPStatus int
	Details    any
	Cause      error
}

func NewAppError(
	code string,
	message string,
	statusCode int,
	details any,
) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: statusCode,
		Details:    details,
	}
}

func WrapAppError(
	cause error,
	code string,
	message string,
	statusCode int,
	details any,
) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: statusCode,
		Details:    details,
		Cause:      cause,
	}
}

func (appError *AppError) Error() string {
	if appError.Cause == nil {
		return appError.Message
	}

	return fmt.Sprintf("%s: %v", appError.Message, appError.Cause)
}

func (appError *AppError) Unwrap() error {
	return appError.Cause
}

func (appError *AppError) StatusCode() int {
	return appError.HTTPStatus
}
