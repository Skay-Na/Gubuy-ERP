package controllers

import (
	"time"

	"erp-backend/config"
	"erp-backend/models"

	"gorm.io/gorm"
)

const signedFlow = "CASE WHEN flow_type=1 THEN amount ELSE -amount END"
const receiptFilter = "related_no <> '' AND ((flow_type=1 AND category IN ('预付定金','销售货款')) OR (flow_type=2 AND category IN ('退还定金','订单取消退款','订单红冲')))"

func dashboardFlows(start, end time.Time, receipts bool) *gorm.DB {
	accounts := config.DB.Model(&models.Account{}).Select("id").Where("name NOT IN ?", ledgerAccountNames)
	q := config.DB.Model(&models.FinancialLog{}).Where("account_id IN (?) AND flow_type IN (1,2) AND reversal_pair_id IS NULL", accounts)
	if receipts {
		q = q.Where(receiptFilter)
	}
	if !start.IsZero() {
		q = q.Where("created_at >= ? AND created_at <= ?", start, end)
	}
	return q
}

func dashboardActivity(s *FinanceSummaryResponse, start, end time.Time) error {
	for _, metric := range []struct {
		receipts bool
		value    *float64
	}{
		{true, &s.CustomerReceipts}, {false, &s.CashFlow},
	} {
		if err := dashboardFlows(start, end, metric.receipts).Select("COALESCE(SUM(" + signedFlow + "),0)").Scan(metric.value).Error; err != nil {
			return err
		}
	}
	items := config.DB.Table("order_items").Joins("JOIN orders ON orders.id=order_items.order_id").
		Where("orders.order_status=1 AND orders.deleted_at IS NULL AND order_items.is_gift = ?", false)
	if !start.IsZero() {
		items = items.Where("orders.created_at >= ? AND orders.created_at <= ?", start, end)
	}
	if err := items.Select("COALESCE(SUM(order_items.quantity),0)").Scan(&s.SoldQuantity).Error; err != nil {
		return err
	}
	for _, task := range []struct {
		filter string
		count  *int64
	}{
		{"pending_delivery", &s.PendingDelivery}, {"pending_install", &s.PendingInstall},
	} {
		q := applyOrderFilters(config.DB.Model(&models.Order{}), "", "", "", task.filter, "1", "", "", "", "", "", 0)
		if err := q.Count(task.count).Error; err != nil {
			return err
		}
	}
	if err := config.DB.Model(&models.StocktakeBatch{}).Where("status = ?", "in_progress").Count(&s.ActiveCounts).Error; err != nil {
		return err
	}
	month := time.Now().Format("2006-01")
	return config.DB.Model(&models.StocktakeBatch{}).Where("status = ? AND created_at >= ?", "completed", month+"-01").Count(&s.CompletedCounts).Error
}

func dashboardFlowDetails(start, end time.Time, receipts bool, page, size int) ([]BreakdownLogRow, int64, float64, error) {
	var rows []BreakdownLogRow
	var count int64
	var total float64
	if err := dashboardFlows(start, end, receipts).Count(&count).Error; err != nil {
		return nil, 0, 0, err
	}
	if err := dashboardFlows(start, end, receipts).Select("COALESCE(SUM(" + signedFlow + "),0)").Scan(&total).Error; err != nil {
		return nil, 0, 0, err
	}
	err := dashboardFlows(start, end, receipts).Select("id, DATE_FORMAT(created_at, '%Y-%m-%d') as created_at, flow_type, category, " + signedFlow + " AS amount, balance_after, counterparty, related_no, remark").
		Order("created_at desc, id desc").Offset((page - 1) * size).Limit(size).Scan(&rows).Error
	return rows, count, total, err
}
