#requires -Version 5.1
<#
.SYNOPSIS
  生产库增量同步辅助工具：锚点比对 + 同步 SQL 草稿生成。

.DESCRIPTION
  遵守同步方向铁律：生产库是真实数据源，本工具只做【只读比对】与【生成草稿】，
  绝不自动向生产写入任何数据；同步 SQL 必须人工审核后手工执行。

  用法（在仓库任意位置执行）：
    scripts\sync-anchor.cmd                       # 默认 anchor 模式：本地 vs 生产 锚点比对
    scripts\sync-anchor.cmd anchor                # 同上
    scripts\sync-anchor.cmd tpl                   # 生成 output\sync-prod-<日期>.sql 同步草稿
    scripts\sync-anchor.cmd tpl -SqlFile X.sql    # 指定草稿输出路径

  anchor 模式比对内容（两侧均只读 SELECT）：
    - 资金账户余额（id 1/2/3/4/7）
    - financial_logs 流水链尾部 5 条（id/account/amount/balance_after/related_no）
    - 流水总条数与最大 id（两侧行数差异 = 待同步量的粗略信号）

.PARAMETER Mode
  anchor（默认，比对锚点）或 tpl（生成同步 SQL 草稿）。

.PARAMETER SqlFile
  tpl 模式输出路径，默认 output\sync-prod-<yyyyMMdd>.sql。
#>
[CmdletBinding()]
param(
  [string]$Mode,
  [string]$SqlFile
)

$ErrorActionPreference = "Continue"
try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch { }

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$RouterIp = "192.168.5.22"
$RouterUser = "root"
$RemoteDir = "/mnt/opt/docker/install"
$ProdDbContainer = "gubuy-erp-db"      # 生产 mariadb:10.6 容器
$LocalDbContainer = "gubuy-erp-db"     # 本地 MySQL8 容器（127.0.0.1:3307）
$LocalDbName = "erp_db"
$DbRootPass = "rootpassword"           # 两侧数据库 root 密码一致（compose 默认）
# plink 主机指纹（软路由 dropbear，两个 key 全带上）
$HostKeys = @(
  "e4:8f:b6:ff:42:b7:27:ca:44:18:e1:e5:7e:e6:11:20",
  "38:cd:00:d4:aa:18:36:cd:e5:b2:d3:6e:a3:b9:3c:e6"
)

function Write-Step { param([string]$m) Write-Host ""; Write-Host "==> $m" -ForegroundColor Cyan }
function Write-Info { param([string]$m) Write-Host $m }
function Write-WarnMsg { param([string]$m) Write-Host "WARN: $m" -ForegroundColor Yellow }
function Write-Fail { param([string]$m) Write-Host ""; Write-Host "ERROR: $m" -ForegroundColor Red; exit 1 }

# ---------- SSH 传输：优先 OpenSSH（已装公钥免密），缺位时回退 plink ----------
$script:SshKind = $null
$script:SshExe = $null
$script:PlinkExe = $null
$script:PassPlain = $null

function Initialize-Transport {
  $ssh = Get-Command ssh.exe -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($ssh) {
    # 公钥已装到软路由 /etc/dropbear/authorized_keys，验证一次可达性
    $probe = & $ssh.Source -o ConnectTimeout=5 -o BatchMode=yes -o StrictHostKeyChecking=accept-new "$RouterUser@$RouterIp" "echo ok" 2>$null
    if ("$probe".Trim() -eq "ok") {
      $script:SshKind = "ssh"; $script:SshExe = $ssh.Source
      Write-Info "SSH 传输：OpenSSH 免密公钥"
      return
    }
    Write-WarnMsg "OpenSSH 免密不可达，回退 plink。"
  }
  $plink = Get-Command plink.exe -ErrorAction SilentlyContinue | Select-Object -First 1
  if (-not $plink) {
    $plink = Get-ChildItem "$env:ProgramFiles\PuTTY\plink.exe", "${env:ProgramFiles(x86)}\PuTTY\plink.exe" -ErrorAction SilentlyContinue | Select-Object -First 1
  }
  if ($plink) { $script:PlinkExe = $plink.Source }
  $passFile = Join-Path $PSScriptRoot ".router-pass.clixml"
  if (-not ($script:PlinkExe)) { Write-Fail "未找到 ssh 或 plink，无法连接软路由。" }
  if (Test-Path $passFile) {
    try {
      $sec = Get-Content $passFile -Raw | ConvertTo-SecureString -ErrorAction Stop
      $script:PassPlain = [System.Net.NetworkCredential]::new('', $sec).Password
    } catch { Write-WarnMsg "DPAPI 密码档解密失败，plink 将无法免交互。" }
  }
  $script:SshKind = "plink"
  Write-Info "SSH 传输：plink（密码档 $(if ($script:PassPlain) { '可用' } else { '缺失' })）"
}

# 远端执行：PS 5.1 会剥掉传给原生命令的内嵌双引号，统一 base64 + openssl 解码（与部署脚本同一方案）
function Invoke-Router {
  param([string]$Script, [switch]$Capture)
  $b64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Script))
  $wrapped = "echo $b64 | openssl enc -d -base64 -A | sh"
  if ($script:SshKind -eq "ssh") {
    if ($Capture) { return (& $script:SshExe -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new "$RouterUser@$RouterIp" $wrapped 2>$null) }
    & $script:SshExe -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new "$RouterUser@$RouterIp" $wrapped | Out-Host
    return $LASTEXITCODE
  }
  $args = @("-batch", "-ssh", "-P", "22")
  foreach ($fp in $HostKeys) { $args += @("-hostkey", $fp) }
  if ($script:PassPlain) { $args += @("-pw", $script:PassPlain) }
  $args += @("$RouterUser@$RouterIp", $wrapped)
  if ($Capture) { return (& $script:PlinkExe $args 2>$null) }
  & $script:PlinkExe $args | Out-Host
  return $LASTEXITCODE
}

# ---------- 数据库查询（只读 SELECT） ----------
# 返回行数组；每行字段以制表符分隔
function Invoke-LocalDb {
  param([string]$Sql)
  $out = & docker exec $LocalDbContainer mysql -uroot "-p$DbRootPass" --default-character-set=utf8mb4 $LocalDbName --batch --skip-column-names -e $Sql 2>$null
  if ($LASTEXITCODE -ne 0) { Write-Fail "本地数据库查询失败（容器 $LocalDbContainer 是否在运行？需先启动 Docker Desktop）。" }
  return @($out | Where-Object { "$_" -ne "" })
}

function Invoke-ProdDb {
  param([string]$Sql)
  $escaped = $Sql -replace '"', '\"'
  $inner = "docker exec $ProdDbContainer mariadb -uroot -p$DbRootPass --default-character-set=utf8mb4 erp_db --batch --skip-column-names -e `"$escaped`""
  $out = Invoke-Router -Script $inner -Capture
  if ($LASTEXITCODE -ne 0) { Write-Fail "生产数据库查询失败（SSH 或容器异常）。" }
  return @($out | Where-Object { "$_" -ne "" })
}

# ---------- anchor 模式 ----------
function Invoke-AnchorCompare {
  Write-Step "锚点比对（本地 vs 生产，只读）"
  $mismatch = 0

  # 1) 资金账户余额
  $sqlAccounts = "SELECT id, name, balance FROM accounts WHERE id IN (1,2,3,4,7) ORDER BY id;"
  $local = Invoke-LocalDb $sqlAccounts
  $prod  = Invoke-ProdDb  $sqlAccounts
  Write-Host ""
  Write-Host "[资金账户余额]" -ForegroundColor White
  $localMap = @{}
  foreach ($l in $local) { $f = "$l" -split "`t"; $localMap[$f[0]] = $l }
  foreach ($p in $prod) {
    $f = "$p" -split "`t"
    if ("$($localMap[$f[0]])" -eq "$p") {
      Write-Host ("  ID{0}  {1}" -f $f[0], ($f[1..($f.Count-1)] -join " | ")) -ForegroundColor DarkGray
      Write-Host ("        一致：{0}" -f $p) -ForegroundColor Green
    } else {
      $mismatch++
      Write-Host ("        不一致  生产：{0}" -f $p) -ForegroundColor Yellow
      Write-Host ("                本地：{0}" -f $localMap[$f[0]]) -ForegroundColor Yellow
    }
  }

  # 2) financial_logs 链尾 5 条 + 总数
  $sqlTail = "SELECT id, account_id, amount, balance_after, related_no FROM financial_logs ORDER BY id DESC LIMIT 5;"
  $localTail = Invoke-LocalDb $sqlTail
  $prodTail  = Invoke-ProdDb  $sqlTail
  $localCount = (Invoke-LocalDb "SELECT COUNT(*), COALESCE(MAX(id),0) FROM financial_logs;")
  $prodCount  = (Invoke-ProdDb  "SELECT COUNT(*), COALESCE(MAX(id),0) FROM financial_logs;")
  Write-Host ""
  Write-Host ("[流水总数 / 最大ID]  生产：{0}   本地：{1}" -f ($prodCount -join " / "), ($localCount -join " / "))
  Write-Host "[financial_logs 链尾 5 条（新→旧）]" -ForegroundColor White
  $fmtRow = { param($row) ((("$row" -split "`t") -join " | ")) }
  for ($i = 0; $i -lt [Math]::Max($prodTail.Count, $localTail.Count); $i++) {
    $p = if ($i -lt $prodTail.Count) { & $fmtRow $prodTail[$i] } else { "<无>" }
    $l = if ($i -lt $localTail.Count) { & $fmtRow $localTail[$i] } else { "<无>" }
    if ("$($prodTail[$i])" -eq "$($localTail[$i])") {
      Write-Host ("  一致 {0}" -f $p) -ForegroundColor Green
    } else {
      $mismatch++
      Write-Host ("  差异  生产：{0}" -f $p) -ForegroundColor Yellow
      Write-Host ("        本地：{0}" -f $l) -ForegroundColor Yellow
    }
  }

  Write-Host ""
  Write-Host ""
  if ($mismatch -eq 0) {
    Write-Host "结论：全部锚点一致，两侧链尾无漂移。" -ForegroundColor Green
  } else {
    Write-Host ("结论：{0} 处不一致 —— 属正常「待同步差异」信号，逐项核对银行流水后再生成/执行同步 SQL（tpl 模式）。" -f $mismatch) -ForegroundColor Yellow
  }
}

# ---------- tpl 模式：生成同步 SQL 草稿 ----------
function New-SyncTemplate {
  if (-not $SqlFile) { $SqlFile = Join-Path $RepoRoot ("output\sync-prod-{0}.sql" -f (Get-Date -Format "yyyyMMdd")) }
  $dir = Split-Path -Parent $SqlFile
  if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }

  $tpl = @"
-- 生产同步草稿（由 scripts\sync-anchor.ps1 生成于 $(Get-Date -Format "yyyy-MM-dd HH:mm")）
-- 执行前必读（铁律）：
--   1) 先跑 scripts\sync-anchor.cmd anchor 核对锚点，与本文件注释中的假设逐项一致才可执行
--   2) 生产全库备份：/mnt/opt/docker/install/db-backups/
--   3) 本文件只改差额，绝不全库覆盖；跨环境【禁用裸 id】，一律 related_no + amount + category + account_id 组合锚定
--   4) 单事务执行，成功后跑双重校验：净额=余额 + balance_after 逐条相接
-- 使用方法：把各段 <占位符> 替换为实际值，去掉行首注释后逐段执行

START TRANSACTION;

-- [1] 修改已有流水（改金额必须同步修正其后所有流水的 balance_after）
-- UPDATE erp_db.financial_logs SET
--   amount = <新金额>, balance_after = <新记账后余额>,
--   remark = CONCAT(remark, '；<修改理由与核验依据>')
-- WHERE related_no = '<EXP/PAY号>' AND amount = <旧金额> AND balance_after = <旧余额> AND account_id = <账户>;

-- [2] 新增流水（幂等：client_request_id 全库唯一 + NOT EXISTS 防重；禁裸 id）
-- INSERT INTO erp_db.financial_logs
--   (account_id, flow_type, category, amount, balance_after, related_no, remark, counterparty, source_type, client_request_id, created_at)
-- SELECT <账户id>, <flow_type>, '<类别>', <金额>, <记账后余额>, '<EXP/PAY号>',
--        '<备注：业务背景+核验依据>', '<对手方>', 'manual', 'manual-<yyyyMMdd>-<唯一后缀>', '<记账时间>'
-- FROM DUAL
-- WHERE NOT EXISTS (SELECT 1 FROM erp_db.financial_logs WHERE client_request_id = 'manual-<yyyyMMdd>-<唯一后缀>');

-- [3] 受影响流水之后的 balance_after 补差（锚点：id 列表先在生产核对存在）
-- UPDATE erp_db.financial_logs SET balance_after = balance_after + <差额> WHERE id IN (<id列表>) AND account_id = <账户>;

-- [4] 账户余额修正（带旧值锚点防误伤）
-- UPDATE erp_db.accounts SET balance = balance + <差额> WHERE id = <账户> AND balance = <旧余额>;

-- [5] 操作历史快照（可追溯，必写）
-- INSERT INTO erp_db.operation_histories (username, title, method, path, changes, created_at)
-- VALUES ('system_repair', '<本次同步一句话说明>', 'POST', '/api/finance/logs',
--         '{"date":"<日期>","items":[<逐项明细>],"backup":"<备份文件名>"}', NOW());

COMMIT;
"@
  [System.IO.File]::WriteAllText($SqlFile, $tpl, (New-Object System.Text.UTF8Encoding($false)))
  Write-Info "同步 SQL 草稿已生成：$SqlFile"
  Write-Info "请人工审核填充后，先备份生产、核对锚点，再单事务执行。"
}

# ================= 主流程 =================
Push-Location $RepoRoot
try {
  if (-not $Mode) { $Mode = "anchor" }
  $Mode = $Mode.Trim().ToLowerInvariant()
  if (@('anchor', 'tpl') -notcontains $Mode) { Write-Fail "Mode 仅支持 anchor 或 tpl（当前：$Mode）" }

  foreach ($c in @('docker', 'ssh')) {
    if (-not (Get-Command $c -ErrorAction SilentlyContinue)) { Write-WarnMsg "未找到命令 $c（$Mode 模式可能需要它）。" }
  }

  if ($Mode -eq "anchor") {
    Initialize-Transport
    Invoke-AnchorCompare
  } else {
    New-SyncTemplate
  }
} finally {
  Pop-Location
}
