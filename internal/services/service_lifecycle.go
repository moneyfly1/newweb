package services

import (
	"sync"
	"time"

	"cboard/v2/internal/utils"
)

// 后台任务服务的公共生命周期组件。
//
// 背景（review/05-deadcode.md B 节）：`GithubNodesService` 与 `ConfigUpdateService`
// 的日志缓冲（GetLogs/ClearLogs/addLog）、定时循环、停止信号处理几乎逐字相同，
// 维护时容易一边改一边漏。这里抽出通用实现，两个服务保留各自的状态字段与业务回调。

// serviceLogMaxEntries 单个后台任务服务保留的日志条数上限。
const serviceLogMaxEntries = 500

// serviceLogBuffer 通用后台任务日志缓冲（线程安全、容量上限 500、保留最新）。
type serviceLogBuffer struct {
	mu      sync.Mutex
	entries []LogEntry
}

func (b *serviceLogBuffer) add(level, message string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = append(b.entries, LogEntry{
		Time:    time.Now().Format(utils.LayoutDateTime),
		Message: message,
		Level:   level,
	})
	if len(b.entries) > serviceLogMaxEntries {
		b.entries = b.entries[len(b.entries)-serviceLogMaxEntries:]
	}
}

func (b *serviceLogBuffer) list() []LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	copied := make([]LogEntry, len(b.entries))
	copy(copied, b.entries)
	return copied
}

func (b *serviceLogBuffer) clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = make([]LogEntry, 0)
}

// runScheduleLoop 通用定时循环：ticker 每次触发调用 step；stop 关闭后退出。
// 调用方负责在启动前创建 ticker/stop 并置位 scheduled 状态。
func runScheduleLoop(ticker *time.Ticker, stop <-chan struct{}, step func()) {
	if ticker == nil {
		return
	}
	for {
		select {
		case <-ticker.C:
			step()
		case <-stop:
			return
		}
	}
}

// stopScheduleTicker 停止定时器并关闭停止信号（幂等；nil 安全）。
func stopScheduleTicker(ticker *time.Ticker, stop chan struct{}) {
	if ticker != nil {
		ticker.Stop()
	}
	if stop != nil {
		select {
		case <-stop:
			// 已关闭
		default:
			close(stop)
		}
	}
}
