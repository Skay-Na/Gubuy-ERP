package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"erp-backend/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type bookkeepingServiceError struct {
	status  int
	message string
	err     error
}

func (e *bookkeepingServiceError) Error() string { return e.message }
func (e *bookkeepingServiceError) Unwrap() error { return e.err }

func bookkeepingFailure(status int, message string, err error) error {
	return &bookkeepingServiceError{status: status, message: message, err: err}
}

func bookkeepingHTTPError(err error) (int, string) {
	var serviceErr *bookkeepingServiceError
	if errors.As(err, &serviceErr) {
		return serviceErr.status, serviceErr.message
	}
	return http.StatusInternalServerError, "记账失败"
}

// postBookkeepingEntry is the single deterministic write path used by the
// bookkeeping page and Agent expense confirmation. The caller owns the
// transaction and any one-use draft or AI-import lock.
func postBookkeepingEntry(
	tx *gorm.DB,
	req CreateBookkeepingEntryRequest,
	occurredAt time.Time,
) (models.FinancialLog, *models.Order, error) {
	linkedOrder, err := resolveBookkeepingOrder(tx, &req)
	if err != nil {
		return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusBadRequest, err.Error(), err)
	}
	if req.Category == "渠道奖励" && linkedOrder == nil {
		return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusBadRequest, errReferralRewardRequiresOrder.Error(), errReferralRewardRequiresOrder)
	}
	if linkedOrder != nil {
		if req.Category == "渠道奖励" {
			var previousPayments int64
			if err := tx.Model(&models.FinancialLog{}).
				Where("related_no = ? AND category IN ? AND flow_type = ? AND reversal_pair_id IS NULL", linkedOrder.OrderNo, []string{"渠道奖励", "第三方奖励"}, bookkeepingExpense).
				Count(&previousPayments).Error; err != nil {
				return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "检查历史渠道奖励流水失败", err)
			}
			if previousPayments > 0 {
				return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusConflict, "该订单已有渠道奖励支出流水，请先核对后再记账", errReferralRewardAlreadyPaid)
			}
		}

		field, fieldErr := bookkeepingOrderField(req, *linkedOrder)
		if fieldErr != nil {
			status := http.StatusBadRequest
			if errors.Is(fieldErr, errReferralRewardAlreadyPaid) {
				status = http.StatusConflict
			}
			return models.FinancialLog{}, nil, bookkeepingFailure(status, fieldErr.Error(), fieldErr)
		}
		// 退款防重：累计退款超过订单实付金额时拒绝，与支出表路径共用同一上限校验。
		if req.EntryType == bookkeepingExpense && strings.Contains(req.Category, "退款") {
			if err := checkRefundLimitForOrder(tx, *linkedOrder, req.Amount); err != nil {
				return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusBadRequest, err.Error(), err)
			}
		}
		if field != "" && req.Category != "渠道奖励" {
			if err := tx.Model(linkedOrder).
				UpdateColumn(field, gorm.Expr(field+" + ?", req.Amount)).Error; err != nil {
				return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "订单费用同步失败", err)
			}
		}
	}

	var account models.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, req.AccountID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusNotFound, "资金账户不存在", err)
		}
		return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "资金账户读取失败", err)
	}
	balanceExpression := gorm.Expr("balance + ?", req.Amount)
	if req.EntryType == bookkeepingExpense {
		balanceExpression = gorm.Expr("balance - ?", req.Amount)
	}
	if err := tx.Model(&account).UpdateColumn("balance", balanceExpression).Error; err != nil {
		return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "账户余额更新失败", err)
	}
	if err := tx.First(&account, req.AccountID).Error; err != nil {
		return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "账户余额读取失败", err)
	}

	entry := models.FinancialLog{
		AccountID:    req.AccountID,
		FlowType:     req.EntryType,
		Category:     req.Category,
		Amount:       req.Amount,
		BalanceAfter: account.Balance,
		Counterparty: req.Counterparty,
		RelatedNo:    req.RelatedNo,
		Remark:       req.Remark,
		SourceType:   "manual",
		CreatedAt:    occurredAt,
	}
	if strings.TrimSpace(req.ClientRequestID) != "" {
		entry.ClientRequestID = &req.ClientRequestID
	}
	if err := tx.Create(&entry).Error; err != nil {
		return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "记账流水保存失败", err)
	}
	if req.Category == "渠道奖励" && linkedOrder != nil {
		updates := map[string]interface{}{
			"referral_fee":         req.Amount,
			"is_referral_fee_paid": true,
		}
		if err := tx.Model(linkedOrder).Updates(updates).Error; err != nil {
			return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "订单奖励状态同步失败", err)
		}
		linkedOrder.ReferralFee = req.Amount
		linkedOrder.IsReferralFeePaid = true
	}
	if req.EntryType == bookkeepingExpense && linkedOrder != nil && strings.Contains(req.Category, "退款") {
		if err := postExitOrderRefundAlert(tx, *linkedOrder, req.Category, req.Amount, &entry.ID, time.Now()); err != nil {
			return models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "离职后订单退款告警写入失败", err)
		}
	}
	return entry, linkedOrder, nil
}

func postExitOrderRefundAlert(tx *gorm.DB, order models.Order, category string, amount float64, financialLogID *uint, occurredAt time.Time) error {
	if !strings.Contains(category, "退款") {
		return nil
	}
	return PostExitOrderChangeAlerts(tx, order, "order_refund", amount, financialLogID, occurredAt)
}

// reverseManualFinancialLog 冲销一条手工记账流水（source_type='manual'），
// 按 append-only 方式写入配对红冲流水、回滚账户余额及关联订单字段，不改历史快照。
func reverseManualFinancialLog(
	tx *gorm.DB,
	logID uint,
	reason string,
) (models.FinancialLog, models.FinancialLog, *models.Order, error) {
	var orig models.FinancialLog
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&orig, logID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusNotFound, "财务流水不存在", err)
		}
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "查询财务流水失败", err)
	}
	if orig.SourceType != "manual" {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusBadRequest, "仅支持冲销手工记账流水，系统自动流水请走对应业务撤销", nil)
	}
	if orig.FlowType != bookkeepingIncome && orig.FlowType != bookkeepingExpense {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusBadRequest, "仅支持冲销收入或支出流水", nil)
	}
	if orig.ReversalPairID != nil {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusConflict, "该流水已被冲销，请勿重复操作", nil)
	}
	var existingPairCount int64
	if err := tx.Model(&models.FinancialLog{}).Where("reversal_pair_id = ?", orig.ID).Count(&existingPairCount).Error; err != nil {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "校验冲销状态失败", err)
	}
	if existingPairCount > 0 {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusConflict, "该流水已被冲销，请勿重复操作", nil)
	}

	var account models.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, orig.AccountID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusNotFound, "关联资金账户不存在", err)
		}
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "锁定资金账户失败", err)
	}

	reverseFlowType := bookkeepingExpense
	balanceExpr := gorm.Expr("balance - ?", orig.Amount)
	if orig.FlowType == bookkeepingExpense {
		reverseFlowType = bookkeepingIncome
		balanceExpr = gorm.Expr("balance + ?", orig.Amount)
	}
	if err := tx.Model(&account).UpdateColumn("balance", balanceExpr).Error; err != nil {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "回滚账户余额失败", err)
	}
	if err := tx.First(&account, orig.AccountID).Error; err != nil {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "读取账户余额失败", err)
	}

	var linkedOrder *models.Order
	if orig.FlowType == bookkeepingExpense && strings.TrimSpace(orig.RelatedNo) != "" {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", strings.TrimSpace(orig.RelatedNo)).First(&order).Error; err == nil {
			linkedOrder = &order
			if orig.Category == "渠道奖励" {
				newReferralFee := order.ReferralFee - orig.Amount
				if newReferralFee < 0 {
					newReferralFee = 0
				}
				updates := map[string]interface{}{
					"referral_fee":         newReferralFee,
					"is_referral_fee_paid": newReferralFee > 0.005,
				}
				if err := tx.Model(&order).Updates(updates).Error; err != nil {
					return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "回滚订单渠道奖励失败", err)
				}
				order.ReferralFee = newReferralFee
				order.IsReferralFeePaid = newReferralFee > 0.005
			} else if field := bookkeepingOrderFields[orig.Category]; field != "" {
				if err := tx.Model(&order).UpdateColumn(field, gorm.Expr("GREATEST("+field+" - ?, 0)", orig.Amount)).Error; err != nil {
					return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "回滚订单关联费用失败", err)
				}
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "查询关联订单失败", err)
		}
	}

	pairID := orig.ID
	if err := tx.Model(&orig).Update("reversal_pair_id", pairID).Error; err != nil {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "标记原流水冲销状态失败", err)
	}
	orig.ReversalPairID = &pairID

	remark := fmt.Sprintf("冲销流水 #%d（原分类：%s，原时间：%s）", orig.ID, orig.Category, orig.CreatedAt.Format("2006-01-02 15:04"))
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		remark = remark + " · " + trimmed
	}
	runes := []rune(remark)
	if len(runes) > 255 {
		remark = string(runes[:255])
	}

	reversalLog := models.FinancialLog{
		AccountID:      orig.AccountID,
		FlowType:       reverseFlowType,
		Category:       "手工冲销",
		Amount:         orig.Amount,
		BalanceAfter:   account.Balance,
		Counterparty:   orig.Counterparty,
		RelatedNo:      orig.RelatedNo,
		Remark:         remark,
		SourceType:     "manual",
		ReversalPairID: &pairID,
	}
	if err := tx.Create(&reversalLog).Error; err != nil {
		return models.FinancialLog{}, models.FinancialLog{}, nil, bookkeepingFailure(http.StatusInternalServerError, "写入冲销流水失败", err)
	}
	return orig, reversalLog, linkedOrder, nil
}
