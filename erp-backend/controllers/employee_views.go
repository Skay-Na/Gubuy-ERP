package controllers

import (
	"errors"
	"net/http"
	"strings"

	"erp-backend/config"
	"erp-backend/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type employeeOrderLine struct {
	models.OrderItem
	UnitCost          *float64         `json:"unit_cost,omitempty"`
	Product           *employeeProduct `json:"product,omitempty"`
	StoreDeductionQty *int             `json:"store_deduction_qty,omitempty"`
	CloudDeductionQty *int             `json:"cloud_deduction_qty,omitempty"`
}

type employeeOrder struct {
	models.Order
	OrderItems []employeeOrderLine `json:"order_items"`
	Account    *models.Account     `json:"account,omitempty"`
}

func employeeOrderView(order models.Order) employeeOrder {
	lines := make([]employeeOrderLine, 0, len(order.OrderItems))
	for _, item := range order.OrderItems {
		line := employeeOrderLine{OrderItem: item}
		if item.Product != nil {
			product := employeeProductView(*item.Product, true)
			line.Product = &product
		}
		lines = append(lines, line)
	}
	return employeeOrder{Order: order, OrderItems: lines}
}

func visibleOrders(c *gin.Context, orders []models.Order) any {
	if !strings.HasPrefix(c.GetString("username"), "emp_") {
		return orders
	}
	result := make([]employeeOrder, len(orders))
	for i, order := range orders {
		result[i] = employeeOrderView(order)
	}
	return result
}

func employeeOrderReceipt(c *gin.Context, order models.Order, duplicated bool) bool {
	if !strings.HasPrefix(c.GetString("username"), "emp_") {
		return false
	}
	staff, _, err := currentEmployeeScope(c)
	if err != nil || staff == nil || !((order.EmployeeID != nil && *order.EmployeeID == staff.ID) ||
		(order.RegisteredByID != nil && *order.RegisteredByID == staff.ID)) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "msg": "无权查看该订单"})
		return true
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "order_no": order.OrderNo, "duplicated": duplicated,
		"msg": "下单成功", "data": gin.H{"order": employeeOrderView(order)}})
	return true
}

func visibleInventoryLogs(c *gin.Context, logs []models.InventoryLog) any {
	if !strings.HasPrefix(c.GetString("username"), "emp_") {
		return logs
	}
	type employeeLog struct {
		models.InventoryLog
		UnitCost *float64         `json:"unit_cost,omitempty"`
		Product  *employeeProduct `json:"product,omitempty"`
	}
	result := make([]employeeLog, len(logs))
	for i, log := range logs {
		result[i].InventoryLog = log
		if log.Product != nil {
			product := employeeProductView(*log.Product, true)
			result[i].Product = &product
		}
	}
	return result
}

// GetOrderForLedger uses the immutable order ID, including cancelled orders.
// @Summary 流水关联订单
// @ID GetOrderForLedger
// @Security ApiKeyAuth
// @Param id path int true "订单ID"
// @Param order_no query string true "订单号"
// @Success 200 {object} APIResponse
// @Router /api/bookkeeping/orders/{id} [get]
func GetOrderForLedger(c *gin.Context) {
	var order models.Order
	err := config.DB.Preload("OrderItems.Product", productWithDeleted).Preload("OrderItems.Product.Category").
		Preload("OrderItems.DeliveryPerson").Preload("OrderItems.Installer").Preload("Employee").
		Preload("RegisteredBy").Preload("Account").Preload("Installer").Preload("DeliveryPerson").
		Where("id = ? AND order_no = ?", c.Param("id"), c.Query("order_no")).First(&order).Error
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "读取订单失败"})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "关联订单不可用"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": order})
}
