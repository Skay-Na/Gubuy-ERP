package controllers

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"erp-backend/config"
	"erp-backend/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var monthlyRestoreGate sync.RWMutex
var monthlyTickMu sync.Mutex

const monthLease = 15 * time.Minute

type reportRequest struct {
	Month      string `json:"month"`
	Version    int    `json:"version"`
	Action     string `json:"action"`
	Reconciled bool   `json:"reconciled"`
}

var errMonthConflict = errors.New("月报状态已变更，请刷新后重试")
var errReviewFirst = errors.New("请先下载当前预结算版并确认已经完成对账")
var errMonthMissing = errors.New("存在商品或成本缺失，请逐笔核实后更新预结算版")

func reportTime() string {
	t := strings.TrimSpace(os.Getenv("ERP_MONTHLY_TIME"))
	if t == "" {
		return "08:00"
	}
	return t
}
func reportTarget(now time.Time, clock string) (time.Time, error) {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return time.Time{}, err
	}
	now = now.In(reportZone)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, reportZone)
	if now.Before(first.Add(time.Duration(t.Hour()*60+t.Minute()) * time.Minute)) {
		return time.Time{}, nil
	}
	return first.AddDate(0, -1, 0), nil
}
func reportEnabled() bool { return os.Getenv("ERP_MONTHLY_ENABLED") == "1" }

// Leave interrupted jobs visible. Never replay a confirmation automatically.
func expireReports(db *gorm.DB, now time.Time) error {
	return db.Model(&models.MonthlyReport{}).Where("state = ? AND updated_at < ?", "running", now.Add(-monthLease)).
		Updates(map[string]any{"state": "failed", "reason": "任务中断，请重新检查并重试"}).Error
}
func runReport(db *gorm.DB, req reportRequest, actor string, now time.Time) (message string, err error) {
	monthlyRestoreGate.RLock()
	defer monthlyRestoreGate.RUnlock()
	start, e := time.ParseInLocation("2006-01", req.Month, reportZone)
	if e != nil || start.Year() < 2000 || start.AddDate(0, 1, 0).After(now) {
		return "", errors.New("只允许已结束的自然月")
	}
	// The ERP MySQL DSN uses loc=Local. Refuse to shift month boundaries silently.
	if db.Dialector.Name() == "mysql" {
		_, offset := start.In(time.Local).Zone()
		if offset != 8*3600 {
			return "", errors.New("ERP 数据库客户端时区需为北京时间")
		}
	}
	var latest models.MonthlyReport
	result := db.Omit("workbook").Where("month=?", req.Month).Order("version desc").Limit(1).Find(&latest)
	if result.Error != nil {
		return "", result.Error
	}
	confirm := req.Action == "confirm"
	if req.Action == "generate" && latest.ID != 0 {
		return "该月任务已存在", nil
	}
	if req.Version != latest.Version || (latest.Confirmed && latest.State == "ready" && req.Action != "refresh") {
		return "", errMonthConflict
	}
	switch req.Action {
	case "generate":
		if latest.ID != 0 {
			return "", errMonthConflict
		}
	case "retry":
		if latest.State != "failed" {
			return "", errMonthConflict
		}
	case "confirm", "refresh":
		if latest.State != "ready" {
			return "", errMonthConflict
		}
		if confirm {
			var n int64
			if err = db.Model(&models.MonthlyReportView{}).Where("report_id=? AND username=?", latest.ID, actor).Count(&n).Error; err != nil {
				return "", err
			}
			if n == 0 || !req.Reconciled {
				return "", errReviewFirst
			}
		}
	default:
		return "", errMonthConflict
	}
	var base models.MonthlyReport
	if latest.State == "ready" {
		base = latest
	} else if latest.Version > 1 {
		if err = db.Omit("workbook").Where("month=? AND state='ready'", req.Month).Order("version desc").First(&base).Error; err != nil {
			return "", err
		}
	}
	job := models.MonthlyReport{Month: req.Month, Version: latest.Version + 1, State: "running", Actor: actor, Attempt: 1, Scheduled: actor == "系统定时任务"}
	if req.Action == "retry" {
		// A failed confirmation is retried as a fresh preview. Never auto-sign.
		job.ID = latest.ID
		job.Version = latest.Version
		job.Attempt = latest.Attempt + 1
		result = db.Model(&models.MonthlyReport{}).Where("id=? AND state='failed' AND attempt=?", job.ID, latest.Attempt).
			Updates(map[string]any{"state": "running", "actor": actor, "attempt": job.Attempt, "reason": ""})
	} else {
		result = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&job)
	}
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected == 0 || job.ID == 0 {
		return "已有任务处理该请求", nil
	}
	current := func() *gorm.DB {
		return db.Model(&models.MonthlyReport{}).Where("id=? AND attempt=? AND state='running'", job.ID, job.Attempt)
	}
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("月报任务异常: %v", v)
		}
		if err != nil {
			reason := "生成失败，请检查服务日志后重试"
			if errors.Is(err, errMonthMissing) {
				reason = err.Error()
			}
			if e := current().Updates(map[string]any{"state": "failed", "reason": reason}).Error; e != nil {
				log.Printf("月报异常状态保存失败: %v", e)
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var data *monthData
	options := &sql.TxOptions{}
	if db.Dialector.Name() == "mysql" {
		options.Isolation = sql.LevelRepeatableRead
		options.ReadOnly = true
	}
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var readErr error
		data, readErr = readMonth(tx, start)
		return readErr
	}, options)
	if err != nil {
		return "", err
	}
	encoded, e := json.Marshal(data)
	if e != nil {
		return "", e
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(encoded))
	if base.ID != 0 && base.Digest == digest {
		if !confirm || data.Missing > 0 {
			if e = current().Delete(&models.MonthlyReport{}).Error; e != nil {
				return "", e
			}
			if confirm {
				return "", errMonthMissing
			}
			return "数据无变化，保留原版本", nil
		}
		job.Confirmed = true
	} else if confirm {
		message = "数据已变化，仅生成新版预结算，请下载重新核对"
	}
	buf, e := buildMonthlyExcel(data, job, now)
	if e != nil {
		return "", e
	}
	result = current().Updates(map[string]any{"state": "ready", "confirmed": job.Confirmed, "digest": digest, "workbook": buf})
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected != 1 {
		return "", errMonthConflict
	}
	if message == "" {
		message = "月报生成成功"
	}
	return message, nil
}

func monthTick(db *gorm.DB, now time.Time) error {
	monthlyTickMu.Lock()
	defer monthlyTickMu.Unlock()
	target, err := reportTarget(now, reportTime())
	if err != nil || target.IsZero() {
		return err
	}
	monthlyRestoreGate.RLock()
	var oldest models.MonthlyReport
	err = expireReports(db, now)
	if err == nil {
		err = db.Select("month").Where("scheduled = ? AND version = 1", true).Order("month").Limit(1).Find(&oldest).Error
	}
	monthlyRestoreGate.RUnlock()
	if err != nil {
		return err
	}
	// Only scheduled jobs establish the catch-up window. Manual exports must not trigger mass backfills.
	first := target
	if oldest.Month != "" {
		first, err = time.ParseInLocation("2006-01", oldest.Month, reportZone)
		if err != nil || first.Year() < 2000 {
			return errors.New("月报历史月份无效")
		}
	}
	var months []string
	monthlyRestoreGate.RLock()
	err = db.Model(&models.MonthlyReport{}).Distinct("month").Pluck("month", &months).Error
	monthlyRestoreGate.RUnlock()
	if err != nil {
		return err
	}
	exists := map[string]bool{}
	for _, m := range months {
		exists[m] = true
	}
	for m := first; !m.After(target); m = m.AddDate(0, 1, 0) {
		key := m.Format("2006-01")
		if !exists[key] {
			_, err = runReport(db, reportRequest{Action: "generate", Month: key}, "系统定时任务", now)
			return err
		}
	}
	return nil
}
func StartMonthlyReports(db *gorm.DB) {
	if !reportEnabled() {
		return
	}
	go func() {
		for {
			if err := monthTick(db, time.Now()); err != nil {
				log.Printf("经营月报调度失败：%v", err)
			}
			time.Sleep(time.Minute)
		}
	}()
}

// Require an existing administrator in addition to the authenticated route.
func reportAdmin(c *gin.Context) bool {
	name := c.GetString("username")
	var n int64
	if !reportEnabled() || name == "" || strings.HasPrefix(name, "emp_") || config.DB.Model(&models.AdminUser{}).Where("username=?", name).Count(&n).Error != nil || n != 1 {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": 403, "msg": "月报未启用或账号无权限"})
		return false
	}
	c.Header("Cache-Control", "private, no-store")
	return true
}
func monthError(c *gin.Context, err error) {
	log.Printf("经营月报失败：%v", err)
	msg := "月报操作失败，请刷新并检查任务状态"
	if errors.Is(err, errMonthConflict) || errors.Is(err, errReviewFirst) || errors.Is(err, errMonthMissing) {
		msg = err.Error()
	}
	c.JSON(400, gin.H{"code": 400, "msg": msg})
}

// ListMonthlyReports lists the immutable archives and job states.
// @Summary 经营月报历史与待查看状态
// @Tags Stats
// @ID list_monthly_reports
// @Security ApiKeyAuth
// @Success 200 {object} APIResponse
// @Router /api/monthly-reports [get]
func ListMonthlyReports(c *gin.Context) {
	if !reportEnabled() {
		c.JSON(200, gin.H{"code": 200, "data": gin.H{"disabled": true}})
		return
	}
	if !reportAdmin(c) {
		return
	}
	monthlyRestoreGate.RLock()
	defer monthlyRestoreGate.RUnlock()
	var rows []struct {
		models.MonthlyReport
		Unread bool `json:"unread"`
	}
	err := config.DB.Table("monthly_reports AS r").
		Select("r.id,r.month,r.version,r.state,r.confirmed,r.actor,r.reason,r.created_at,r.updated_at,CASE WHEN v.report_id IS NULL THEN 1 ELSE 0 END AS unread").
		Joins("LEFT JOIN monthly_report_views AS v ON v.report_id=r.id AND v.username=?", c.GetString("username")).Order("r.month DESC,r.version DESC").Scan(&rows).Error
	if err != nil {
		monthError(c, err)
		return
	}
	lastMonth, _ := reportTarget(time.Now(), "00:00")
	c.JSON(200, gin.H{"code": 200, "data": gin.H{"rows": rows, "time": reportTime(), "last_month": lastMonth.Format("2006-01")}})
}

// CreateMonthlyReport only changes archive state, never source accounts or stock.
// @Summary 生成、更新、重试或确认月报
// @Tags Stats
// @ID create_monthly_report
// @Security ApiKeyAuth
// @Param body body reportRequest true "月报请求"
// @Success 200 {object} APIResponse
// @Router /api/monthly-reports [post]
func CreateMonthlyReport(c *gin.Context) {
	if !reportAdmin(c) {
		return
	}
	var req reportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		monthError(c, err)
		return
	}
	msg, err := runReport(config.DB, req, c.GetString("username"), time.Now())
	if err != nil {
		monthError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 200, "msg": msg})
}

// DownloadMonthlyReport returns only an archived, successfully completed file.
// @Summary 下载指定版本经营月报
// @Tags Stats
// @ID download_monthly_report
// @Security ApiKeyAuth
// @Param id path int true "月报ID"
// @Success 200 {file} file
// @Router /api/monthly-reports/{id} [get]
func DownloadMonthlyReport(c *gin.Context) {
	if !reportAdmin(c) {
		return
	}
	monthlyRestoreGate.RLock()
	defer monthlyRestoreGate.RUnlock()
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	var row models.MonthlyReport
	if err != nil || config.DB.Where("id=? AND state='ready'", id).First(&row).Error != nil || len(row.Workbook) < 4 {
		c.JSON(404, gin.H{"code": 404, "msg": "月报文件不存在或未就绪"})
		return
	}
	if err = config.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.MonthlyReportView{ReportID: row.ID, Username: c.GetString("username")}).Error; err != nil {
		monthError(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=monthly-%s-v%d.xlsx", row.Month, row.Version))
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", row.Workbook)
}
