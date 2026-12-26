package controllers

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"erp-backend/middlewares"
	"erp-backend/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const monthEndPrefix = "MONTH-END-"

func isMonthEnd(batch models.StocktakeBatch) bool {
	return strings.HasPrefix(batch.BatchNo, monthEndPrefix)
}

func StartMonthEndStocktake(db *gorm.DB) {
	assignee := strings.TrimSpace(os.Getenv("ERP_STOCKTAKE_EMP_NO"))
	if assignee == "" {
		return
	}
	go func() {
		for {
			if err := monthEndStocktake(db, time.Now(), assignee); err != nil {
				log.Printf("月末盘点生成失败：%v", err)
			}
			time.Sleep(time.Minute)
		}
	}()
}

// One task per physical warehouse. The unique batch number protects retries and restarts.
func monthEndStocktake(db *gorm.DB, now time.Time, assignee string) error {
	now = now.In(reportZone)
	if now.AddDate(0, 0, 1).Month() == now.Month() {
		return nil
	}
	release := middlewares.LockOperationHistory()
	defer release()
	prefix := monthEndPrefix + now.Format("2006-01") + "-"
	return db.Transaction(func(tx *gorm.DB) error {
		var employees []models.Employee
		seen := map[string]bool{}
		for _, no := range strings.Split(assignee, ",") {
			no = strings.TrimSpace(no)
			if no == "" || seen[no] || len(employees) >= 2 {
				return errors.New("月末盘点负责人配置错误")
			}
			seen[no] = true
			var employee models.Employee
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("emp_no = ? AND is_outsourced = ? AND employment_status = ?", no, false, "active").First(&employee).Error; err != nil {
				return err
			}
			if !employee.CanUseEmployeeAccess(now) || employee.EmpNo == "BOSS001" || employee.PinCode == "" {
				return errors.New("月末盘点负责人不可用")
			}
			employees = append(employees, employee)
		}
		employee := employees[0]
		var count int64
		if err := tx.Model(&models.StocktakeBatch{}).Where("batch_no IN ?", []string{prefix + "2", prefix + "3"}).Count(&count).Error; err != nil {
			return err
		}
		if count == 2 {
			return nil
		}
		if count != 0 {
			return errors.New("月末盘库单不完整，请核查")
		}
		if err := tx.Model(&models.StocktakeBatch{}).Where("status = ?", "in_progress").Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("仍有未完成的盘点")
		}
		var products []models.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Find(&products).Error; err != nil {
			return err
		}
		if len(products) == 0 {
			return errors.New("暂无盘点商品")
		}
		for _, warehouse := range []int{2, 3} {
			batch := models.StocktakeBatch{BatchNo: fmt.Sprintf("%s%d", prefix, warehouse), WarehouseType: warehouse,
				ScopeLabel: now.Format("2006-01") + " 月末盲盘 · 全部商品", OperatorID: &employee.ID, OperatorName: employee.Name,
				StocktakeType: 1, Status: "in_progress"}
			if len(employees) == 2 {
				batch.CoOperatorID = &employees[1].ID
				batch.OperatorName += "、" + employees[1].Name
			}
			if err := tx.Create(&batch).Error; err != nil {
				return err
			}
			items := make([]models.StocktakeBatchItem, 0, len(products))
			for _, p := range products {
				item := models.StocktakeBatchItem{BatchID: batch.ID, ProductID: p.ID, ProductName: p.Name, ExpectedStock: p.StoreStock, Status: "uncounted"}
				if p.Remark != nil {
					item.ProductRemark = *p.Remark
				}
				if warehouse == 3 {
					item.ExpectedStock = p.CloudStock
				}
				if err := captureCountSnapshot(tx, &item, warehouse); err != nil {
					return err
				}
				items = append(items, item)
			}
			if err := tx.CreateInBatches(&items, 200).Error; err != nil {
				return err
			}
		}
		return tx.Create(&models.OperationHistory{Username: "系统定时任务", Title: "生成月末盘点任务", Method: "SYSTEM", Changes: "[]", Path: prefix + "门店与自有云仓"}).Error
	})
}

// Each warehouse has its own ledger version. An unrelated count in the other warehouse must not invalidate it.
func captureCountSnapshot(tx *gorm.DB, item *models.StocktakeBatchItem, warehouse int) error {
	var product models.Product
	if err := tx.Select("id", "updated_at").First(&product, item.ProductID).Error; err != nil {
		return err
	}
	item.SnapshotAt = &product.UpdatedAt
	return tx.Model(&models.InventoryLog{}).Where("product_id = ? AND warehouse_type = ?", item.ProductID, warehouse).Select("COALESCE(MAX(id),0)").Scan(&item.SnapshotLogID).Error
}

func countSnapshotChanged(tx *gorm.DB, item models.StocktakeBatchItem, warehouse int) (bool, error) {
	if item.SnapshotAt == nil {
		return false, nil
	}
	current := models.StocktakeBatchItem{ProductID: item.ProductID}
	if err := captureCountSnapshot(tx, &current, warehouse); err != nil {
		return false, err
	}
	return current.SnapshotLogID != item.SnapshotLogID, nil
}

func queueCountReview(tx *gorm.DB, batch models.StocktakeBatch, item *models.StocktakeBatchItem) error {
	pending := models.PendingStocktake{StocktakeBatchItemID: &item.ID, ProductID: item.ProductID,
		WarehouseType: batch.WarehouseType, ExpectedStock: item.ExpectedStock, ActualStock: *item.ActualStock,
		Difference: *item.ActualStock - item.ExpectedStock, StocktakeType: batch.StocktakeType, Remark: item.Remark,
		OperatorID: batch.OperatorID, OperatorName: batch.OperatorName, Status: "pending"}
	if item.CounterID != nil {
		pending.OperatorID = item.CounterID
		pending.OperatorName = item.CounterName
	}
	if err := tx.Create(&pending).Error; err != nil {
		return err
	}
	item.PendingStocktakeID = &pending.ID
	item.Difference = pending.Difference
	item.Status = "pending_review"
	return tx.Save(item).Error
}

func linkedCountChanged(tx *gorm.DB, pending models.PendingStocktake) (bool, error) {
	if pending.StocktakeBatchItemID == nil {
		return false, nil
	}
	var item models.StocktakeBatchItem
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&item, *pending.StocktakeBatchItemID).Error; err != nil {
		return false, err
	}
	var batch models.StocktakeBatch
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&batch, item.BatchID).Error; err != nil {
		return false, err
	}
	if batch.Status != "in_progress" || item.Status != "pending_review" || item.PendingStocktakeID == nil || *item.PendingStocktakeID != pending.ID {
		return false, errStocktakeBatchNotActive
	}
	return countSnapshotChanged(tx, item, batch.WarehouseType)
}
