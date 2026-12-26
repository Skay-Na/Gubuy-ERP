package controllers

import (
	"erp-backend/models"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestMonthBoundaries(t *testing.T) {
	for _, tc := range []struct{ instant, clock, want string }{
		{"2026-12-31T23:59:59Z", "08:00", ""},
		{"2027-01-01T00:00:00Z", "08:00", "2026-12"},
		{"2026-12-31T16:00:00Z", "00:00", "2026-12"},
		{"2028-03-03T00:00:00Z", "22:15", "2028-02"},
	} {
		instant, err := time.Parse(time.RFC3339, tc.instant)
		require.NoError(t, err)
		m, err := reportTarget(instant, tc.clock)
		require.NoError(t, err)
		if tc.want == "" {
			require.True(t, m.IsZero())
		} else {
			require.Equal(t, tc.want, m.Format("2006-01"))
		}
	}
	_, err := reportTarget(time.Now(), "25:30")
	require.Error(t, err)
}
func TestMonthlyTickArchive(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, err)
	sql, err := db.DB()
	require.NoError(t, err)
	sql.SetMaxOpenConns(1)
	defer sql.Close()
	require.NoError(t, db.AutoMigrate(&models.FollowupEvent{}, &models.MonthlyReport{}, &models.MonthlyReportView{}, &models.Account{}, &models.Employee{}, &models.EmployeeOffboarding{}, &models.DailyAttendance{}, &models.MonthlyAttendance{}, &models.Product{}, &models.Order{}, &models.OrderItem{}, &models.StocktakeBatch{}, &models.StocktakeBatchItem{}, &models.StocktakeRecord{}, &models.FinancialLog{}, &models.InventoryLog{}))
	t.Setenv("ERP_MONTHLY_TIME", "08:00")
	at := time.Date(2027, 1, 1, 8, 0, 0, 0, reportZone)
	require.NoError(t, monthTick(db, at.Add(-time.Second)))
	var count int64
	require.NoError(t, db.Model(&models.MonthlyReport{}).Count(&count).Error)
	require.Zero(t, count)
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- monthTick(db, at) }()
	}
	require.NoError(t, <-done)
	require.NoError(t, <-done)
	require.NoError(t, db.Model(&models.MonthlyReport{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	for range 3 {
		require.NoError(t, monthTick(db, at.AddDate(0, 2, 0)))
	}
	var months []string
	require.NoError(t, db.Model(&models.MonthlyReport{}).Where("state='ready'").Order("month").Pluck("month", &months).Error)
	require.Equal(t, []string{"2026-12", "2027-01", "2027-02"}, months)
}
