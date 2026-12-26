import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

const orderSource = await readFile(new URL('./OrderManage.vue', import.meta.url), 'utf8')
const payrollSource = await readFile(new URL('../components/employee/PayrollWorkspace.vue', import.meta.url), 'utf8')

test('order history sends a committed date range on desktop and mobile and retains the whole-month shortcut', () => {
  assert.equal(orderSource.match(/<PeriodSelect .*@apply="applyRange"/g)?.length, 2)
  assert.match(orderSource, /params.start_date = selectedRange.value\[0\]/)
  assert.match(orderSource, /params.end_date = selectedRange.value\[1\]/)
  assert.doesNotMatch(orderSource, /type="daterange"/)
  assert.match(orderSource, /startOf\('month'\)\.format\('YYYY-MM-DD'\)/)
  assert.match(orderSource, /endOf\('month'\)\.format\('YYYY-MM-DD'\)/)
})

test('order history exposes deleted-employee follow-up filter to list and export queries', () => {
  assert.match(orderSource, /label: '已删除员工待跟进', value: 'deleted_employee_todo'/)
  assert.match(orderSource, /deleted_employee_followup: activeTab\.value === 'deleted_employee_todo' \? '1' : ''/)
})

test('payroll summary separates personal and chamber commissions', () => {
  assert.match(payrollSource, /total\.personalCommission[\s\S]*?row\.personal_commission/)
  assert.match(payrollSource, /total\.chamberCommission[\s\S]*?row\.chamber_commission/)
  assert.match(payrollSource, />个人提成合计</)
  assert.match(payrollSource, />商会提成合计</)
})
