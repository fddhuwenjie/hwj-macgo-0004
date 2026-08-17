package domain

import "errors"

var (
	ErrNotFound           = errors.New("记录不存在")
	ErrBatchLocked        = errors.New("批次已锁定")
	ErrInvalidTransition  = errors.New("非法状态转移")
	ErrSpareNotInStock    = errors.New("备件不在库存中")
	ErrSpareAlreadyUsed   = errors.New("备件已被其他设备占用")
	ErrVersionMismatch    = errors.New("试验读数标准版本与工单锁定版本不一致")
	ErrIncompleteTests    = errors.New("必测项目不完整")
	ErrWorkOrderNotTested = errors.New("工单未处于已试验状态")
	ErrWorkOrderNotReviewed = errors.New("工单未处于已复核状态")
)
