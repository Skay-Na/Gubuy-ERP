package controllers

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"erp-backend/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func resolvePaymentAccount(tx *gorm.DB, paymentMethod int, accountID *uint) (models.Account, error) {
	return lookupPaymentAccount(tx, paymentMethod, accountID, true)
}

// lookupPaymentAccount 按显式账户 ID 或支付方式编号解析收款账户。
// 统一入口：CreateOrder 与 PayOrderBalance 共用，避免两处解析行为漂移。
// 解析规则：
//  1. accountID 非空时按账户主键精确查找；
//  2. 否则按支付方式编号映射到规范账户名（支付宝/微信/公户/现金）精确匹配；
//  3. 查不到一律返回明确错误，绝不允许把"支付方式编号"当账户主键回退查询
//     （旧逻辑在账户表 id 与方式编号错位时会把钱记到错误账户，属于假账隐患）。
func lookupPaymentAccount(tx *gorm.DB, paymentMethod int, accountID *uint, lock bool) (models.Account, error) {
	query := tx
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	var account models.Account
	var err error
	if accountID != nil {
		err = query.First(&account, *accountID).Error
		if err != nil {
			return account, fmt.Errorf("收款账户(ID %d)不存在: %w", *accountID, err)
		}
		return account, nil
	}

	name := paymentMethodName(paymentMethod)
	if name == "" {
		return account, fmt.Errorf("不支持的支付方式编号 %d", paymentMethod)
	}
	err = query.Where("name = ?", name).First(&account).Error
	if err != nil {
		return account, fmt.Errorf("未找到与支付方式「%s」对应的收款账户，请检查账户配置", name)
	}
	return account, nil
}

func lockOrderAccounts(tx *gorm.DB, req CreateOrderRequest) error {
	requests := req.PaymentSplits
	if len(requests) == 0 {
		if req.PaymentMethod == 4 {
			return nil
		}
		requests = []PaymentSplitRequest{{PaymentMethod: req.PaymentMethod, AccountID: req.AccountID}}
	}
	accountIDs := make(map[uint]struct{}, len(requests)+1)
	for _, split := range requests {
		account, err := lookupPaymentAccount(tx, split.PaymentMethod, split.AccountID, false)
		if err != nil {
			return err
		}
		accountIDs[account.ID] = struct{}{}
	}
	if req.TradeInAmount > 0 {
		if req.TradeInAccountID == nil || *req.TradeInAccountID == 0 {
			return fmt.Errorf("以旧换新必须选择实际付款账户")
		}
		accountIDs[*req.TradeInAccountID] = struct{}{}
	}
	ids := make([]uint, 0, len(accountIDs))
	for id := range accountIDs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		var account models.Account
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, id).Error; err != nil {
			return err
		}
	}
	return nil
}

func normalizePaymentSplits(tx *gorm.DB, req CreateOrderRequest, receiptAmount, subsidyAmount float64) ([]PaymentBreakdownItem, error) {
	if len(req.PaymentSplits) == 0 {
		if req.PaymentMethod == 4 {
			return nil, fmt.Errorf("请选择至少一个混合支付账户并填写金额")
		}
		account, err := resolvePaymentAccount(tx, req.PaymentMethod, req.AccountID)
		if err != nil {
			return nil, err
		}
		return []PaymentBreakdownItem{{
			PaymentMethod: req.PaymentMethod,
			AccountID:     account.ID,
			Amount:        receiptAmount,
		}}, nil
	}

	var total float64
	splits := make([]PaymentBreakdownItem, 0, len(req.PaymentSplits))
	for _, split := range req.PaymentSplits {
		account, err := resolvePaymentAccount(tx, split.PaymentMethod, split.AccountID)
		if err != nil {
			return nil, err
		}

		// 国补混付时，公户填写的是 POS 原始刷卡金额（含国补）。
		// 国补部分不会实际到账公户，订单收款、账户余额和财务流水必须记录净到账。
		netAmount := split.Amount
		if req.IsSubsidy && req.PaymentMethod == 4 && req.DepositAmount == 0 && split.PaymentMethod == 3 {
			netAmount -= subsidyAmount
		}
		if netAmount < 0 {
			return nil, fmt.Errorf("公户原始金额不足以扣除国补 ¥%.2f", subsidyAmount)
		}

		total += netAmount
		splits = append(splits, PaymentBreakdownItem{
			PaymentMethod: split.PaymentMethod,
			AccountID:     account.ID,
			Amount:        netAmount,
		})
	}
	if math.Abs(total-receiptAmount) > 0.01 {
		return nil, fmt.Errorf("混合支付净到账金额合计 ¥%.2f 与本次应收 ¥%.2f 不一致", total, receiptAmount)
	}
	return splits, nil
}

func createTradeInExpense(tx *gorm.DB, orderNo string, req CreateOrderRequest, occurredAt time.Time) error {
	if req.TradeInAmount <= 0 {
		return nil
	}
	if req.TradeInAccountID == nil || *req.TradeInAccountID == 0 {
		return fmt.Errorf("以旧换新必须选择实际付款账户")
	}

	var account models.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, *req.TradeInAccountID).Error; err != nil {
		return fmt.Errorf("查询以旧换新付款账户: %w", err)
	}

	if err := tx.Model(&account).UpdateColumn("balance", gorm.Expr("balance - ?", req.TradeInAmount)).Error; err != nil {
		return fmt.Errorf("以旧换新支出账户扣款失败")
	}

	remarkParts := []string{fmt.Sprintf("订单 %s 以旧换新付款给客户", orderNo)}
	if strings.TrimSpace(req.TradeInType) != "" {
		remarkParts = append(remarkParts, "旧件品类: "+strings.TrimSpace(req.TradeInType))
	}
	if strings.TrimSpace(req.TradeInRemark) != "" {
		remarkParts = append(remarkParts, "备注: "+strings.TrimSpace(req.TradeInRemark))
	}
	remark := strings.Join(remarkParts, "；")

	expense := models.Expense{
		ExpenseType: "以旧换新",
		Amount:      req.TradeInAmount,
		Remark:      remark,
		AccountID:   &account.ID,
		RelatedNo:   orderNo,
		CreatedAt:   occurredAt,
	}
	if err := tx.Create(&expense).Error; err != nil {
		return fmt.Errorf("以旧换新支出记录创建失败")
	}

	var updatedAccount models.Account
	if err := tx.First(&updatedAccount, account.ID).Error; err != nil {
		return fmt.Errorf("读取以旧换新账户余额: %w", err)
	}
	if err := WriteFinancialLog(tx, account.ID, 2, "以旧换新", req.TradeInAmount, updatedAccount.Balance, orderNo, remark, occurredAt); err != nil {
		return fmt.Errorf("以旧换新财务流水写入失败")
	}

	return nil
}

func encodePaymentBreakdown(splits []PaymentBreakdownItem) string {
	data, err := json.Marshal(splits)
	if err != nil {
		return ""
	}
	return string(data)
}

func getOrderPaymentBreakdown(tx *gorm.DB, order models.Order, fallbackAmount float64) ([]PaymentBreakdownItem, error) {
	if order.PaymentBreakdown != "" {
		var splits []PaymentBreakdownItem
		if err := json.Unmarshal([]byte(order.PaymentBreakdown), &splits); err == nil && len(splits) > 0 {
			return splits, nil
		}
	}
	if order.AccountID == nil {
		return nil, nil
	}
	var account models.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, *order.AccountID).Error; err != nil {
		return nil, err
	}
	return []PaymentBreakdownItem{{
		PaymentMethod: order.PaymentMethod,
		AccountID:     account.ID,
		Amount:        fallbackAmount,
	}}, nil
}
