package routers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"erp-backend/config"
	"erp-backend/controllers"
	"erp-backend/middlewares"
	"erp-backend/models"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func TestMonthlyReportArchive(t *testing.T) {
	t.Setenv("ERP_MONTHLY_ENABLED", "1")
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, e)
	sql, e := db.DB()
	require.NoError(t, e)
	sql.SetMaxOpenConns(1)
	old := config.DB
	config.DB = db
	t.Cleanup(func() { config.DB = old; sql.Close() })
	require.NoError(t, db.AutoMigrate(&models.Followup{}, &models.FollowupEvent{}, &models.FollowupRule{}, &models.Reconciliation{}, &models.ReconciliationMonth{}, &models.PendingStocktake{}, &models.MonthlyReport{}, &models.MonthlyReportView{}, &models.AdminUser{}, &models.Account{}, &models.Product{}, &models.Category{}, &models.Employee{}, &models.EmployeeOffboarding{}, &models.DailyAttendance{}, &models.MonthlyAttendance{}, &models.Order{}, &models.OrderItem{}, &models.FinancialLog{}, &models.InventoryLog{}, &models.StocktakeBatch{}, &models.StocktakeBatchItem{}, &models.StocktakeRecord{}))
	require.NoError(t, middlewares.ConfigureJWTSecret("isolated-monthly-test-signing-key-long-enough"))
	router := SetupRouter()
	request := func(user, method, suffix, body string, code int) []byte {
		token, e := middlewares.GenerateToken(user)
		require.NoError(t, e)
		req := httptest.NewRequest(method, "/api/monthly-reports"+suffix, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, code, w.Code, string(w.Body.Bytes()[:min(180, w.Body.Len())]))
		return w.Body.Bytes()
	}
	at := time.Date(2025, 12, 15, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	seed := func(v any) { require.NoError(t, db.Create(v).Error) }
	seed(&models.AdminUser{Username: "owner"})
	seed(&models.Account{ID: 1, Name: "门店现金"})
	seed(&models.Account{ID: 7, Name: "经营开销"})
	seed(&models.Product{ID: 1, Name: "风管机", StoreStock: 5, CloudStock: 2, SampleStock: 1, CreatedAt: at})
	seed(&models.InventoryLog{ProductID: 1, WarehouseType: 2, ChangeQty: 2, CreatedAt: at.AddDate(0, 1, 0)})
	employee := uint(1)
	seed(&models.Employee{ID: employee, Name: "演示员工", EmpNo: "EMP-1", BaseSalary: 2000, CreatedAt: at})
	seed(&models.MonthlyAttendance{EmployeeID: employee, Month: "2025-12", LeaveDays: 0})
	seed(&models.StocktakeBatch{ID: 1, BatchNo: "TEST-1", Status: "completed", OperatorID: &employee, CreatedAt: at})
	seed(&models.StocktakeBatchItem{BatchID: 1, ProductID: 1, Status: "approved", CreatedAt: at})
	seed(&models.Order{ID: 1, EmployeeID: &employee, OrderNo: "A", TotalAmount: 1200, DiscountAmount: 100, SubsidyAmount: 100, SubsidyPendingAmount: 100, SubsidyReceivedAmt: 20, ActualPayAmount: 1000, DepositAmount: 500, PaymentStatus: 1, DeliveryFee: 10, OrderStatus: 1, CreatedAt: at})
	seed(&models.Order{ID: 2, OrderNo: "B", OrderStatus: 2, TotalAmount: 5000, CreatedAt: at})
	seed(&models.OrderItem{OrderID: 1, ProductID: 1, UnitCost: 300, UnitPrice: 600, Quantity: 2, CreatedAt: at})
	seed(&models.FinancialLog{AccountID: 1, Category: "预付定金", FlowType: 1, Amount: 500, RelatedNo: "A", CreatedAt: at})
	seed(&models.FinancialLog{AccountID: 1, Category: "销售货款", FlowType: 1, Amount: 5000, RelatedNo: "B", CreatedAt: at})
	seed(&models.FinancialLog{AccountID: 1, Category: "订单取消退款", FlowType: 2, Amount: 5000, RelatedNo: "B", CreatedAt: at})
	seed(&models.FinancialLog{AccountID: 1, Category: "划转", FlowType: 3, Amount: 700, CreatedAt: at})
	seed(&models.FinancialLog{AccountID: 7, Category: "电费", FlowType: 2, Amount: 50, CreatedAt: at})
	seed(&models.FinancialLog{AccountID: 7, Category: "工资", FlowType: 2, Amount: 100, RelatedNo: "PAY-2025-12-10", CreatedAt: at.AddDate(0, 1, 0)})
	const gen = `{"action":"generate","month":"2025-12"}`
	const confirm = `{"action":"confirm","version":1,"month":"2025-12","reconciled":true}`
	request("emp_42", "GET", "", "", 403)
	request("unknown", "GET", "", "", 403)
	request("emp_42", "POST", "", gen, 403)
	request("owner", "POST", "", gen, 200)
	request("owner", "POST", "", gen, 200)
	list := func() []models.MonthlyReport {
		var data struct {
			Data struct{ Rows []models.MonthlyReport }
		}
		require.NoError(t, json.Unmarshal(request("owner", "GET", "", "", 200), &data))
		return data.Data.Rows
	}
	require.Len(t, list(), 1)
	request("owner", "POST", "", confirm, 400)
	id := fmt.Sprintf("/%d", list()[0].ID)
	request("emp_42", "GET", id, "", 403)
	original := request("owner", "GET", id, "", 200)
	f, e := excelize.OpenReader(bytes.NewReader(original))
	require.NoError(t, e)
	defer f.Close()
	for cell, want := range map[string]string{"A6": "1100", "D6": "500", "G6": "300", "J6": "580"} {
		v, e := f.GetCellValue("经营报告", cell, excelize.Options{RawCellValue: true})
		require.NoError(t, e)
		require.Equal(t, want, v)
	}
	stock, e := f.GetCellValue("月末库存", "E3")
	require.NoError(t, e)
	require.Equal(t, "5", stock)
	for cell, want := range map[string]string{"B3": "1", "E3": "1", "F3": "1", "G3": "2000"} {
		value, e := f.GetCellValue("员工表现", cell)
		require.NoError(t, e)
		require.Equal(t, want, value)
	}
	request("owner", "POST", "", `{"month":"2025-12","action":"refresh","version":1}`, 200)
	require.Len(t, list(), 1)
	linked, _, e := f.GetCellHyperLink("经营报告", "A27")
	require.NoError(t, e)
	require.True(t, linked)
	seed(&models.FinancialLog{AccountID: 7, Category: "运费", FlowType: 2, Amount: 10, CreatedAt: at})
	request("owner", "POST", "", confirm, 200)
	rows := list()
	require.Len(t, rows, 2)
	require.False(t, rows[0].Confirmed)
	request("owner", "GET", fmt.Sprintf("/%d", rows[0].ID), "", 200)
	request("owner", "POST", "", strings.Replace(confirm, "1,", "2,", 1), 200)
	rows = list()
	require.Len(t, rows, 3)
	require.True(t, rows[0].Confirmed)
	require.Equal(t, original, request("owner", "GET", id, "", 200))
	request("owner", "POST", "", `{"month":"2024-02","action":"generate"}`, 200)
	require.Len(t, list(), 4)
	require.NoError(t, db.Exec("ALTER TABLE inventory_logs RENAME TO hidden_inventory_logs").Error)
	request("owner", "POST", "", `{"month":"2025-11","action":"generate"}`, 400)
	require.Equal(t, "failed", list()[3].State)
	require.NoError(t, db.Exec("ALTER TABLE hidden_inventory_logs RENAME TO inventory_logs").Error)
	request("owner", "POST", "", `{"month":"2025-11","action":"retry","version":1}`, 200)
	require.Equal(t, "ready", list()[3].State)
	seed(&models.Order{ID: 3, OrderNo: "ZERO", TotalAmount: 1200, OrderStatus: 1, CreatedAt: at.AddDate(0, -2, 0)})
	seed(&models.OrderItem{OrderID: 3, ProductID: 1, UnitCost: 0, UnitPrice: 1200, Quantity: 1, CreatedAt: at.AddDate(0, -2, 0)})
	request("owner", "POST", "", `{"month":"2025-10","action":"generate"}`, 200)
	request("owner", "GET", fmt.Sprintf("/%d", list()[4].ID), "", 200)
	request("owner", "POST", "", strings.Replace(confirm, "2025-12", "2025-10", 1), 400)
	require.Len(t, list(), 6)
	t.Setenv("ERP_MONTHLY_ENABLED", "0")
	request("owner", "GET", id, "", 403)
	// Reset only the isolated memory database created above.
	require.NoError(t, db.AutoMigrate(&models.EmployeeOffboardingAlert{}, &models.EmployeeHandoverTask{}, &models.AIProviderConfig{}, &models.AIImport{}, &models.AIAgentAttachment{}, &models.AIAgentMessage{}, &models.AIAgentAction{}, &models.AIAgentSession{}, &models.TransferRecord{}, &models.InboundRecord{}, &models.Expense{}, &models.SubsidyReceipt{}, &models.SubsidySettlement{}))
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/reset", strings.NewReader(`{"confirm":"RESET"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	controllers.ResetSystem(c)
	require.Equal(t, 200, w.Code, w.Body.String())
	for _, model := range []any{&models.MonthlyReportView{}, &models.MonthlyReport{}} {
		var count int64
		require.NoError(t, db.Model(model).Count(&count).Error)
		require.Zero(t, count)
	}
}
