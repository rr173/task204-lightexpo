package model

import "errors"

// 领域错误：供 service/httpapi 层映射为 HTTP 状态码。
var (
	ErrNotFound        = errors.New("resource not found")
	ErrConflict        = errors.New("conflict with existing state")
	ErrBadRequest      = errors.New("bad request")
	ErrForbidden       = errors.New("operation not allowed in current state")
	ErrDuplicate       = errors.New("duplicate submission")
	ErrOverLimit       = errors.New("trial is over limit, review required")
	ErrTrialNotRunning = errors.New("trial is not running")
	ErrTrialSealed     = errors.New("trial is sealed")
	ErrSourceInactive  = errors.New("light source is not active")
	ErrNegativeLux     = errors.New("lux must not be negative")
	ErrFutureTime      = errors.New("measured time must not be in the future")
	ErrUnknownCoupon   = errors.New("coupon does not belong to artwork")
)
