package controllers

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"erp-backend/config"
	"erp-backend/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type reconciliationRow struct {
	Log        models.FinancialLog    `json:"log"`
	Review     *models.Reconciliation `json:"review"`
	Difference int64                  `json:"difference"`
}

type reconciliationData struct {
	Rows      []reconciliationRow `json:"rows"`
	Completed bool                `json:"completed"`
	Checked   int                 `json:"checked"`
	Digest    string              `json:"digest"`
}

func reconciliationMonth(c *gin.Context) (time.Time, bool) {
	month, err := time.ParseInLocation("2006-01", c.Query("month"), reportZone)
	if err != nil || month.After(time.Now()) {
		c.JSON(400, gin.H{"code": 400, "msg": "请选择有效月份"})
		return time.Time{}, false
	}
	return month, true
}

func readReconciliation(tx *gorm.DB, month time.Time, lock bool) (reconciliationData, error) {
	var result reconciliationData
	var logs []models.FinancialLog
	var reviews []models.Reconciliation
	key := month.Format("2006-01")
	q := tx.Where("created_at >= ? AND created_at < ?", month, month.AddDate(0, 1, 0)).Order("id")
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Find(&logs).Error; err != nil {
		return result, err
	}
	// 锁读模式下三个数据源必须同为当前读：REPEATABLE READ 下 reviews/close 若仍是
	// 快照读，会漏检事务开启后其他事务已提交的保存/封账，二次校验形同虚设
	rq := tx.Where("month=?", key)
	if lock {
		rq = rq.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := rq.Find(&reviews).Error; err != nil {
		return result, err
	}
	byID := make(map[uint]*models.Reconciliation, len(reviews))
	for i := range reviews {
		byID[reviews[i].LogID] = &reviews[i]
	}
	result.Rows = make([]reconciliationRow, 0, len(logs))
	for _, log := range logs {
		row := reconciliationRow{Log: log, Review: byID[log.ID]}
		if row.Review != nil {
			row.Difference = row.Review.Handwritten - moneyCents(log.Amount)
			if row.Review.Checked && row.Review.ERPAmount == moneyCents(log.Amount) {
				result.Checked++
			}
		}
		result.Rows = append(result.Rows, row)
	}
	raw, err := json.Marshal(result.Rows)
	if err != nil {
		return result, err
	}
	result.Digest = fmt.Sprintf("%x", sha256.Sum256(raw))
	var close models.ReconciliationMonth
	cq := tx.Where("month=?", key)
	if lock {
		// 封账行锁读：拦截并发封账/重开，且与其他路径保持 logs→reviews→close 的加锁顺序
		cq = cq.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err = cq.First(&close).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	result.Completed = close.Digest == result.Digest && result.Checked == len(logs) && len(logs) > 0
	return result, nil
}

// @Summary 月度对账
// @ID GetReconciliation
// @Security ApiKeyAuth
// @Param month query string true "月份"
// @Success 200 {object} APIResponse
// @Router /api/reconciliation [get]
func GetReconciliation(c *gin.Context) {
	month, ok := reconciliationMonth(c)
	if !ok {
		return
	}
	var result reconciliationData
	err := config.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = readReconciliation(tx, month, false)
		return err
	})
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "msg": "读取对账记录失败"})
		return
	}
	c.JSON(200, gin.H{"code": 200, "data": result})
}

type reviewRequest struct {
	Digest      string `json:"digest" binding:"required"`
	LogID       uint   `json:"log_id"`
	Handwritten *int64 `json:"handwritten"`
	Reason      string `json:"reason" binding:"max=255"`
	Progress    string `json:"progress"`
	Complete    bool   `json:"complete"`
}

var errReconciliation = errors.New("对账状态已变更或资料不完整，请刷新核对")

// @Summary 保存对账
// @ID SaveReconciliation
// @Security ApiKeyAuth
// @Param month query string true "月份"
// @Param body body reviewRequest true "核对资料"
// @Success 200 {object} APIResponse
// @Router /api/reconciliation [post]
func SaveReconciliation(c *gin.Context) {
	month, ok := reconciliationMonth(c)
	if !ok {
		return
	}
	var req reviewRequest
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(400, gin.H{"code": 400, "msg": "对账参数错误"})
		return
	}
	err := config.DB.Transaction(func(tx *gorm.DB) error {
		// 无锁读取 + digest 乐观校验：旧实现整月 FOR UPDATE 在 created_at 缺索引时
		// 会退化为全表扫描锁，拖慢前台开单；并发冲突改由提交前的锁读二次校验拦截
		data, err := readReconciliation(tx, month, false)
		if err != nil {
			return err
		}
		if data.Digest != req.Digest || data.Completed {
			return errReconciliation
		}
		// 先完成业务校验并准备好写入内容，不落库
		var review *models.Reconciliation
		if req.Complete {
			if len(data.Rows) == 0 || data.Checked != len(data.Rows) || month.AddDate(0, 1, 0).After(time.Now()) {
				return errReconciliation
			}
		} else {
			if req.Handwritten == nil || *req.Handwritten < 0 || *req.Handwritten > 9999999999 {
				return errReconciliation
			}
			for _, row := range data.Rows {
				if row.Log.ID != req.LogID {
					continue
				}
				erp := moneyCents(row.Log.Amount)
				reason := strings.TrimSpace(req.Reason)
				checked := erp == *req.Handwritten
				if checked {
					req.Progress = "已核对"
				} else {
					if reason == "" {
						return errReconciliation
					}
					switch req.Progress {
					case "待查证", "查证中":
					case "已说明":
						checked = true
					default:
						return errReconciliation
					}
				}
				r := models.Reconciliation{LogID: row.Log.ID, Month: month.Format("2006-01"), ERPAmount: erp, Handwritten: *req.Handwritten,
					Reason: reason, Progress: req.Progress, Checked: checked, Actor: c.GetString("username")}
				if row.Review != nil {
					r.ID = row.Review.ID
				}
				review = &r
				break
			}
			if review == nil {
				return errReconciliation
			}
		}
		// 提交前锁读二次校验 digest：REPEATABLE READ 下普通读只看到事务快照，
		// 只有锁读（当前读）能发现读取期间其他事务已提交的改动，并发保存同一月时
		// 后者 digest 不匹配会被拒绝；锁读范围已由 created_at 索引收窄为本月流水行
		latest, err := readReconciliation(tx, month, true)
		if err != nil {
			return err
		}
		if latest.Digest != req.Digest || latest.Completed {
			return errReconciliation
		}
		if review != nil {
			return tx.Save(review).Error
		}
		close := models.ReconciliationMonth{Month: month.Format("2006-01"), Digest: data.Digest, Actor: c.GetString("username"), CompletedAt: time.Now()}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "month"}}, DoUpdates: clause.AssignmentColumns([]string{"digest", "actor", "completed_at"})}).Create(&close).Error
	})
	if errors.Is(err, errReconciliation) {
		c.JSON(409, gin.H{"code": 409, "msg": err.Error()})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "msg": "保存对账失败"})
		return
	}
	c.JSON(200, gin.H{"code": 200, "msg": "已保存"})
}
