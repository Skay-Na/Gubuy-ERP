package utils

import (
	"sync"
	"time"
)

// 登录防爆破限流器（进程内存版，单实例部署足够）
// 规则：同一 key（IP+场景）在 15 分钟窗口内失败 ≥10 次，则锁定至窗口结束；成功登录后清零。

const (
	loginMaxFailures   = 10
	loginWindow        = 15 * time.Minute
)

type loginFailure struct {
	count    int
	windowAt time.Time
	lockedAt time.Time // 窗口内第 10 次失败的时间，作为锁定起点
}

var (
	loginMu       sync.Mutex
	loginFailures = make(map[string]*loginFailure)
)

// LoginAllowed 返回该 key 当前是否允许尝试登录
func LoginAllowed(key string) bool {
	loginMu.Lock()
	defer loginMu.Unlock()

	f, ok := loginFailures[key]
	if !ok {
		return true
	}
	// 窗口过期则重置
	if time.Since(f.windowAt) > loginWindow {
		delete(loginFailures, key)
		return true
	}
	if f.count >= loginMaxFailures {
		return false
	}
	return true
}

// RecordLoginFailure 记录一次登录失败
func RecordLoginFailure(key string) {
	loginMu.Lock()
	defer loginMu.Unlock()

	now := time.Now()
	f, ok := loginFailures[key]
	if !ok || now.Sub(f.windowAt) > loginWindow {
		loginFailures[key] = &loginFailure{count: 1, windowAt: now, lockedAt: now}
		return
	}
	f.count++
	if f.count >= loginMaxFailures {
		f.lockedAt = now
	}
}

// ResetLoginFailures 登录成功后清零
func ResetLoginFailures(key string) {
	loginMu.Lock()
	defer loginMu.Unlock()
	delete(loginFailures, key)
}

// LoginLockedRemainSeconds 返回剩余锁定秒数（供错误提示），未锁定返回 0
func LoginLockedRemainSeconds(key string) int {
	loginMu.Lock()
	defer loginMu.Unlock()

	f, ok := loginFailures[key]
	if !ok {
		return 0
	}
	if f.count < loginMaxFailures {
		return 0
	}
	remain := loginWindow - time.Since(f.lockedAt)
	if remain <= 0 {
		return 0
	}
	return int(remain.Seconds())
}
