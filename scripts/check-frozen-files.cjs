#!/usr/bin/env node
/**
 * 体积护栏：冻结超大文件的行数上限。
 *
 * 背景（2026-11-08 可维护性评估定稿）：以下文件是所有改动的必经之路、回归风险最高，
 * 已冻结体积 —— 只允许修 bug / 微调，新功能、新逻辑一律放到旁边的新文件：
 *   - 前端新逻辑 → src/composables/<功能名>/ 下的组合式函数
 *   - 后端新逻辑 → erp-backend/services/ 下新建 service 文件
 *
 * 如确需上调上限（例如刚完成一次有计划的拆分），请在此处显式修改 maxLines，
 * 并在提交说明里写明原因，禁止顺手加行。
 *
 * 接入点：
 *   - 部署脚本 build-deploy-router.ps1 步骤 0/6 强制执行（node 缺失时降级为警告）
 *   - 手动执行：npm run check:frozen
 */
'use strict';

const fs = require('fs');
const path = require('path');

const ROOT = path.resolve(__dirname, '..');

// maxLines = 冻结时的实际行数（wc -l 口径），只减不增
const FROZEN_FILES = [
  // 2556→2647（2026-12-11 审查建议批次，均为收单双端铁律/员工端必改项）：
  // UI-2 国补实时账务预览（computed 12 + 模板 8）、UI-6 今日待办条（脚本 36 + 模板 9）、
  // 运维3.3 空闲自动锁屏（24）。组件复用拆分另行专项计划
  { file: 'src/views/StaffTerminal.vue', maxLines: 2647, hint: '前端新逻辑放 src/composables/ 下组合式函数' },
  { file: 'src/views/ProductManage.vue', maxLines: 1687, hint: '前端新逻辑放 src/composables/ 下组合式函数' },
  // 2933→2945（2026-12-11 安全批次 M-3）：红冲国补核销拦截逻辑已按规范拆到
  // services/subsidy_guard.go，此处仅余调用 service 的错误处理样板 12 行
  { file: 'erp-backend/controllers/order_controller.go', maxLines: 2945, hint: '后端新逻辑放 erp-backend/services/ 下新建 service' },
];

function countLinesWcStyle(absPath) {
  // 与 wc -l 同口径：统计换行符个数
  const buf = fs.readFileSync(absPath);
  let count = 0;
  for (let i = 0; i < buf.length; i++) {
    if (buf[i] === 0x0a) count++;
  }
  return count;
}

let failed = false;
const rows = [];
for (const item of FROZEN_FILES) {
  const abs = path.join(ROOT, item.file);
  if (!fs.existsSync(abs)) {
    rows.push({ ...item, lines: null, status: '文件不存在？请核对路径' });
    failed = true;
    continue;
  }
  const lines = countLinesWcStyle(abs);
  const over = lines > item.maxLines;
  if (over) failed = true;
  rows.push({ ...item, lines, status: over ? `超限 +${lines - item.maxLines} 行` : 'OK' });
}

console.log('===== 体积护栏（冻结文件行数检查）=====');
for (const r of rows) {
  const linesText = r.lines === null ? '  ?' : String(r.lines).padStart(5);
  console.log(`  ${linesText} / ${String(r.maxLines).padEnd(5)}  ${r.status.padEnd(12)}  ${r.file}`);
  if (r.status !== 'OK' && r.lines !== null) {
    console.log(`             ↳ ${r.hint}`);
  }
}

if (failed) {
  console.log('');
  console.error('❌ 体积护栏拦截：冻结文件已超限。请把新逻辑拆到旁边的组合式函数 / service 文件，而不是继续往大文件里堆。');
  console.error('   （如已完成有计划的拆分需上调上限，请修改 scripts/check-frozen-files.cjs 并在提交说明中写明原因。）');
  process.exit(1);
}
console.log('');
console.log('✅ 体积护栏通过：所有冻结文件均在限额内。');
