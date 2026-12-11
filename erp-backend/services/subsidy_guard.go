package services

import (
	"errors"
	"fmt"

	"erp-backend/models"

	"gorm.io/gorm"
)

// ErrSubsidyReceiptLookup 查询核销记录失败（区别于业务拦截，便于上层映射 500）
var ErrSubsidyReceiptLookup = errors.New("查询国补核销记录失败")

// GuardOrderSubsidyReversal 国补核销联动校验（M-3，2026-12-11 安全批次）。
// 已核销回款的订单不允许直接取消/红冲：核销记录（SubsidyReceipt）是
// 回款池→订单的资金分配台账，直接取消订单会让台账与订单状态脱节，
// 破坏国补资金口径；须先在国补回款池处理核销。
// tx 须为调用方事务（与订单行锁同一事务，保证判定与取消原子）。
// 返回 nil 表示放行；业务拦截与查询失败均以 error 返回（用 errors.Is 区分）。
func GuardOrderSubsidyReversal(tx *gorm.DB, orderID uint, orderNo string) error {
	var receiptCount int64
	if err := tx.Model(&models.SubsidyReceipt{}).Where("order_id = ?", orderID).Count(&receiptCount).Error; err != nil {
		return fmt.Errorf("%w: %v", ErrSubsidyReceiptLookup, err)
	}
	if receiptCount > 0 {
		return fmt.Errorf("订单 %s 已有 %d 笔国补回款核销记录，取消/红冲会破坏回款池台账；请先到「国补管理」撤销该订单的核销后再操作", orderNo, receiptCount)
	}
	return nil
}
