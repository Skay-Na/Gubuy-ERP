package controllers

import (
	"errors"
	"testing"
	"time"

	"erp-backend/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestHistoricalFollowups(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, err)
	sql, err := db.DB()
	require.NoError(t, err)
	sql.SetMaxOpenConns(1)
	t.Cleanup(func() { sql.Close() })
	require.NoError(t, db.AutoMigrate(&models.Employee{}, &models.Product{}, &models.Category{}, &models.Order{}, &models.OrderItem{}, &models.Followup{}, &models.FollowupRule{}, &models.FollowupEvent{}, &models.OperationHistory{}))
	seed := func(row any) { require.NoError(t, db.Create(row).Error) }
	for _, employee := range []models.Employee{
		{ID: 1, EmpNo: "005", Name: "B", EmploymentStatus: "active"},
		{ID: 2, EmpNo: "001", Name: "A", EmploymentStatus: "active"},
		{ID: 3, EmpNo: "003", Name: "离职", EmploymentStatus: "departed"},
		{ID: 4, EmpNo: models.BossEmployeeNo, Name: "老板", EmploymentStatus: "active"},
		{ID: 5, EmpNo: "004", Name: "外包", EmploymentStatus: "active", IsOutsourced: true},
	} {
		seed(&employee)
	}
	parent := uint(1)
	seed(&models.Category{ID: parent, Name: "风管机"})
	seed(&models.Category{ID: 2, Name: "子分类", ParentID: &parent})
	seed(&models.Product{ID: 1, Name: "测试", CategoryID: 2})
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, reportZone)
	order := func(no, phone string, owner *uint, status int, gift bool) models.Order {
		o := models.Order{OrderNo: no, OrderStatus: status, EmployeeID: owner, CustomerName: "测试", CustomerPhone: phone, CreatedAt: at}
		seed(&o)
		seed(&models.OrderItem{OrderID: o.ID, ProductID: 1, IsGift: gift})
		return o
	}
	active, former := uint(1), uint(3)
	first := order("A", "100", nil, 1, false)
	order("B", "101", &active, 1, false)
	order("C", "102", &former, 1, false)
	order("D", "1-00", nil, 1, false)
	order("E", "103", nil, 2, false)
	order("F", "104", nil, 1, true)
	order("G", "", nil, 1, false)
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("fail-audit", func(tx *gorm.DB) {
		if tx.Statement.Table == "operation_histories" {
			tx.AddError(errors.New("audit failure"))
		}
	}))
	require.Error(t, BackfillFollowups(db))
	var count int64
	require.NoError(t, db.Model(&models.Followup{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Callback().Create().Remove("fail-audit"))
	require.NoError(t, BackfillFollowups(db))
	var files []models.Followup
	require.NoError(t, db.Order("id").Find(&files).Error)
	require.Len(t, files, 4)
	require.Equal(t, []uint{2, 1, 1, 2}, []uint{files[0].OwnerID, files[1].OwnerID, files[2].OwnerID, files[3].OwnerID})
	require.Equal(t, "2026-01-21", files[0].Due)
	require.Equal(t, "2026-01-31", files[0].SecondDue)
	require.NoError(t, db.Model(&models.FollowupEvent{}).Where("kind=?", "联系").Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Model(&models.Followup{}).Where("id=?", files[0].ID).Updates(map[string]any{"stage": "完成", "due": ""}).Error)
	require.NoError(t, BackfillFollowups(db))
	require.NoError(t, db.Model(&models.OperationHistory{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.First(&files[0], files[0].ID).Error)
	require.Equal(t, "完成", files[0].Stage)
	next := order("H", "105", nil, 1, false)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return registerFollowup(tx, next, "owner") }))
	var added models.Followup
	require.NoError(t, db.Where("customer_key=?", followupKey(next)).First(&added).Error)
	require.Equal(t, active, added.OwnerID)
	require.NoError(t, db.Model(&next).Update("order_status", 2).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return cancelFollowup(tx, next, "owner") }))
	require.NoError(t, db.First(&added, added.ID).Error)
	require.Equal(t, "待核实", added.Stage)
	require.Empty(t, added.Due)
	require.NoError(t, db.First(&first, first.ID).Error)
	require.Nil(t, first.EmployeeID)
}
