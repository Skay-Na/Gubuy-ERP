package controllers

import (
	"erp-backend/models"
	"fmt"
	"gorm.io/gorm"
	"slices"
	"sort"
	"time"
)

var reportZone = time.FixedZone("北京时间", 8*3600)

type monthSheet struct {
	Name   string
	Header []string
	Rows   [][]any
}
type monthData struct {
	Month                                                         string
	Sales, Previous, Paid, Gross, Expense, Salary, Cash, Due, Sub float64
	Count, Pending                                                int
	Missing                                                       int64
	Sheets                                                        []*monthSheet
}

func (d *monthData) sheet(name string, head ...string) *monthSheet {
	d.Sheets = append(d.Sheets, &monthSheet{Name: name, Header: head})
	return d.Sheets[len(d.Sheets)-1]
}
func (s *monthSheet) add(v ...any)   { s.Rows = append(s.Rows, v) }
func (d *monthData) profit() float64 { return workspaceRound(d.Gross - d.Expense - d.Salary) }

type monthRank struct {
	Key         string
	Qty         int
	Value, Cost float64
}

func rankAdd(m map[string]monthRank, key string, qty int, value, cost float64) {
	r := m[key]
	r.Key = key
	r.Qty += qty
	r.Value += value
	r.Cost += cost
	m[key] = r
}
func ranked(m map[string]monthRank) []monthRank {
	a := make([]monthRank, 0, len(m))
	for _, v := range m {
		a = append(a, v)
	}
	sort.Slice(a, func(i, j int) bool {
		if a[i].Value == a[j].Value {
			return a[i].Key < a[j].Key
		}
		return a[i].Value > a[j].Value
	})
	return a
}

// All business reads use one transaction. Only report rows are written by the caller.
func readMonth(tx *gorm.DB, start time.Time) (*monthData, error) {
	end := start.AddDate(0, 1, 0)
	last := end.Add(-time.Microsecond)
	d := &monthData{Month: start.Format("2006-01"), Sheets: make([]*monthSheet, 0, 12)}
	var err error
	d.Sales, d.Gross, d.Missing, err = monthlyGrossProfitDB(tx, start, last)
	if err != nil {
		return nil, err
	}
	if err = tx.Model(&models.Order{}).Where("order_status = 1 AND created_at >= ? AND created_at < ?", start.AddDate(0, -1, 0), start).Select("COALESCE(SUM(total_amount - discount_amount),0)").Scan(&d.Previous).Error; err != nil {
		return nil, err
	}
	sales := d.sheet("订单明细", "订单号", "日期", "员工", "折后销售", "商品成本", "配送", "安装", "推荐", "提成", "以旧换新", "国补单应付基数")
	items := d.sheet("商品销售", "订单号", "商品ID", "品类", "商品名称或型号", "数量", "单价", "折前金额", "快照成本", "商品毛差", "赠品")
	people := d.sheet("员工表现", "员工及编号", "成交订单", "折后销售", "跟进及转化", "盘点完成批次", "盘点有效批次", "应发工资", "应计提成")
	categories := d.sheet("畅销品类", "品类", "销量", "折前销售", "商品成本", "商品毛差")
	days := d.sheet("每日趋势", "日", "折后销售", "客户净实收", "订单数")
	flows := d.sheet("财务流水", "流水ID", "日期", "账户", "分类", "关联单号", "流向", "金额", "客户净实收", "现金变化", "计入经营费用", "计入实发工资")
	balances := d.sheet("未收款项", "订单号", "订单日期", "客户尾款", "国补待核销", "余额时点")
	alerts := d.sheet("异常待办", "类型", "来源", "金额或数量", "建议处理")
	accounts := d.sheet("账户收支", "账户", "收入", "支出", "现金净变化")
	daily := make([][3]float64, last.Day())
	team, top := map[string]monthRank{}, map[string]monthRank{}
	var staff []models.Employee
	if err = tx.Unscoped().Select("id", "name").Order("id").Find(&staff).Error; err != nil {
		return nil, err
	}
	names := map[uint]string{}
	for _, e := range staff {
		names[e.ID] = fmt.Sprintf("%s · %d", e.Name, e.ID)
	}
	var products []models.Product
	if err = tx.Unscoped().Preload("Category", productWithDeleted).Order("id").Find(&products).Error; err != nil {
		return nil, err
	}
	byID := map[uint]models.Product{}
	for _, p := range products {
		byID[p.ID] = p
	}
	var orders []models.Order
	if err = tx.Where("order_status = 1 AND created_at >= ? AND created_at < ?", start, end).
		Preload("OrderItems", func(q *gorm.DB) *gorm.DB { return q.Order("id") }).Order("created_at,id").Find(&orders).Error; err != nil {
		return nil, err
	}
	d.Count = len(orders)
	for _, o := range orders {
		employee := "未归属"
		if o.EmployeeID != nil {
			employee = names[*o.EmployeeID]
			if employee == "" {
				employee = fmt.Sprintf("历史员工 %d", *o.EmployeeID)
			}
		}
		amount := workspaceRound(o.TotalAmount - o.DiscountAmount)
		day := o.CreatedAt.Day() - 1
		daily[day][0] += amount
		daily[day][2]++
		rankAdd(team, employee, 1, amount, 0)
		var cost, base float64
		if o.SubsidyAmount > 0 {
			base = o.ActualPayAmount
		}
		if len(o.OrderItems) == 0 {
			d.Missing++
			alerts.add("缺商品行", o.OrderNo, "待核对", "检查订单明细")
		}
		for _, it := range o.OrderItems {
			p := byID[it.ProductID]
			category := "未分类"
			if p.Category != nil {
				category = p.Category.Name
			}
			price := it.UnitPrice * float64(it.Quantity)
			gift := "否"
			if it.IsGift {
				price = 0
				gift = "是"
			}
			lineCost := it.UnitCost * float64(it.Quantity)
			cost += lineCost
			items.add(o.OrderNo, it.ProductID, category, p.Name, it.Quantity, it.UnitPrice, workspaceRound(price), workspaceRound(lineCost), workspaceRound(price-lineCost), gift)
			if it.UnitCost <= 0 {
				alerts.add("成本缺失", o.OrderNo, p.Name, "逐笔核对，禁止用现价替代")
			}
			if !it.IsGift {
				rankAdd(top, category, it.Quantity, price, lineCost)
			}
		}
		sales.add(o.OrderNo, o.CreatedAt.Format(time.DateOnly), employee, amount, workspaceRound(cost), o.DeliveryFee, o.InstallationFee, o.ReferralFee, o.CommissionAmount, o.TradeInAmount, base)
	}
	payroll, err := monthlyEmployeePayrollDB(tx, start, true)
	if err != nil {
		return nil, err
	}
	wages := map[string]CommissionReportItem{}
	for _, entry := range payroll {
		key := names[entry.EmployeeID]
		if key == "" {
			continue
		}
		rankAdd(team, key, 0, 0, 0)
		wages[key] = entry
	}
	for _, r := range ranked(top) {
		categories.add(r.Key, r.Qty, workspaceRound(r.Value), workspaceRound(r.Cost), workspaceRound(r.Value-r.Cost))
	}
	// Balances can change after month end. Do not label live values historical balances.
	var open []models.Order
	if err = tx.Where("created_at < ? AND order_status=1 AND ((payment_status=1 AND actual_pay_amount>deposit_amount) OR subsidy_pending_amount>0 OR subsidy_received_amt>0)", end).Order("id").Find(&open).Error; err != nil {
		return nil, err
	}
	for _, o := range open {
		due := 0.0
		if o.PaymentStatus == 1 {
			due = workspaceRound(max(0, o.ActualPayAmount-o.DepositAmount))
		}
		sub := workspaceRound(o.SubsidyPendingAmount - o.SubsidyReceivedAmt)
		if due == 0 && sub == 0 {
			continue
		}
		d.Due += due
		d.Sub += sub
		balances.add(o.OrderNo, o.CreatedAt.Format(time.DateOnly), due, sub, "生成时")
		if due > 0 {
			alerts.add("客户尾款", o.OrderNo, due, "查客户付款与退款流水")
		}
		if sub != 0 {
			alerts.add("国补余额", o.OrderNo, sub, "核对已分配回款及未核销资金")
		}
	}
	var logs []models.FinancialLog
	if err = tx.Preload("Account", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).Where("(created_at >= ? AND created_at < ?) OR (account_id=? AND flow_type=2 AND category=? AND created_at>=? AND created_at<?)", start, end, operatingExpenseAccountID, "工资", start.AddDate(0, -3, 0), end.AddDate(0, 3, 0)).Order("created_at,id").Find(&logs).Error; err != nil {
		return nil, err
	}
	cash := map[string]monthRank{}
	for _, l := range logs {
		in := !l.CreatedAt.Before(start) && l.CreatedAt.Before(end)
		var exp, pay, delta, received float64
		if l.AccountID == operatingExpenseAccountID && l.FlowType == 2 {
			if l.Category == "工资" {
				if payrollBelongsToWindow(l.RelatedNo, l.CreatedAt, start, last) {
					pay = l.Amount
				}
			} else if in {
				exp = l.Amount
			}
		}
		if !in && pay == 0 {
			continue
		}
		d.Expense += exp
		d.Salary += pay
		if l.Account == nil {
			return nil, fmt.Errorf("流水 %d 缺失账户", l.ID)
		}
		name := fmt.Sprintf("%s · %d", l.Account.Name, l.AccountID)
		if in && !l.Account.DeletedAt.Valid && !slices.Contains(ledgerAccountNames, l.Account.Name) && (l.FlowType == 1 || l.FlowType == 2) {
			if l.FlowType == 1 {
				delta = l.Amount
				rankAdd(cash, name, 0, l.Amount, 0)
			} else {
				delta = -l.Amount
				rankAdd(cash, name, 0, 0, l.Amount)
			}
			if l.RelatedNo != "" && ((l.FlowType == 1 && (l.Category == "预付定金" || l.Category == "销售货款")) || (l.FlowType == 2 && slices.Contains([]string{"退还定金", "订单取消退款", "订单红冲"}, l.Category))) {
				received = delta
				daily[l.CreatedAt.Day()-1][1] += received
			}
		}
		d.Cash += delta
		d.Paid += received
		flows.add(l.ID, l.CreatedAt.Format(time.DateOnly), name, l.Category, l.RelatedNo, map[int]string{1: "收入", 2: "支出", 3: "划转", 4: "校准"}[l.FlowType], l.Amount, received, delta, exp, pay)
	}
	for _, r := range ranked(cash) {
		accounts.add(r.Key, workspaceRound(r.Value), workspaceRound(r.Cost), workspaceRound(r.Value-r.Cost))
	}
	for i, v := range daily {
		days.add(i+1, workspaceRound(v[0]), workspaceRound(v[1]), int(v[2]))
	}
	progress := map[uint][2]int{}
	if err = d.inventory(tx, start, end, products, alerts, progress); err != nil {
		return nil, err
	}
	byName := map[string][2]int{}
	for id, progressRow := range progress {
		if names[id] != "" {
			byName[names[id]] = progressRow
			rankAdd(team, names[id], 0, 0, 0)
		}
	}
	var contacts []models.FollowupEvent
	if err := tx.Where("kind=? AND created_at >= ? AND created_at < ?", "联系", start, end).Order("id").Find(&contacts).Error; err != nil {
		return nil, err
	}
	contactCounts := map[string]int{}
	conversions := map[string]map[uint]bool{}
	for _, contact := range contacts {
		name := names[contact.OwnerID]
		if name == "" {
			name = fmt.Sprintf("历史员工 %d", contact.OwnerID)
		}
		rankAdd(team, name, 0, 0, 0)
		contactCounts[name]++
		if contact.LinkedOrderID != nil {
			var count int64
			if err := tx.Model(&models.Order{}).Where("id=? AND order_status=1", *contact.LinkedOrderID).Count(&count).Error; err != nil {
				return nil, err
			}
			if count > 0 {
				if conversions[name] == nil {
					conversions[name] = map[uint]bool{}
				}
				conversions[name][*contact.LinkedOrderID] = true
			}
		}
	}
	for _, r := range ranked(team) {
		var salary, commission any = "未纳入", "未纳入"
		if w, ok := wages[r.Key]; ok {
			salary = w.FinalSalary
			commission = w.TotalCommission
		}
		people.add(r.Key, r.Qty, workspaceRound(r.Value), fmt.Sprintf("%d 次联系 · %d 笔关联成交", contactCounts[r.Key], len(conversions[r.Key])), byName[r.Key][0], byName[r.Key][1], salary, commission)
	}
	return d, nil
}

func (d *monthData) inventory(tx *gorm.DB, start, end time.Time, products []models.Product, alerts *monthSheet, progress map[uint][2]int) error {
	stock := d.sheet("月末库存", "商品ID", "商品名称或型号", "门店", "自有云仓", "自有合计", "样机", "月后变动笔数")
	checks := d.sheet("盘点明细", "批次或记录", "商品ID", "操作人", "差异", "状态", "日期")
	var after []struct {
		ProductID     uint
		WarehouseType int
		Qty           int
		N             int
	}
	if err := tx.Model(&models.InventoryLog{}).Select("product_id,warehouse_type,SUM(change_qty) qty,COUNT(*) n").Where("created_at>=? AND warehouse_type IN ?", end, []int{2, 3, 4}).Group("product_id,warehouse_type").Scan(&after).Error; err != nil {
		return err
	}
	changes := map[uint][5]int{}
	for _, v := range after {
		r := changes[v.ProductID]
		r[v.WarehouseType] = v.Qty
		r[0] += v.N
		changes[v.ProductID] = r
	}
	for _, p := range products {
		if !p.CreatedAt.Before(end) || (p.DeletedAt.Valid && p.DeletedAt.Time.Before(end)) {
			continue
		}
		m := changes[p.ID]
		store, cloud, sample := p.StoreStock-m[2], p.CloudStock-m[3], p.SampleStock-m[4]
		stock.add(p.ID, p.Name, store, cloud, store+cloud, sample, m[0])
		if min(store, cloud, sample) < 0 {
			alerts.add("库存回推异常", p.ID, p.Name, "核实库存流水及月末盘点")
			d.Pending++
		}
	}
	var batches []models.StocktakeBatch
	if err := tx.Preload("Items", func(q *gorm.DB) *gorm.DB { return q.Order("id") }).Where("created_at>=? AND created_at<?", start, end).Order("id").Find(&batches).Error; err != nil {
		return err
	}
	for _, b := range batches {
		for _, operator := range []*uint{b.OperatorID, b.CoOperatorID} {
			if operator == nil || b.Status == "terminated" {
				continue
			}
			id := *operator
			pair := progress[id]
			pair[1]++
			if b.Status == "completed" {
				pair[0]++
			}
			progress[id] = pair
		}
		for _, it := range b.Items {
			state := "未确认 · " + it.Status
			if it.Status == "applied" || it.Status == "approved" {
				state = "已确认 · 已应用"
			} else if it.Status == "rejected" {
				state = "已驳回 · 未调账"
			} else if b.Status == "terminated" {
				state = "已终止"
			} else {
				d.Pending++
				alerts.add("盘点待核", b.BatchNo, it.ProductName, state)
			}
			var diff any = "未填"
			if it.ActualStock != nil {
				diff = *it.ActualStock - it.ExpectedStock
			}
			operator := it.CounterName
			if operator == "" {
				operator = b.OperatorName
			}
			checks.add(b.BatchNo, it.ProductID, operator, diff, state, b.CreatedAt.Format(time.DateOnly))
		}
	}
	var records []models.StocktakeRecord
	if err := tx.Where("created_at>=? AND created_at<?", start, end).Order("id").Find(&records).Error; err != nil {
		return err
	}
	for _, v := range records {
		checks.add(fmt.Sprintf("记录 %d", v.ID), v.ProductID, "见盘点流水", v.Difference, "已入账", v.CreatedAt.Format(time.DateOnly))
	}
	return nil
}
