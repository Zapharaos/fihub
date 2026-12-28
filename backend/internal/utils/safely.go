package utils

import "go.uber.org/zap"

// Safely runs a background job and logs its panic instead of letting it stop the process: in the monolith, the panic
// of a worker would stop every service.
func Safely(name string, job func()) {
	defer func() {
		if r := recover(); r != nil {
			zap.L().Error("Recovered from a panic in a background job", zap.String("job", name), zap.Any("panic", r),
				zap.Stack("stack"))
		}
	}()
	job()
}
