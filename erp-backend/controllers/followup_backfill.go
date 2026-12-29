package controllers

import (
	"errors"
	"fmt"

	"erp-backend/middlewares"
	"erp-backend/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const assignmentEvent = "轮流分配"

// Lock the eligible roster before reading the last assignment so concurrent
// sales cannot both consume the same turn. Manual handovers don't advance it.
func assignFollowupOwner(tx *gorm.DB, file *models.Followup, actor string) error {
	var staff []models.Employee
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "emp_no").
		Where("employment_status=? AND is_outsourced=? AND emp_no<>?", models.EmployeeStatusActive, false, models.BossEmployeeNo).
		Order("emp_no, id").Find(&staff).Error
	if err != nil {
		return fmt.Errorf("read follow-up roster: %w", err)
	}
	for _, person := range staff {
		if person.ID == file.OwnerID {
			return nil
		}
	}
	file.OwnerID = 0
	if len(staff) == 0 {
		return nil
	}
	var last models.FollowupEvent
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("kind=?", assignmentEvent).Order("id DESC").Take(&last).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("read last follow-up assignment: %w", err)
	}
	next := 0
	for i, person := range staff {
		if person.ID == last.OwnerID {
			next = (i + 1) % len(staff)
			break
		}
	}
	file.OwnerID = staff[next].ID
	return tx.Create(&models.FollowupEvent{
		FollowupID: file.ID, Kind: assignmentEvent, Actor: actor, OwnerID: file.OwnerID, Due: file.Due,
	}).Error
}

// BackfillFollowups is safe to repeat. Existing source events, including those
// on closed files, prevent a restart from reopening a completed follow-up.
func BackfillFollowups(db *gorm.DB) error {
	release := middlewares.LockOperationHistory()
	defer release()
	const actor = "系统历史补建"
	return db.Transaction(func(tx *gorm.DB) error {
		var orders []models.Order
		eligible := renovationItems(tx).Select("i.order_id")
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_status=1 AND id IN (?)", eligible).
			Where("NOT EXISTS (SELECT 1 FROM followup_events e WHERE e.source_order_id=orders.id)").
			Order("id").Find(&orders).Error
		if err != nil {
			return fmt.Errorf("find historical orders: %w", err)
		}
		for _, order := range orders {
			if err := addFollowupSource(tx, order, actor, true); err != nil {
				return fmt.Errorf("backfill order %d: %w", order.ID, err)
			}
		}
		var unassigned []models.Followup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("owner_id=0 AND due<>'' AND stage NOT IN ?", []string{"完成", "不再需要", "待核实"}).
			Order("id").Find(&unassigned).Error; err != nil {
			return fmt.Errorf("find unassigned follow-ups: %w", err)
		}
		reassigned := 0
		for _, file := range unassigned {
			if err := assignFollowupOwner(tx, &file, actor); err != nil {
				return err
			}
			if file.OwnerID == 0 {
				continue
			}
			file.Revision++
			if err := tx.Save(&file).Error; err != nil {
				return err
			}
			reassigned++
		}
		if len(orders) == 0 && reassigned == 0 {
			return nil
		}
		return tx.Create(&models.OperationHistory{
			Username: actor, Title: "历史装修客户建档与分配", Method: "SYSTEM", Changes: "[]",
			Path: fmt.Sprintf("补建订单来源 %d 笔，补分配已有档案 %d 份", len(orders), reassigned),
		}).Error
	})
}
