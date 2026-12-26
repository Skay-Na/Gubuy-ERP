package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"erp-backend/config"
	"erp-backend/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupBookkeepingReversalTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.Account{},
		&models.FinancialLog{},
		&models.Category{},
		&models.Product{},
		&models.Order{},
		&models.OrderItem{},
	); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	prevDB := config.DB
	config.DB = db
	t.Cleanup(func() {
		config.DB = prevDB
	})
	return db
}

func TestReverseManualFinancialLogAndOrderRollback(t *testing.T) {
	db := setupBookkeepingReversalTestDB(t)

	acc := models.Account{Name: "微信", Balance: 1000}
	if err := db.Create(&acc).Error; err != nil {
		t.Fatalf("create account: %v", err)
	}
	cat := models.Category{Name: "空调"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	prod := models.Product{Name: "KFR-35GW", CategoryID: cat.ID}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	order := models.Order{
		OrderNo:         "QA-REVERSAL-01",
		CustomerName:    "隔离测试客户",
		CustomerPhone:   "QA-PHONE",
		TotalAmount:     3000,
		ActualPayAmount: 3000,
		OrderStatus:     1,
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := db.Create(&models.OrderItem{
		OrderID:   order.ID,
		ProductID: prod.ID,
		Quantity:  1,
		UnitPrice: 3000,
	}).Error; err != nil {
		t.Fatalf("create order item: %v", err)
	}

	var manualLog models.FinancialLog
	err := db.Transaction(func(tx *gorm.DB) error {
		var postErr error
		manualLog, _, postErr = postBookkeepingEntry(tx, CreateBookkeepingEntryRequest{
			EntryType:    bookkeepingExpense,
			Category:     "渠道奖励",
			Amount:       200,
			AccountID:    acc.ID,
			OrderID:      order.ID,
			Counterparty: "李四",
			Remark:       "测试奖励",
		}, time.Now())
		return postErr
	})
	if err != nil {
		t.Fatalf("postBookkeepingEntry: %v", err)
	}

	// 1. 冲销手工流水并校验余额与订单字段回滚
	var orig, rev models.FinancialLog
	err = db.Transaction(func(tx *gorm.DB) error {
		var revErr error
		orig, rev, _, revErr = reverseManualFinancialLog(tx, manualLog.ID, "金额录错")
		return revErr
	})
	if err != nil {
		t.Fatalf("reverseManualFinancialLog: %v", err)
	}
	if orig.ReversalPairID == nil || *orig.ReversalPairID != manualLog.ID {
		t.Fatalf("expected orig ReversalPairID=%d, got %v", manualLog.ID, orig.ReversalPairID)
	}
	if rev.FlowType != bookkeepingIncome || rev.Category != "手工冲销" || rev.Amount != 200 {
		t.Fatalf("unexpected reversal log: %+v", rev)
	}

	var updatedAcc models.Account
	db.First(&updatedAcc, acc.ID)
	if updatedAcc.Balance != 1000 {
		t.Fatalf("expected balance restored to 1000, got %.2f", updatedAcc.Balance)
	}

	var updatedOrder models.Order
	db.First(&updatedOrder, order.ID)
	if updatedOrder.ReferralFee != 0 || updatedOrder.IsReferralFeePaid {
		t.Fatalf("expected referral fee rolled back, got fee=%.2f paid=%v", updatedOrder.ReferralFee, updatedOrder.IsReferralFeePaid)
	}

	// 2. 幂等校验：重复冲销返回 409
	err = db.Transaction(func(tx *gorm.DB) error {
		_, _, _, revErr := reverseManualFinancialLog(tx, manualLog.ID, "重复")
		return revErr
	})
	status, _ := bookkeepingHTTPError(err)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate reversal, got %d (%v)", status, err)
	}

	// 3. 系统流水（包括工资 PAY-）拒绝冲销（400）
	sysLog := models.FinancialLog{
		AccountID:  acc.ID,
		FlowType:   bookkeepingExpense,
		Category:   "工资",
		Amount:     2000,
		RelatedNo:  "PAY-2026-12-1",
		SourceType: "system",
	}
	db.Create(&sysLog)
	err = db.Transaction(func(tx *gorm.DB) error {
		_, _, _, revErr := reverseManualFinancialLog(tx, sysLog.ID, "")
		return revErr
	})
	status, _ = bookkeepingHTTPError(err)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 for system log reversal, got %d (%v)", status, err)
	}

	// 4. GetFinancialLogs 返回 summary（排除成对冲销）与 related_order 摘要
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/finance/logs?page=1&page_size=20", nil)
	GetFinancialLogs(c)
	if w.Code != http.StatusOK {
		t.Fatalf("GetFinancialLogs status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp struct {
		Code       int                    `json:"code"`
		Total      int64                  `json:"total"`
		Data       []FinancialLogListItem `json:"data"`
		Categories []string               `json:"categories"`
		Summary    FinancialLogSummary    `json:"summary"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Total != 3 {
		t.Fatalf("expected total=3, got %d", resp.Total)
	}
	if resp.Summary.Income != 0 || resp.Summary.Expense != 2000 || resp.Summary.Net != -2000 {
		t.Fatalf("unexpected summary (paired reversal should be excluded): %+v", resp.Summary)
	}
	foundOrderSummary := false
	for _, item := range resp.Data {
		if item.ID == manualLog.ID && item.RelatedOrder != nil {
			foundOrderSummary = true
			if item.RelatedOrder.CustomerName != order.CustomerName || item.RelatedOrder.ItemsSummary != "KFR-35GW ×1" {
				t.Fatalf("unexpected related_order: %+v", item.RelatedOrder)
			}
		}
	}
	if !foundOrderSummary {
		t.Fatalf("expected related_order attached to manual log %d", manualLog.ID)
	}
}
