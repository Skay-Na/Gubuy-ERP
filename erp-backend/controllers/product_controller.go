package controllers

import (
	"encoding/json"
	"erp-backend/config"
	"erp-backend/models"
	"erp-backend/utils"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CreateProductRequest struct {
	Name                  string  `json:"name" binding:"required"`
	Remark                string  `json:"remark"`
	CategoryID            uint    `json:"category_id"`
	MarginRate            float64 `json:"margin_rate"`
	NoCommission          bool    `json:"no_commission"`
	CommissionFixedAmount float64 `json:"commission_fixed_amount"`
	SpecialPrice          float64 `json:"special_price"`
	SpecialPriceStart     *string `json:"special_price_start"`
	SpecialPriceEnd       *string `json:"special_price_end"`
}

type UpdateProductRequest struct {
	Name                  string   `json:"name" binding:"required"`
	Remark                string   `json:"remark"`
	CategoryID            *uint    `json:"category_id"`
	MarginRate            float64  `json:"margin_rate"`
	NoCommission          bool     `json:"no_commission"`
	CommissionFixedAmount float64  `json:"commission_fixed_amount"`
	SpecialPrice          float64  `json:"special_price"`
	SpecialPriceStart     *string  `json:"special_price_start"`
	SpecialPriceEnd       *string  `json:"special_price_end"`
	AvgCost               *float64 `json:"avg_cost"`
}

// normalizeProductCommission 校验并归一化商品固定提成金额。
// no_commission 优先级最高，静默归零；金额不允许为负，0 表示跟随员工提成比例。
func normalizeProductCommission(noCommission bool, fixed float64) (float64, string) {
	if noCommission {
		return 0, ""
	}
	if fixed < 0 {
		return 0, "每台固定提成金额不能为负数"
	}
	return fixed, ""
}

// GetProducts 获取商品列表
// @Summary 获取商品列表
// @Description 获取商品列表
// @Tags Product
// @Accept json
// @Produce json
// @Param keyword query string false "搜索关键字 (名称或SKU)"
// @Param category_id query int false "分类ID"
// @Param stock_filter query string false "库存筛选：store/cloud/available/none"
// @Param only_special query string false "是否仅拉取特价商品(1:是)"
// @Param order_by query string false "排序：sales_qty 按历史销量降序（排除已取消订单），同时每个商品附带 sales_qty 字段"
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Success 200 {object} APIResponse "成功响应"
// @Security ApiKeyAuth
// @ID get_api_products
// @Router /api/products [get]
func GetProducts(c *gin.Context) {
	staff := strings.HasPrefix(c.GetString("username"), "emp_")
	blindStocktakeMode, ok := employeeBlindStocktakeMode(c)
	if !ok {
		return
	}
	keyword := c.Query("keyword")
	categoryID := c.Query("category_id")
	stockFilter := c.Query("stock_filter")
	orderBy := c.Query("order_by")
	orderBySales := orderBy == "sales_qty"
	if blindStocktakeMode {
		// Inventory-based filters would reveal whether a product has stock even
		// when the quantities themselves are removed from the response.
		stockFilter = ""
	}
	onlySpecial := c.Query("only_special")
	pageStr := c.Query("page")
	pageSizeStr := c.Query("page_size")

	var products []models.Product
	db := config.DB.Preload("Category")

	if onlySpecial == "1" {
		now := time.Now()
		db = db.Where("special_price > 0 AND special_price_start <= ? AND special_price_end >= ?", now, now)
	}

	if keyword != "" {
		// 商品备注存在 sku 列（模型 Remark->column:sku），name/sku 已覆盖名称+备注搜索
		db = db.Where("(name LIKE ? OR sku LIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
	}

	if categoryID != "" {
		// 选中一级大分类时，包含其下所有二级分类的商品
		db = db.Where("category_id = ? OR category_id IN (SELECT id FROM categories WHERE parent_id = ? AND deleted_at IS NULL)", categoryID, categoryID)
	}
	switch stockFilter {
	case "store":
		db = db.Where("store_stock > 0")
	case "cloud":
		db = db.Where("cloud_stock > 0")
	case "available":
		db = db.Where("(store_stock > 0 OR sample_stock > 0 OR cloud_stock > 0)")
	case "none":
		db = db.Where("store_stock <= 0 AND cloud_stock <= 0")
	}

	// 如果传了 page 参数，则执行真分页
	if pageStr != "" {
		page, _ := strconv.Atoi(pageStr)
		if page <= 0 {
			page = 1
		}
		pageSize, _ := strconv.Atoi(pageSizeStr)
		if pageSize <= 0 {
			pageSize = 15
		}

		var total int64
		if err := db.Model(&models.Product{}).Count(&total).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
			return
		}

		offset := (page - 1) * pageSize
		// order_by=sales_qty：销量聚合做成 JOIN 计算列（JOIN 在 Count 之后才加，不影响 total）
		if orderBySales {
			var rows []productWithSales
			if err := productSalesQuery(db).Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{
				"code":                 200,
				"msg":                  "success",
				"data":                 productsWithSalesForEmployeeStocktake(rows, staff, blindStocktakeMode),
				"total":                total,
				"blind_stocktake_mode": blindStocktakeMode,
			})
			return
		}
		if err := db.Offset(offset).Limit(pageSize).Find(&products).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"code":                 200,
			"msg":                  "success",
			"data":                 productsForEmployeeStocktake(products, staff, blindStocktakeMode),
			"total":                total,
			"blind_stocktake_mode": blindStocktakeMode,
		})
		return
	}

	// 否则全量拉取，保证向后兼容性
	if orderBySales {
		var rows []productWithSales
		if err := productSalesQuery(db).Find(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"code":                 200,
			"msg":                  "success",
			"data":                 productsWithSalesForEmployeeStocktake(rows, staff, blindStocktakeMode),
			"blind_stocktake_mode": blindStocktakeMode,
		})
		return
	}

	if err := db.Find(&products).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":                 200,
		"msg":                  "success",
		"data":                 productsForEmployeeStocktake(products, staff, blindStocktakeMode),
		"blind_stocktake_mode": blindStocktakeMode,
	})
}

// productWithSales 带历史销量的商品行（order_by=sales_qty 时返回，销量为 JSON 平铺字段）
type productWithSales struct {
	models.Product
	SalesQty int64 `json:"sales_qty"`
}

// productSalesJoin 销量聚合子查询：历史成交数量合计，口径同财务销售分析（排除已取消订单 order_status=1）
const productSalesJoin = "LEFT JOIN (SELECT oi.product_id AS pid, SUM(oi.quantity) AS qty " +
	"FROM order_items oi JOIN orders o ON o.id = oi.order_id " +
	"WHERE o.order_status = 1 GROUP BY oi.product_id) sales_agg ON sales_agg.pid = products.id"

const productSalesSelect = "products.*, COALESCE(sales_agg.qty, 0) AS sales_qty"

// productSalesQuery 构建带销量计算列的商品查询（order_by=sales_qty 时使用，分页/全量两分支共用）。
// 必须显式指定 Model：全量拉取分支的 db 从未经过 Count，若不设 Model，
// GORM 会按目标结构体 productWithSales 推断表名（product_with_sales，不存在）导致 500。
func productSalesQuery(db *gorm.DB) *gorm.DB {
	return db.Model(&models.Product{}).
		Joins(productSalesJoin).
		Select(productSalesSelect).
		Order("sales_qty DESC, products.id ASC")
}

// productsWithSalesForEmployeeStocktake 盲盘模式下隐藏库存字段（销量字段一并隐藏，保持盲盘口径）
func productsWithSalesForEmployeeStocktake(rows []productWithSales, staff, blindStocktakeMode bool) interface{} {
	if !staff {
		return rows
	}
	redacted := make([]employeeProduct, len(rows))
	for i, row := range rows {
		redacted[i] = employeeProductView(row.Product, blindStocktakeMode)
		if !blindStocktakeMode {
			redacted[i].SalesQty = &row.SalesQty
		}
	}
	return redacted
}

type employeeProduct struct {
	models.Product
	LatestCost  *float64 `json:"latest_cost,omitempty"`
	AvgCost     *float64 `json:"avg_cost,omitempty"`
	MarginRate  *float64 `json:"margin_rate,omitempty"`
	SalesQty    *int64   `json:"sales_qty,omitempty"`
	MainStock   *int     `json:"main_stock,omitempty"`
	StoreStock  *int     `json:"store_stock,omitempty"`
	SampleStock *int     `json:"sample_stock,omitempty"`
	CloudStock  *int     `json:"cloud_stock,omitempty"`
}

func productsForEmployeeStocktake(products []models.Product, staff, blindStocktakeMode bool) interface{} {
	if !staff {
		return products
	}
	redacted := make([]employeeProduct, len(products))
	for i, product := range products {
		redacted[i] = employeeProductView(product, blindStocktakeMode)
	}
	return redacted
}

func employeeProductView(product models.Product, blind bool) employeeProduct {
	view := employeeProduct{Product: product}
	if !blind {
		view.MainStock = &product.MainStock
		view.StoreStock = &product.StoreStock
		view.CloudStock = &product.CloudStock
		view.SampleStock = &product.SampleStock
	}
	return view
}

// CreateProduct 创建商品
// @Summary 创建商品
// @Description 创建商品
// @Tags Product
// @Accept json
// @Produce json
// @Param body body CreateProductRequest true "商品信息"
// @Success 200 {object} APIResponse "成功响应"
// @Security ApiKeyAuth
// @ID post_api_products
// @Router /api/products [post]
func CreateProduct(c *gin.Context) {
	var input CreateProductRequest

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}

	// 查重：商品名称
	var count int64
	if err := config.DB.Model(&models.Product{}).Where("name = ?", input.Name).Count(&count).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": "商品名称已存在"})
		return
	}

	commissionFixed, commErr := normalizeProductCommission(input.NoCommission, input.CommissionFixedAmount)
	if commErr != "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": commErr})
		return
	}

	product := models.Product{
		Name:                  input.Name,
		CategoryID:            input.CategoryID,
		MarginRate:            input.MarginRate,
		SupportCloud:          true,
		NoCommission:          input.NoCommission,
		CommissionFixedAmount: commissionFixed,
		SpecialPrice:          input.SpecialPrice,
	}

	if input.SpecialPriceStart != nil && *input.SpecialPriceStart != "" {
		t, err := parseTime(*input.SpecialPriceStart)
		if err == nil {
			product.SpecialPriceStart = &t
		}
	}
	if input.SpecialPriceEnd != nil && *input.SpecialPriceEnd != "" {
		t, err := parseTime(*input.SpecialPriceEnd)
		if err == nil {
			product.SpecialPriceEnd = &t
		}
	}

	if input.Remark != "" {
		product.Remark = &input.Remark
	}

	if err := config.DB.Create(&product).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}

	if strings.HasPrefix(c.GetString("username"), "emp_") {
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success", "data": employeeProductView(product, true)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success", "data": product})
}

// UpdateProduct 更新商品信息
// @Summary 更新商品
// @Description 更新商品
// @Tags Products
// @Accept json
// @Produce json
// @Param body body UpdateProductRequest true "商品更新参数"
// @Success 200 {object} APIResponse "成功响应"
// @Security ApiKeyAuth
// @Param id path int true "路径资源ID"
// @ID put_api_products_id
// @Router /api/products/{id} [put]
func UpdateProduct(c *gin.Context) {
	id := c.Param("id")
	var input UpdateProductRequest

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": err.Error()})
		return
	}
	if input.AvgCost != nil && *input.AvgCost < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "平均成本不能小于 0"})
		return
	}

	// 归零在构造更新 map 前完成，no_commission=true 的更新会同时把固定提成清零
	commissionFixed, commErr := normalizeProductCommission(input.NoCommission, input.CommissionFixedAmount)
	if commErr != "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": commErr})
		return
	}

	tx := config.DB.Begin()
	if tx.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": tx.Error.Error()})
		return
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var product models.Product
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, id).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "商品不存在"})
		return
	}

	// 查重：商品名称（排除自身）
	var count int64
	if err := tx.Model(&models.Product{}).Where("name = ? AND id != ?", input.Name, id).Count(&count).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	if count > 0 {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": "商品名称已存在"})
		return
	}

	var remarkPtr *string
	if input.Remark != "" {
		remarkPtr = &input.Remark
	}

	updates := map[string]interface{}{
		"name":                    input.Name,
		"sku":                     remarkPtr,
		"margin_rate":             input.MarginRate,
		"support_cloud":           true,
		"no_commission":           input.NoCommission,
		"commission_fixed_amount": commissionFixed,
		"special_price":           input.SpecialPrice,
	}
	costChanged := false
	if input.AvgCost != nil {
		updates["avg_cost"] = *input.AvgCost
		costChanged = int64(math.Round(product.AvgCost*100)) != int64(math.Round(*input.AvgCost*100))
	}
	if input.CategoryID != nil {
		updates["category_id"] = *input.CategoryID
	}

	if input.SpecialPriceStart != nil && *input.SpecialPriceStart != "" {
		if t, err := parseTime(*input.SpecialPriceStart); err == nil {
			updates["special_price_start"] = t
		}
	} else {
		updates["special_price_start"] = nil
	}

	if input.SpecialPriceEnd != nil && *input.SpecialPriceEnd != "" {
		if t, err := parseTime(*input.SpecialPriceEnd); err == nil {
			updates["special_price_end"] = t
		}
	} else {
		updates["special_price_end"] = nil
	}

	if err := tx.Model(&product).Updates(updates).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
		return
	}
	if costChanged {
		if err := tx.Create(&models.HistoricalCostRepair{
			ProductID:        product.ID,
			UnitCost:         *input.AvgCost,
			PreviousUnitCost: product.AvgCost,
			StockQty:         productTotalStock(product),
			CostBaseline:     true,
			Remark:           "商品档案手动校准平均成本",
		}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "保存商品成本校准记录失败"})
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "保存商品失败：" + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success"})
}

// productWithDeleted Preload 商品关联时包含已删除（软删）商品：
// 历史订单明细、库存流水等必须保留商品名/分类等快照信息，不能因商品被删而显示空白。
func productWithDeleted(db *gorm.DB) *gorm.DB {
	return db.Unscoped()
}

// DeleteProduct 软删商品（仅管理员）。录错或多余的商品删除后从所有选择列表消失，
// 历史订单、库存流水、提成报表因 Preload 放行已删记录仍完整可追溯。
// 防呆：门店/样机/云仓/主仓库存任一不为 0 时拒绝，需先盘点清零，防止库存凭空消失。
// @Summary DeleteProduct
// @Description 软删商品（库存不为 0 时拒绝）
// @Tags Products
// @Param id path int true "商品ID"
// @Success 200 {object} APIResponse
// @Security ApiKeyAuth
// @ID delete_api_products_id
// @Router /api/products/{id} [delete]
func DeleteProduct(c *gin.Context) {
	id := c.Param("id")
	var product models.Product
	if err := config.DB.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "商品不存在"})
		return
	}
	if product.StoreStock != 0 || product.SampleStock != 0 || product.CloudStock != 0 || product.MainStock != 0 {
		c.JSON(http.StatusConflict, gin.H{
			"code": 409,
			"msg":  fmt.Sprintf("该商品还有库存未清（门店 %d / 样机 %d / 云仓 %d），请先通过盘点清零后再删除", product.StoreStock, product.SampleStock, product.CloudStock),
		})
		return
	}
	if err := config.DB.Delete(&product).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "删除失败：" + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "商品已删除", "data": gin.H{"id": product.ID}})
}

// RecalculateAllAvgCosts 根据历史流水重新核算所有商品的平均成本
// @Summary 重新核算所有平均成本
// @Description 重新核算所有平均成本
// @Tags Products
// @Accept json
// @Produce json
// @Success 200 {object} APIResponse "成功响应"
// @Security ApiKeyAuth
// @ID post_api_products_recalculate_costs
// @Router /api/products/recalculate-costs [post]
func RecalculateAllAvgCosts(c *gin.Context) {
	var productIDs []uint
	if err := config.DB.Model(&models.Product{}).Order("id asc").Pluck("id", &productIDs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "获取商品失败"})
		return
	}

	successCount := 0
	failed := make([]gin.H, 0)
	for _, productID := range productIDs {
		tx := config.DB.Begin()
		if tx.Error != nil {
			failed = append(failed, gin.H{"product_id": productID, "error": tx.Error.Error()})
			continue
		}
		var product models.Product
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, productID).Error
		if err == nil {
			err = RecalculateSingleProductCosts(tx, productID)
		}
		if err != nil {
			tx.Rollback()
			failed = append(failed, gin.H{"product_id": productID, "error": err.Error()})
			continue
		}
		if err := tx.Commit().Error; err != nil {
			failed = append(failed, gin.H{"product_id": productID, "error": err.Error()})
			continue
		}
		successCount++
	}

	if len(failed) > 0 {
		c.JSON(http.StatusConflict, gin.H{
			"code": 409,
			"msg":  fmt.Sprintf("已核算 %d 个商品，%d 个商品因成本流水不完整或库存不一致而跳过", successCount, len(failed)),
			"data": gin.H{"recalculated_count": successCount, "failed": failed},
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"msg":  fmt.Sprintf("核算完成，共重新核算 %d 个商品", successCount),
		"data": gin.H{"recalculated_count": successCount, "failed": failed},
	})
}

// 辅助函数：解析多种时间格式
func parseTime(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	// 尝试带本地时区的解析
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("could not parse time: %s", s)
}

// ExportProducts 导出商品
// @Summary 导出商品数据
// @Description 导出商品数据
// @Tags Products
// @Produce application/octet-stream
// @Param keyword query string false "搜索关键字"
// @Param category_id query int false "分类ID"
// @Param all query string false "传1返回全部商品"
// @Param only_special query string false "传1仅返回特价商品"
// @Success 200 {file} binary "Excel 文件"
// @Security ApiKeyAuth
// @ID get_api_products_export
// @Router /api/products/export [get]
func ExportProducts(c *gin.Context) {
	if !requireNoActiveBlindStocktake(c) {
		return
	}
	keyword := c.Query("keyword")
	categoryID := c.Query("category_id")
	onlySpecial := c.Query("only_special")

	var products []models.Product
	db := config.DB.Preload("Category")

	if onlySpecial == "1" {
		now := time.Now()
		db = db.Where("special_price > 0 AND special_price_start <= ? AND special_price_end >= ?", now, now)
	}

	if keyword != "" {
		db = db.Where("name LIKE ? OR sku LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}

	if categoryID != "" {
		// 选中一级大分类时，包含其下所有二级分类的商品
		db = db.Where("category_id = ? OR category_id IN (SELECT id FROM categories WHERE parent_id = ? AND deleted_at IS NULL)", categoryID, categoryID)
	}

	if err := db.Order("id desc").Find(&products).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "查询商品失败"})
		return
	}

	headers := []string{"商品ID", "商品名称", "分类", "备注(SKU)", "最新进价", "平均成本", "门店库存", "样机数量", "云仓库存", "提成规则", "特价金额"}
	var data [][]interface{}
	for _, p := range products {
		catName := "-"
		if p.Category != nil {
			catName = p.Category.Name
		}
		sku := ""
		if p.Remark != nil {
			sku = *p.Remark
		}
		commissionRule := "正常提成"
		if p.NoCommission {
			commissionRule = "无提成"
		}

		row := []interface{}{
			p.ID,
			p.Name,
			catName,
			sku,
			p.LatestCost,
			p.AvgCost,
			p.StoreStock,
			p.SampleStock,
			p.CloudStock,
			commissionRule,
			p.SpecialPrice,
		}
		data = append(data, row)
	}

	utils.ExportToExcel(c, "商品清单", headers, data)
}

// ==================== 商品重复筛查与合并（数据维护） ====================

// normalizeProductName 名称归一化：全角转半角、转小写、剔除空白与常见标点（只保留字母和数字）。
// 目的：「ＧＸ-50 Pro（升级版）」与「gx50pro 升级版」这类录入差异归一化后一致，才能对上重复。
// 注意：空 key（纯标点名称）不参与分组，否则会把所有无意义名称错误并成一组。
func normalizeProductName(name string) string {
	var b strings.Builder
	for _, r := range name {
		// 全角区 U+FF01~U+FF5E 平移 0xFEE0 转半角；全角空格 U+3000 转普通空格
		if r == 0x3000 {
			r = ' '
		} else if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		r = unicode.ToLower(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// digitFingerprint 名称中的数字段指纹（按出现顺序拼接），用于 similar 判定预筛。
// 为什么：数字不同=型号规格不同（如「1.5匹」vs「2匹」），不是重复录入，编辑距离
// 对这类仅数字差异的名称必然高相似，必须先排除。全角数字同样平移转半角后提取；
// `3.` 这种点后无数字的段只取整数部分；指纹相等（含两边均无数字返回 ""）才放行。
func digitFingerprint(name string) string {
	var b strings.Builder
	var seg strings.Builder
	// 点结尾不吞：`3.` 只取整数部分（含 `1.5.` 这类连续点段取到 1.5）
	flush := func() {
		s := strings.TrimSuffix(seg.String(), ".")
		if s != "" {
			b.WriteString(s)
		}
		seg.Reset()
	}
	for _, r := range name {
		if r == 0x3000 {
			r = ' '
		} else if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		if unicode.IsDigit(r) {
			seg.WriteRune(r)
			continue
		}
		// 点结尾不吞：`1.5` 连续取，`3.` 只保留已积累的 `3`
		if r == '.' && seg.Len() > 0 {
			seg.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return b.String()
}

// levenshteinSimilarity 归一化名称的编辑距离相似度（0~1），用于 similar 组判定
func levenshteinSimilarity(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 && len(rb) == 0 {
		return 1
	}
	maxLen := len(ra)
	if len(rb) > maxLen {
		maxLen = len(rb)
	}
	// 长度差预筛：编辑距离至少为长度差，长度差占比超过阈值必然达不到 0.72，省掉 O(n²) DP
	if float64(maxLen-len(ra))/float64(maxLen) > 0.28 || float64(maxLen-len(rb))/float64(maxLen) > 0.28 {
		return 0
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return 1 - float64(prev[len(rb)])/float64(maxLen)
}

type duplicateProductDTO struct {
	ID                uint       `json:"id"`
	Name              string     `json:"name"`
	Remark            *string    `json:"remark"`
	CategoryID        uint       `json:"category_id"`
	CategoryName      string     `json:"category_name"`
	LatestCost        float64    `json:"latest_cost"`
	AvgCost           float64    `json:"avg_cost"`
	StoreStock        int        `json:"store_stock"`
	SampleStock       int        `json:"sample_stock"`
	CloudStock        int        `json:"cloud_stock"`
	MainStock         int        `json:"main_stock"`
	SpecialPrice      float64    `json:"special_price"`
	SpecialPriceStart *time.Time `json:"special_price_start"`
	SpecialPriceEnd   *time.Time `json:"special_price_end"`
	OrderCount        int64      `json:"order_count"`
	CreatedAt         time.Time  `json:"created_at"`
}

type duplicateGroupDTO struct {
	GroupType    string                `json:"group_type"` // exact | cross_category | similar
	CategoryName string                `json:"category_name"`
	Products     []duplicateProductDTO `json:"products"`
}

// ScanDuplicateProducts 扫描重复商品（GET /api/admin/products/duplicates）
// 分组规则：a) 同分类归一化同名=exact；b) 跨分类同名=cross_category；
// c) 同分类 Levenshtein 相似度≥0.72=similar，但先做数字指纹预筛：
// 名称中的数字段不一致（如 1.5 vs 2）视为型号不同，不判相似；两边都无数字才放行。组间用并查集传递合并
// （A~B exact、B~C similar 时 A/B/C 归为一组），组类型取组内最高优先级（exact>cross>similar）。
// @Summary 扫描重复商品
// @Tags Product
// @Success 200 {object} APIResponse
// @Security ApiKeyAuth
// @ID scan_api_admin_products_duplicates
// @Router /api/admin/products/duplicates [get]
func ScanDuplicateProducts(c *gin.Context) {
	var products []models.Product
	if err := config.DB.Preload("Category").Order("created_at ASC").Find(&products).Error; err != nil {
		FailInternal(c, "查询商品失败："+err.Error())
		return
	}

	// order_count：被未取消订单（OrderStatus 1-正常；2-已取消）引用的明细数
	type productRefCount struct {
		ProductID uint
		RefCount  int64
	}
	var refs []productRefCount
	if err := config.DB.Table("order_items").
		Select("order_items.product_id AS product_id, COUNT(*) AS ref_count").
		Joins("JOIN orders ON orders.id = order_items.order_id AND orders.order_status <> 2 AND orders.deleted_at IS NULL").
		Group("order_items.product_id").Scan(&refs).Error; err != nil {
		FailInternal(c, "统计订单引用失败："+err.Error())
		return
	}
	refCounts := make(map[uint]int64, len(refs))
	for _, r := range refs {
		refCounts[r.ProductID] = r.RefCount
	}

	categoryName := func(p models.Product) string {
		if p.Category != nil {
			return p.Category.Name
		}
		return fmt.Sprintf("分类#%d", p.CategoryID)
	}

	n := len(products)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}
	// 组类型优先级：3=exact > 2=cross_category > 1=similar
	pairScore := make([]int, n)
	raise := func(i, j, s int) {
		if s > pairScore[i] {
			pairScore[i] = s
		}
		if s > pairScore[j] {
			pairScore[j] = s
		}
	}

	norms := make([]string, n)
	normGroups := map[string][]int{}
	for i, p := range products {
		norms[i] = normalizeProductName(p.Name)
		if norms[i] != "" {
			normGroups[norms[i]] = append(normGroups[norms[i]], i)
		}
	}
	// 规则 a/b：归一化名称一致（同分类 exact、跨分类 cross_category）
	for _, members := range normGroups {
		for x := 0; x < len(members); x++ {
			for y := x + 1; y < len(members); y++ {
				i, j := members[x], members[y]
				union(i, j)
				if products[i].CategoryID == products[j].CategoryID {
					raise(i, j, 3)
				} else {
					raise(i, j, 2)
				}
			}
		}
	}
	// 规则 c：同分类且名称不同但相似度≥0.72（同名对已在上面处理，跳过）
	catGroups := map[uint][]int{}
	for i, p := range products {
		catGroups[p.CategoryID] = append(catGroups[p.CategoryID], i)
	}
	for _, members := range catGroups {
		for x := 0; x < len(members); x++ {
			for y := x + 1; y < len(members); y++ {
				i, j := members[x], members[y]
				if norms[i] == norms[j] || norms[i] == "" || norms[j] == "" {
					continue
				}
				// 数字指纹预筛：数字段不同=型号规格不同，不是重复录入（都为空视为相同放行）
				if fp, fj := digitFingerprint(products[i].Name), digitFingerprint(products[j].Name); fp != fj {
					continue
				}
				if levenshteinSimilarity(norms[i], norms[j]) >= 0.72 {
					union(i, j)
					raise(i, j, 1)
				}
			}
		}
	}

	groupsByRoot := map[int][]int{}
	for i := range products {
		root := find(i)
		groupsByRoot[root] = append(groupsByRoot[root], i)
	}
	// 组间排序：exact 优先，其次跨分类、疑似相似
	scoreOrder := map[string]int{"exact": 0, "cross_category": 1, "similar": 2}
	var groups []duplicateGroupDTO
	total := 0
	for _, members := range groupsByRoot {
		if len(members) < 2 {
			continue
		}
		// members 按 created_at ASC 的下标序追加，天然满足组内建档时间升序
		maxScore := 0
		for _, i := range members {
			if pairScore[i] > maxScore {
				maxScore = pairScore[i]
			}
		}
		groupType := "similar"
		if maxScore == 3 {
			groupType = "exact"
		} else if maxScore == 2 {
			groupType = "cross_category"
		}
		g := duplicateGroupDTO{GroupType: groupType, CategoryName: categoryName(products[members[0]])}
		sameCat := true
		for _, i := range members {
			p := products[i]
			if p.CategoryID != products[members[0]].CategoryID {
				sameCat = false
			}
			g.Products = append(g.Products, duplicateProductDTO{
				ID:                p.ID,
				Name:              p.Name,
				Remark:            p.Remark,
				CategoryID:        p.CategoryID,
				CategoryName:      categoryName(p),
				LatestCost:        p.LatestCost,
				AvgCost:           p.AvgCost,
				StoreStock:        p.StoreStock,
				SampleStock:       p.SampleStock,
				CloudStock:        p.CloudStock,
				MainStock:         p.MainStock,
				SpecialPrice:      p.SpecialPrice,
				SpecialPriceStart: p.SpecialPriceStart,
				SpecialPriceEnd:   p.SpecialPriceEnd,
				OrderCount:        refCounts[p.ID],
				CreatedAt:         p.CreatedAt,
			})
		}
		if !sameCat {
			g.CategoryName = "跨分类"
		}
		groups = append(groups, g)
		total += len(members)
	}
	sort.Slice(groups, func(a, b int) bool {
		if scoreOrder[groups[a].GroupType] != scoreOrder[groups[b].GroupType] {
			return scoreOrder[groups[a].GroupType] < scoreOrder[groups[b].GroupType]
		}
		return groups[a].Products[0].ID < groups[b].Products[0].ID
	})
	OK(c, gin.H{"groups": groups, "total_dup_products": total})
}

// 合并时需要迁移 product_id 引用的全部业务表。
// supplier_payables 是历史遗留表（无 Go 模型），也持有 product_id 引用，一并迁移。
// 全部无软删字段，但统一用 Table("表名") 直写，绕开 GORM 模型 scope，
// 避免任何隐式 deleted_at 条件漏迁移已删记录。
var productRefTables = []string{
	"order_items", "inbound_records", "pending_inbounds", "pending_stocktakes",
	"stocktake_batch_items", "stocktake_records", "inventory_logs",
	"historical_cost_repairs", "agent_signals", "agent_replenishment_drafts",
	"engineering_project_items", "engineering_shipments", "supplier_payables",
}

type mergeProductsRequest struct {
	MasterID uint   `json:"master_id" binding:"required"`
	MergeIDs []uint `json:"merge_ids" binding:"required"`
}

// errProductMissing 校验类失败（目标不存在/已停用），用哨兵错误区分 4xx 与 5xx
var errProductMissing = fmt.Errorf("部分商品不存在或已停用")

// MergeProducts 合并重复商品（POST /api/admin/products/merge）
// 单事务内完成：行锁 → 引用迁移 → 库存相加 → 被并商品软删 → 审计落库，任何一步失败整体回滚。
// @Summary 合并重复商品
// @Tags Product
// @Accept json
// @Success 200 {object} APIResponse
// @Security ApiKeyAuth
// @ID merge_api_admin_products_merge
// @Router /api/admin/products/merge [post]
func MergeProducts(c *gin.Context) {
	var req mergeProductsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		FailBadRequest(c, "参数错误："+err.Error())
		return
	}
	if len(req.MergeIDs) < 1 || len(req.MergeIDs) > 5 {
		FailBadRequest(c, "merge_ids 数量须为 1~5 个")
		return
	}
	// 校验无重复 ID、不含 master
	seen := map[uint]bool{req.MasterID: true}
	for _, id := range req.MergeIDs {
		if id == req.MasterID {
			FailBadRequest(c, "merge_ids 不能包含主商品")
			return
		}
		if seen[id] {
			FailBadRequest(c, "merge_ids 存在重复商品")
			return
		}
		seen[id] = true
	}

	username := c.GetString("username")
	var master models.Product
	migratedCounts := map[string]int64{}
	var auditChanges string
	crossCategory := false

	// supplier_payables 不在 AutoMigrate 列表，历史遗留表：新部署环境可能不存在，
	// 直接 UPDATE 会报错导致合并永久 500。事务前探测，不存在则跳过迁移并如实标注 -1。
	var supplierPayablesCount int64
	if err := config.DB.Raw(
		"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'supplier_payables'",
	).Scan(&supplierPayablesCount).Error; err != nil {
		FailInternal(c, "探测 supplier_payables 表失败："+err.Error())
		return
	}
	supplierPayablesExists := supplierPayablesCount > 0

	err := config.DB.Transaction(func(tx *gorm.DB) error {
		// 行锁：先锁 master 与被并商品，防止并发开单/入库在库存相加期间写同一批行
		allIDs := append([]uint{req.MasterID}, req.MergeIDs...)
		var locked []models.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", allIDs).Find(&locked).Error; err != nil {
			return err
		}
		// Find 自带软删过滤：数量对不上即存在已停用/不存在的商品
		if len(locked) != len(allIDs) {
			return errProductMissing
		}
		byID := make(map[uint]models.Product, len(locked))
		for _, p := range locked {
			byID[p.ID] = p
		}
		master = byID[req.MasterID]
		for _, mid := range req.MergeIDs {
			if byID[mid].CategoryID != master.CategoryID {
				crossCategory = true
			}
		}

		// 1. 引用迁移：逐表逐商品 UPDATE 并记录 RowsAffected，供审计与响应使用
		perProduct := make(map[uint]map[string]int64, len(req.MergeIDs))
		for _, mid := range req.MergeIDs {
			perProduct[mid] = make(map[string]int64, len(productRefTables))
			for _, t := range productRefTables {
				if t == "supplier_payables" && !supplierPayablesExists {
					// 表不存在：跳过迁移，-1 表示无此表（非 0 行迁移）
					perProduct[mid][t] = -1
					continue
				}
				res := tx.Table(t).Where("product_id = ?", mid).Update("product_id", req.MasterID)
				if res.Error != nil {
					return res.Error
				}
				perProduct[mid][t] = res.RowsAffected
				migratedCounts[t] += res.RowsAffected
			}
		}
		// 表不存在时响应也如实标注 -1（只记一次，不做逐商品累加）
		if !supplierPayablesExists {
			migratedCounts["supplier_payables"] = -1
		}

		// 2. 库存合并：master 四项库存加上各被并商品对应值
		for _, mid := range req.MergeIDs {
			p := byID[mid]
			master.StoreStock += p.StoreStock
			master.SampleStock += p.SampleStock
			master.CloudStock += p.CloudStock
			master.MainStock += p.MainStock
		}
		if err := tx.Model(&models.Product{}).Where("id = ?", req.MasterID).Updates(map[string]interface{}{
			"store_stock":  master.StoreStock,
			"sample_stock": master.SampleStock,
			"cloud_stock":  master.CloudStock,
			"main_stock":   master.MainStock,
		}).Error; err != nil {
			return err
		}

		// 3. 被并商品软删（保留历史可追溯，不物理删除）
		if err := tx.Delete(&models.Product{}, req.MergeIDs).Error; err != nil {
			return err
		}

		// 4. 审计：写 Changes JSON 供追溯。
		// 迁移行数全量落库（tables 含全部 13 张表，-1 表示该环境无此表），
		// 避免 HTTP 响应与审计记录口径不一致。
		merged := make([]gin.H, 0, len(req.MergeIDs))
		for _, mid := range req.MergeIDs {
			p := byID[mid]
			merged = append(merged, gin.H{
				"id":     mid,
				"name":   p.Name,
				"tables": perProduct[mid],
				"stock_migrated": gin.H{
					"store":  p.StoreStock,
					"sample": p.SampleStock,
					"cloud":  p.CloudStock,
					"main":   p.MainStock,
				},
			})
		}
		changes, err := json.Marshal(gin.H{
			"master_id":   req.MasterID,
			"master_name": master.Name,
			"merged":      merged,
			"migrated_at": time.Now().Format(time.RFC3339),
		})
		if err != nil {
			return err
		}
		auditChanges = string(changes)
		return tx.Create(&models.OperationHistory{
			Username: username,
			Title:    "商品合并",
			Method:   "POST",
			Path:     "/api/admin/products/merge",
			Changes:  auditChanges,
		}).Error
	})
	if err != nil {
		// 校验类失败（商品不存在/已停用）属 4xx 语义，其余为服务端错误
		if errors.Is(err, errProductMissing) {
			FailBadRequest(c, "合并失败："+err.Error())
			return
		}
		FailInternal(c, "合并失败："+err.Error())
		return
	}

	OK(c, gin.H{
		"master": gin.H{
			"id":           master.ID,
			"name":         master.Name,
			"store_stock":  master.StoreStock,
			"sample_stock": master.SampleStock,
			"cloud_stock":  master.CloudStock,
			"main_stock":   master.MainStock,
		},
		"migrated_counts": migratedCounts,
		"merged_ids":      req.MergeIDs,
		// 分类不同时允许合并，但必须如实记录，供前端提示管理员
		"cross_category_merged": crossCategory,
	})
}
