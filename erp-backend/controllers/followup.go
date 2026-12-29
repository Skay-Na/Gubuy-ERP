package controllers

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"erp-backend/config"
	"erp-backend/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func followupKey(order models.Order) string {
	name := strings.TrimSpace(order.CustomerName)
	phone := strings.NewReplacer(" ", "", "-", "", "（", "", "）", "", "(", "", ")", "").Replace(order.CustomerPhone)
	if name == "" || phone == "" {
		return fmt.Sprintf("order:%d", order.ID)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(name+"\x00"+phone)))
}

func followupRule(db *gorm.DB) (models.FollowupRule, error) {
	rule := models.FollowupRule{ID: 1, FirstDays: 20, SecondDays: 30}
	err := db.First(&rule, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return rule, nil
	}
	return rule, err
}

// @Summary 跟进提醒周期
// @ID SetFollowupRule
// @Security ApiKeyAuth
// @Param body body models.FollowupRule true "提醒周期"
// @Success 200 {object} APIResponse
// @Router /api/followup-rule [put]
func SetFollowupRule(c *gin.Context) {
	var rule models.FollowupRule
	if c.ShouldBindJSON(&rule) != nil || rule.FirstDays < 1 || rule.SecondDays <= rule.FirstDays || rule.SecondDays > 365 {
		c.JSON(400, gin.H{"code": 400, "msg": "请设置递增的提醒天数，最长365天"})
		return
	}
	rule.ID = 1
	rule.UpdatedBy = c.GetString("username")
	if err := config.DB.Save(&rule).Error; err != nil {
		c.JSON(500, gin.H{"code": 500, "msg": "保存提醒设置失败"})
		return
	}
	c.JSON(200, gin.H{"code": 200, "data": rule})
}

func followupClosed(stage string) bool {
	return stage == "完成" || stage == "不再需要" || stage == "待核实"
}

func renovationItems(tx *gorm.DB) *gorm.DB {
	return tx.Table("order_items AS i").Joins("JOIN products p ON p.id=i.product_id").
		Joins("JOIN categories c ON c.id=p.category_id").Joins("LEFT JOIN categories parent ON parent.id=c.parent_id").
		Where("i.is_gift=? AND (c.name IN ? OR parent.name IN ?)", false, renovationCategories, renovationCategories)
}

func registerFollowup(tx *gorm.DB, order models.Order, actor string) error {
	var count int64
	err := renovationItems(tx).Where("i.order_id=?", order.ID).Count(&count).Error
	if err != nil || count == 0 {
		return err
	}
	return addFollowupSource(tx, order, actor, false)
}

func addFollowupSource(tx *gorm.DB, order models.Order, actor string, historical bool) error {
	rule, err := followupRule(tx)
	if err != nil {
		return err
	}
	file := models.Followup{CustomerKey: followupKey(order), CustomerName: order.CustomerName, Phone: order.CustomerPhone, Stage: "待定",
		Due:       order.CreatedAt.In(reportZone).AddDate(0, 0, rule.FirstDays).Format(time.DateOnly),
		SecondDue: order.CreatedAt.In(reportZone).AddDate(0, 0, rule.SecondDays).Format(time.DateOnly)}
	if order.RegisteredByID != nil {
		file.OwnerID = *order.RegisteredByID
	} else if order.EmployeeID != nil {
		file.OwnerID = *order.EmployeeID
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&file).Error; err != nil {
		return err
	}
	var current models.Followup
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("customer_key = ?", file.CustomerKey).First(&current).Error; err != nil {
		return err
	}
	if !historical && followupClosed(current.Stage) {
		current.Stage, current.Due, current.SecondDue, current.OwnerID = file.Stage, file.Due, file.SecondDue, file.OwnerID
	}
	if current.Due != "" {
		if err := assignFollowupOwner(tx, &current, actor); err != nil {
			return err
		}
	}
	current.Revision++
	if err := tx.Save(&current).Error; err != nil {
		return err
	}
	kind := "成交"
	if historical {
		kind = "历史成交"
	}
	return tx.Create(&models.FollowupEvent{FollowupID: current.ID, Kind: kind, Actor: actor, OwnerID: current.OwnerID, SourceOrderID: &order.ID, OrderNo: order.OrderNo, Due: current.Due}).Error
}

var renovationCategories = []string{"中央空调", "风管机", "壁挂炉"}

func cancelFollowup(tx *gorm.DB, order models.Order, actor string) error {
	var events []models.FollowupEvent
	if err := tx.Where("source_order_id = ? OR linked_order_id = ?", order.ID, order.ID).Find(&events).Error; err != nil {
		return err
	}
	for _, source := range events {
		var file models.Followup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&file, source.FollowupID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Table("followup_events e").Joins("JOIN orders o ON e.source_order_id=o.id").Where("e.followup_id=? AND o.order_status=1 AND o.deleted_at IS NULL", file.ID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 || source.LinkedOrderID != nil {
			file.Stage = "待核实"
			file.Due = ""
		}
		file.Revision++
		if err := tx.Save(&file).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.FollowupEvent{FollowupID: file.ID, Kind: "订单取消", Actor: actor, OwnerID: file.OwnerID, OrderNo: order.OrderNo, Stage: file.Stage}).Error; err != nil {
			return err
		}
	}
	return nil
}

func handoverFollowups(tx *gorm.DB, owner uint, successor *uint, actor string) error {
	var files []models.Followup
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND stage NOT IN ?", owner, []string{"完成", "不再需要"}).Find(&files).Error; err != nil {
		return err
	}
	for _, file := range files {
		if successor == nil {
			return errInvalidFollowup
		}
		file.OwnerID = *successor
		file.Revision++
		if err := tx.Save(&file).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.FollowupEvent{FollowupID: file.ID, Kind: "离职交接", Actor: actor, OwnerID: *successor, Note: fmt.Sprintf("原负责人编号 %d", owner)}).Error; err != nil {
			return err
		}
	}
	return nil
}

// @Summary 装修客户跟进
// @ID ListFollowups
// @Security ApiKeyAuth
// @Success 200 {object} APIResponse
// @Router /api/followups [get]
func ListFollowups(c *gin.Context) {
	staff, employee, err := currentEmployeeScope(c)
	if err != nil {
		c.JSON(403, gin.H{"code": 403, "msg": "身份无效"})
		return
	}
	query := config.DB.Preload("Events", func(db *gorm.DB) *gorm.DB { return db.Order("id asc") }).Order("due asc,id desc")
	if employee {
		query = query.Where("owner_id=?", staff.ID)
	}
	var files []models.Followup
	if err := query.Find(&files).Error; err != nil {
		c.JSON(500, gin.H{"code": 500, "msg": "跟进档案加载失败"})
		return
	}
	today := time.Now().In(reportZone).Format(time.DateOnly)
	for i := range files {
		if files[i].Due != "" && files[i].SecondDue != "" && files[i].SecondDue <= today && files[i].Due > files[i].SecondDue {
			files[i].Due = files[i].SecondDue
		}
	}
	data := gin.H{"files": files, "today": today}
	if !employee {
		rule, err := followupRule(config.DB)
		if err != nil {
			c.JSON(500, gin.H{"code": 500, "msg": "读取提醒设置失败"})
			return
		}
		data["rule"] = rule
		var team []models.Employee
		if err := config.DB.Select("id", "name").Where("is_outsourced=? AND employment_status=? AND emp_no<>?", false, "active", "BOSS001").Find(&team).Error; err != nil {
			c.JSON(500, gin.H{"code": 500, "msg": "读取负责人失败"})
			return
		}
		data["team"] = team
	}
	c.JSON(200, gin.H{"code": 200, "data": data})
}

type followupInput struct {
	Revision      uint   `json:"revision" binding:"required"`
	OwnerID       uint   `json:"owner_id"`
	Method        string `json:"method" binding:"max=10"`
	Progress      string `json:"progress" binding:"max=200"`
	Need          string `json:"need" binding:"max=200"`
	Note          string `json:"note" binding:"max=2000"`
	Stage         string `json:"stage" binding:"max=20"`
	Plan          string `json:"plan" binding:"max=1000"`
	Due           string `json:"due" binding:"max=10"`
	LinkedOrderID *uint  `json:"linked_order_id"`
}

var errInvalidFollowup = errors.New("请检查跟进内容、日期和关联订单")
var errStaleFollowup = errors.New("档案已更新，请重新加载")

// @Summary 保存跟进或交接
// @ID UpdateFollowup
// @Security ApiKeyAuth
// @Param id path int true "档案ID"
// @Param body body followupInput true "跟进与版本"
// @Success 200 {object} APIResponse
// @Router /api/followups/{id} [post]
func UpdateFollowup(c *gin.Context) {
	var input followupInput
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(400, gin.H{"code": 400, "msg": "跟进参数错误"})
		return
	}
	staff, employee, err := currentEmployeeScope(c)
	if err != nil {
		c.JSON(403, gin.H{"code": 403, "msg": "身份无效"})
		return
	}
	err = config.DB.Transaction(func(tx *gorm.DB) error {
		var file models.Followup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=?", c.Param("id")).First(&file).Error; err != nil {
			return err
		}
		if employee && (file.OwnerID != staff.ID || input.OwnerID != 0) {
			return gorm.ErrRecordNotFound
		}
		if file.Revision != input.Revision {
			return errStaleFollowup
		}
		event := models.FollowupEvent{FollowupID: file.ID, Actor: c.GetString("username"), OwnerID: file.OwnerID}
		if input.OwnerID != 0 {
			var target models.Employee
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("is_outsourced=? AND emp_no<>? AND employment_status=?", false, "BOSS001", "active").First(&target, input.OwnerID).Error; err != nil {
				return errInvalidFollowup
			}
			if target.ID == file.OwnerID {
				return errInvalidFollowup
			}
			event.Kind = "交接"
			event.Note = fmt.Sprintf("原负责人编号 %d", file.OwnerID)
			file.OwnerID = target.ID
			event.OwnerID = target.ID
		} else {
			if err := recordContact(tx, &file, &event, input); err != nil {
				return err
			}
		}
		file.Revision++
		if err := tx.Save(&file).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(403, gin.H{"code": 403, "msg": "无权操作该档案"})
		return
	}
	if errors.Is(err, errStaleFollowup) || errors.Is(err, errInvalidFollowup) {
		c.JSON(409, gin.H{"code": 409, "msg": err.Error()})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "msg": "保存跟进失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "已保存"})
}

func recordContact(tx *gorm.DB, file *models.Followup, event *models.FollowupEvent, input followupInput) error {
	if followupClosed(file.Stage) || strings.TrimSpace(input.Note) == "" || strings.TrimSpace(input.Progress) == "" || strings.TrimSpace(input.Need) == "" {
		return errInvalidFollowup
	}
	switch input.Method {
	case "电话", "微信", "到店":
	default:
		return errInvalidFollowup
	}
	switch input.Stage {
	case "待定", "继续跟进", "部分转化", "完成", "不再需要":
	default:
		return errInvalidFollowup
	}
	if input.Stage == "部分转化" && input.LinkedOrderID == nil {
		return errInvalidFollowup
	}
	if followupClosed(input.Stage) {
		input.Due = ""
	} else {
		due, err := time.Parse(time.DateOnly, input.Due)
		if err != nil || due.Format(time.DateOnly) <= time.Now().In(reportZone).Format(time.DateOnly) {
			return errInvalidFollowup
		}
	}
	if input.LinkedOrderID != nil {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_status=1").First(&order, *input.LinkedOrderID).Error; err != nil {
			return errInvalidFollowup
		}
		if followupKey(order) != file.CustomerKey {
			return errInvalidFollowup
		}
		var first models.FollowupEvent
		if err := tx.Where("followup_id=? AND source_order_id IS NOT NULL", file.ID).Order("id").First(&first).Error; err != nil {
			return err
		}
		if order.ID <= *first.SourceOrderID {
			return errInvalidFollowup
		}
		var count int64
		if err := tx.Model(&models.FollowupEvent{}).Where("source_order_id=?", order.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errInvalidFollowup
		}
		event.LinkedOrderID = input.LinkedOrderID
		event.OrderNo = order.OrderNo
	}
	event.Kind = "联系"
	event.Method, event.Progress, event.Need, event.Note = input.Method, input.Progress, input.Need, input.Note
	event.Stage, event.Plan, event.Due = input.Stage, input.Plan, input.Due
	if file.SecondDue <= time.Now().In(reportZone).Format(time.DateOnly) || followupClosed(input.Stage) {
		file.SecondDue = ""
	}
	file.Stage, file.Due = input.Stage, input.Due
	return nil
}
