@echo off
rem 生产库同步辅助：锚点比对 / 同步 SQL 草稿（见 scripts\sync-anchor.ps1）
rem 用法：sync-anchor.cmd [anchor|tpl] [-SqlFile X.sql]
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0sync-anchor.ps1" %*
