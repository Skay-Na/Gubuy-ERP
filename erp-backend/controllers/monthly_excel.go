package controllers

import (
	"erp-backend/models"
	"fmt"
	"github.com/xuri/excelize/v2"
	"strings"
	"time"
)

const monthHome = "经营报告"

type monthlyBook struct {
	*excelize.File
	err error
}

func (b *monthlyBook) check(err error) {
	if b.err == nil {
		b.err = err
	}
}
func (b *monthlyBook) style(bg, fg string, size float64, money bool) int {
	st := &excelize.Style{Font: &excelize.Font{Family: "Microsoft YaHei", Size: size, Color: fg, Bold: size >= 11}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{bg}}, Alignment: &excelize.Alignment{Vertical: "center", Horizontal: "center", WrapText: true}}
	if money {
		st.NumFmt = 4
	}
	i, e := b.NewStyle(st)
	b.check(e)
	return i
}
func (b *monthlyBook) box(s, from, to string, v any, style int) {
	if from != to {
		b.check(b.MergeCell(s, from, to))
	}
	b.check(b.SetCellValue(s, from, v))
	b.check(b.SetCellStyle(s, from, to, style))
}
func (b *monthlyBook) link(s, ref, to string) {
	b.check(b.SetCellHyperLink(s, ref, "'"+to+"'!A1", "Location"))
}
func buildMonthlyExcel(d *monthData, r models.MonthlyReport, now time.Time) ([]byte, error) {
	b := monthlyBook{File: excelize.NewFile()}
	defer b.Close()
	const purple = "793AF5"
	const ink = "202344"
	b.check(b.SetSheetName("Sheet1", monthHome))
	title := b.style(purple, "FFFFFF", 16, false)
	band := b.style("EFECFF", purple, 11, false)
	label := b.style("F5F8FF", ink, 10, false)
	header := b.style("40376D", "FFFFFF", 11, false)
	light := b.style("FFFFFF", ink, 10, false)
	warn := b.style("FFF1CF", "883607", 11, false)
	number := b.style("F0FAF7", "075D50", 11, true)
	version := fmt.Sprintf("预结算 V%d · 未确认", r.Version)
	if r.Confirmed {
		version = fmt.Sprintf("正式版 V%d · 已核对", r.Version)
	}
	cutoff, _ := time.ParseInLocation("2006-01", d.Month, reportZone)
	end := cutoff.AddDate(0, 1, 0).Add(-time.Second)
	notes := monthSheet{Name: "口径与版本", Header: []string{"项目", "数值或状态", "说明"}}
	notes.add("统计截止", end.Format(time.DateTime), "北京时间，按自然月统计。订单及盘点状态取生成时可见记录。")
	notes.add("生成时间", now.In(reportZone).Format(time.DateTime), version+" · "+r.Actor)
	notes.add("销售额", workspaceRound(d.Sales), "当月正常零售订单总额减优惠，不含独立工程合同。取消和红冲订单不计。")
	notes.add("销售毛利", workspaceRound(d.Gross), "销售额扣历史商品成本、配送、安装、推荐、提成、以旧换新和国补单开票成本。国补单客户应付合计乘 4% 后取分。")
	notes.add("商品毛差", "折前", "分类按生成时商品资料。品类榜不含赠品，折前销售减商品成本未分摊订单费用，不等同销售毛利。")
	notes.add("客户净实收", workspaceRound(d.Paid), "资金账户有关联单号的销售货款及预付定金，减退还定金、订单取消退款和订单红冲。按发生日，含往期单。")
	notes.add("经营开销", workspaceRound(d.Expense), "经营开销台账支出，不含工资。其他 Expense 记录不重复计入。")
	notes.add("实发工资", workspaceRound(d.Salary), "取工资台账所属月，沿用前后三个月检索和旧单日期回退。不是应发工资。")
	notes.add("经营利润", d.profit(), "按财务真实利润口径扣经营开销和已登记工资。未发工资及其他未登记成本未扣除。")
	notes.add("现金净变化", workspaceRound(d.Cash), "非台账账户的收入减支出。含退款与成对冲销，排除内部划转和校准。")
	notes.add("待收款", "生成时余额", "截至期末开出的有效订单，客户应付减已付定金，国补应收减逐单已核销。非历史时点余额。")
	notes.add("库存", "回推估计", "现有库存减期末之后逐仓变动，依赖流水完整性。盘点批次与入账记录可能重叠，不可相加。")
	notes.add("资料缺项", "未提供", "供应商应付、跟进转化和未分配盘点任务暂缺可靠来源，不按零统计。")
	notes.add("员工表现", "按归属员工", "盘点按当月创建批次的操作人统计，剔除终止批次。应发工资来自工资月报，含离职快照，不代表已发放。")
	sheets := append(d.Sheets, &notes)
	for i, s := range sheets {
		_, err := b.NewSheet(s.Name)
		b.check(err)
		last, _ := excelize.ColumnNumberToName(len(s.Header))
		b.check(b.SetColWidth(s.Name, "A", last, 23))
		b.check(b.SetColWidth(s.Name, "A", "A", 29))
		if s.Name == notes.Name {
			b.check(b.SetColWidth(s.Name, "C", "C", 85))
			b.check(b.SetColWidth(s.Name, "B", "B", 29))
		}
		if s.Name == "商品销售" {
			b.check(b.SetColWidth(s.Name, "D", "D", 42))
		}
		b.box(s.Name, "A1", "A1", "‹ 返回经营报告", band)
		b.link(s.Name, "A1", monthHome)
		b.box(s.Name, "B1", last+"1", d.Month+"  ·  "+s.Name+"  /  "+version, header)
		b.check(b.SetRowHeight(s.Name, 1, 32))
		b.check(b.SetRowHeight(s.Name, 2, 28))
		b.check(b.SetSheetRow(s.Name, "A2", &s.Header))
		b.check(b.SetCellStyle(s.Name, "A2", last+"2", band))
		for j, values := range s.Rows {
			n := j + 3
			pos := fmt.Sprintf("A%d", n)
			b.check(b.SetSheetRow(s.Name, pos, &values))
			style := light
			if j%2 == 0 {
				style = label
			}
			b.check(b.SetCellStyle(s.Name, pos, fmt.Sprintf("%s%d", last, n), style))
			b.check(b.SetRowHeight(s.Name, n, 42))
		}
		if len(s.Rows) == 0 {
			b.box(s.Name, "A3", last+"3", "本月无记录", label)
		} else {
			b.check(b.AutoFilter(s.Name, fmt.Sprintf("A2:%s%d", last, len(s.Rows)+2), nil))
		}
		b.check(b.SetPanes(s.Name, &excelize.Panes{Freeze: true, YSplit: 2, TopLeftCell: "A3", ActivePane: "bottomLeft"}))
		x := i % 4 * 3
		y := 27 + i/4
		start := fmt.Sprintf("%c%d", 'A'+x, y)
		b.box(monthHome, start, fmt.Sprintf("%c%d", 'C'+x, y), s.Name+"  ›", band)
		b.link(monthHome, start, s.Name)
	}
	const home = monthHome
	b.check(b.SetColWidth(home, "A", "L", 12.8))
	for i := 1; i <= 31; i++ {
		b.check(b.SetRowHeight(home, i, 24))
	}
	box := func(from, to string, v any, style int) { b.box(home, from, to, v, style) }
	box("A1", "L2", "美的智慧家     /     "+d.Month+" 经营月报     ·     "+version, title)
	comparison := "上月无可比销售额"
	if d.Previous > 0 {
		comparison = fmt.Sprintf("销售环比 %+.1f%%", 100*(d.Sales/d.Previous-1))
	}
	box("A3", "L3", fmt.Sprintf("北京时间截至 %s   ｜   成交 %d 单   ｜   %s   ｜   金额单位：元", end.Format(time.DateTime), d.Count, comparison), label)
	profit := "预计经营利润"
	if r.Confirmed {
		profit = "已核对经营利润"
	}
	for i, c := range []struct {
		name, bg, fg string
		value        float64
	}{
		{"销售额", "276BF2", "FFFFFF", d.Sales}, {"客户净实收", "5BE2B4", "064135", d.Paid}, {profit, "FF805D", "551E0D", d.profit()}, {"待收款 · 生成时", "FFDF3D", "503600", d.Due + d.Sub},
	} {
		x := string(rune('A' + i*3))
		y := string(rune('C' + i*3))
		box(x+"5", y+"5", c.name, b.style(c.bg, c.fg, 12, false))
		box(x+"6", y+"7", workspaceRound(c.value), b.style(c.bg, c.fg, 19, true))
	}
	box("A8", "L8", fmt.Sprintf("销售毛利 %.2f       经营开销 %.2f       实发工资 %.2f       现金净变化 %.2f", d.Gross, d.Expense, d.Salary, d.Cash), label)
	box("A10", "H10", "01    每日经营趋势", band)
	box("I10", "L10", "02    本月重点关注", band)
	for i, s := range []string{fmt.Sprintf("客户尾款    %.2f 元", d.Due), fmt.Sprintf("国补待核销    %.2f 元", d.Sub), fmt.Sprintf("待核库存及盘点    %d 项", d.Pending), fmt.Sprintf("缺失成本或商品    %d 项", d.Missing)} {
		box(fmt.Sprintf("I%d", 11+i*2), fmt.Sprintf("L%d", 12+i*2), s, warn)
	}
	chart := excelize.Chart{Type: excelize.Line, Dimension: excelize.ChartDimension{Width: 655, Height: 245}, Legend: excelize.ChartLegend{Position: "bottom"}}
	for i, col := range []string{"B", "C"} {
		chart.Series = append(chart.Series, excelize.ChartSeries{Name: "'每日趋势'!$" + col + "$2", Categories: fmt.Sprintf("'每日趋势'!$A$3:$A$%d", end.Day()+2), Values: fmt.Sprintf("'每日趋势'!$%s$3:$%s$%d", col, col, end.Day()+2), Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{[]string{"276BF2", "008467"}[i]}}, Line: excelize.ChartLine{Width: 2}})
	}
	b.check(b.AddChart(home, "A11", &chart))
	box("A20", "F20", "03    员工表现  /  成交单数与销售额", band)
	box("G20", "L20", "04    畅销品类  /  销量与折前金额", band)
	for i, name := range []string{"员工表现", "畅销品类"} {
		for _, s := range sheets {
			if s.Name != name {
				continue
			}
			x := i * 6
			if len(s.Rows) == 0 {
				box(fmt.Sprintf("%c21", 'A'+x), fmt.Sprintf("%c21", 'F'+x), "本月无记录", label)
			}
			for j, v := range s.Rows[:min(4, len(s.Rows))] {
				n := 21 + j
				box(fmt.Sprintf("%c%d", 'A'+x, n), fmt.Sprintf("%c%d", 'C'+x, n), v[0], label)
				pos := fmt.Sprintf("%c%d", 'D'+x, n)
				box(pos, pos, v[1], light)
				box(fmt.Sprintf("%c%d", 'E'+x, n), fmt.Sprintf("%c%d", 'F'+x, n), v[2], number)
			}
		}
	}
	box("A26", "L26", "05    月末核验与明细导航    /    "+version+"    ·    点击下方查看原始记录", header)
	note := "库存按流水回推。跟进转化、供应商应付暂缺来源。余额以生成时为准，详见口径与版本。"
	if d.Missing > 0 {
		note = "成本或商品行缺失，利润可能高估，暂不可确认。" + note
	}
	box("A31", "L31", strings.TrimSpace(note), warn)
	if b.err != nil {
		return nil, b.err
	}
	buf, err := b.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
