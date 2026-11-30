package worker

import (
	"errors"
	"log"
	"sync"
)

// ErrPoolFull 池内并发任务已达上限：任务未被提交。
// 调用方应降级处理（跳过非关键异步工作），而不是阻塞 HTTP 请求线程。
var ErrPoolFull = errors.New("worker pool full")

// Pool Goroutine 池，限制并发数量
type Pool struct {
	workers chan struct{}
	wg      sync.WaitGroup
}

// NewPool 创建指定大小的 Goroutine 池
func NewPool(size int) *Pool {
	if size <= 0 {
		size = 1
	}
	return &Pool{
		workers: make(chan struct{}, size),
	}
}

// Submit 提交任务到池中执行。
//
// 两个安全约束（review/01-backend.md P2-3）：
//  1. 池满时**不阻塞**调用方（可能是 HTTP handler 线程），立即返回 ErrPoolFull；
//  2. goroutine 内 recover 任务 panic，避免单个后台任务 panic 杀死整个进程
//     （未捕获 panic 的 goroutine 会让 Go 进程直接退出）。
func (p *Pool) Submit(task func()) error {
	select {
	case p.workers <- struct{}{}: // 抢到 worker
	default:
		return ErrPoolFull
	}
	p.wg.Add(1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[worker] 后台任务 panic 已恢复: %v", r)
			}
			<-p.workers // 释放 worker
			p.wg.Done()
		}()
		task()
	}()
	return nil
}

// Wait 等待所有任务完成
func (p *Pool) Wait() {
	p.wg.Wait()
}

// 全局 worker 池
var (
	defaultPool *Pool
	once        sync.Once
)

// GetDefaultPool 获取默认的 worker 池（100 个并发）
func GetDefaultPool() *Pool {
	once.Do(func() {
		defaultPool = NewPool(100)
	})
	return defaultPool
}
