package controllers

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"erp-backend/config"
	"erp-backend/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestMonthEndCountReview(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, err)
	sql, err := db.DB()
	require.NoError(t, err)
	sql.SetMaxOpenConns(1)
	original := config.DB
	config.DB = db
	t.Cleanup(func() { config.DB = original; sql.Close() })
	require.NoError(t, db.AutoMigrate(&models.OperationHistory{}, &models.Employee{}, &models.Product{}, &models.StocktakeBatch{}, &models.StocktakeBatchItem{}, &models.PendingStocktake{}, &models.InventoryLog{}, &models.HistoricalCostRepair{}, &models.StocktakeRecord{}, &models.InboundRecord{}))
	staff := models.Employee{EmpNo: "QA1", Name: "盘点员", PinCode: "test", EmploymentStatus: "active"}
	product := models.Product{Name: "盘点样品", StoreStock: 5, CloudStock: 2, SampleStock: 1, AvgCost: 80, LatestCost: 80}
	require.NoError(t, db.Create(&staff).Error)
	partner := models.Employee{EmpNo: "QA2", Name: "共同清点员", PinCode: "test", EmploymentStatus: "active"}
	require.NoError(t, db.Create(&partner).Error)
	require.NoError(t, db.Create(&models.Employee{EmpNo: "QA3", Name: "非负责人", PinCode: "test", EmploymentStatus: "active"}).Error)
	assignees := staff.EmpNo + "," + partner.EmpNo
	require.NoError(t, db.Create(&product).Error)
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, reportZone)
	require.NoError(t, monthEndStocktake(db, now.AddDate(0, 0, -1), assignees))
	require.NoError(t, monthEndStocktake(db, now, assignees))
	require.NoError(t, monthEndStocktake(db, now, assignees))
	var batches []models.StocktakeBatch
	require.NoError(t, db.Preload("Items").Order("warehouse_type").Find(&batches).Error)
	require.Len(t, batches, 2)
	batch := batches[0]
	require.Equal(t, 5, batch.Items[0].ExpectedStock)
	require.Equal(t, partner.ID, *batch.CoOperatorID)
	require.Equal(t, "盘点员、共同清点员", batch.OperatorName)
	request := func(user, body string, handler gin.HandlerFunc) int {
		resp := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(resp)
		ctx.Set("username", "emp_"+user)
		ctx.Params = gin.Params{{Key: "id", Value: "1"}}
		ctx.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		handler(ctx)
		return resp.Code
	}
	require.Equal(t, 200, request("QA1", "", GetStocktakeBatch))
	require.Equal(t, 200, request("QA2", "", GetStocktakeBatch))
	require.Equal(t, 404, request("QA3", "", GetStocktakeBatch))
	const countBody = `{"stocktake_type":1,"items":[{"id":1,"actual_stock":3}]}`
	require.Equal(t, 200, request("QA2", countBody, UpdateStocktakeBatchItems))
	require.Equal(t, 400, request("QA1", countBody, UpdateStocktakeBatchItems))
	require.Equal(t, 400, request("QA1", "", SubmitStocktakeBatch))
	require.Equal(t, 200, request("QA2", "", SubmitStocktakeBatch))
	require.Equal(t, 400, request("QA2", "", SubmitStocktakeBatch))
	encoded, err := json.Marshal(batch)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "expected_stock")
	require.NotContains(t, string(encoded), "snapshot")
	item := batch.Items[0]
	require.NoError(t, db.First(&product, product.ID).Error)
	require.Equal(t, 5, product.StoreStock)
	var pending models.PendingStocktake
	require.NoError(t, db.First(&pending).Error)
	require.Equal(t, -2, pending.Difference)
	require.Equal(t, partner.ID, *pending.OperatorID)
	require.Equal(t, partner.Name, pending.OperatorName)
	review := func(id string) int {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("username", "owner")
		ctx.Params = gin.Params{{Key: "id", Value: id}}
		ctx.Request = httptest.NewRequest("POST", "/", strings.NewReader("{}"))
		ctx.Request.Header.Set("Content-Type", "application/json")
		ApprovePendingStocktake(ctx)
		return recorder.Code
	}
	// A sale followed by a return has the same book quantity but a new ledger version.
	for _, change := range []int{-1, 1} {
		require.NoError(t, db.Create(&models.InventoryLog{ProductID: product.ID, WarehouseType: 2, LogType: "sale", ChangeQty: change}).Error)
	}
	require.Equal(t, 409, review("1"))
	require.NoError(t, db.First(&item, item.ID).Error)
	require.Equal(t, "conflict", item.Status)
	require.NoError(t, db.First(&product, product.ID).Error)
	require.Equal(t, 5, product.StoreStock)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("username", "emp_QA1")
	ctx.Params = gin.Params{{Key: "id", Value: "1"}, {Key: "item_id", Value: "1"}}
	ctx.Request = httptest.NewRequest("POST", "/", nil)
	RefreshStocktakeBatchItem(ctx)
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	require.Equal(t, 200, request("QA1", countBody, UpdateStocktakeBatchItems))
	require.Equal(t, 200, request("QA1", "", SubmitStocktakeBatch))
	require.Equal(t, 200, review("2"))
	require.Equal(t, 400, review("2"))
	require.NoError(t, db.First(&product, product.ID).Error)
	require.Equal(t, 3, product.StoreStock)
	require.Equal(t, 2, product.CloudStock)
	require.Equal(t, 1, product.SampleStock)
	var records int64
	require.NoError(t, db.Model(&models.StocktakeRecord{}).Count(&records).Error)
	require.EqualValues(t, 1, records)
	changed, err := countSnapshotChanged(db, batches[1].Items[0], 3)
	require.NoError(t, err)
	require.False(t, changed)
}
