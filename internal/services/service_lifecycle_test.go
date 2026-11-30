package services

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestServiceLogBufferTrimAndCopy(t *testing.T) {
	var buf serviceLogBuffer
	for i := 0; i < serviceLogMaxEntries+5; i++ {
		buf.add("info", "msg")
	}
	got := buf.list()
	if len(got) != serviceLogMaxEntries {
		t.Fatalf("len=%d want %d (容量上限)", len(got), serviceLogMaxEntries)
	}
	if got[len(got)-1].Level != "info" || got[len(got)-1].Message != "msg" {
		t.Fatalf("最后一条内容异常: %+v", got[len(got)-1])
	}
	// list 返回副本：外部修改不得影响内部缓冲
	if len(got) > 0 {
		got[0].Message = "hacked"
	}
	if buf.list()[0].Message == "hacked" {
		t.Fatal("list() 应返回副本")
	}
	buf.clear()
	if len(buf.list()) != 0 {
		t.Fatal("clear 后应为空")
	}
}

func TestRunScheduleLoopStopsOnSignal(t *testing.T) {
	ticker := time.NewTicker(2 * time.Millisecond)
	stop := make(chan struct{})
	var count int32
	done := make(chan struct{})
	go func() {
		runScheduleLoop(ticker, stop, func() { atomic.AddInt32(&count, 1) })
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&count) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("定时循环未按预期执行")
		}
		time.Sleep(time.Millisecond)
	}
	stopScheduleTicker(ticker, stop)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("停止信号后定时循环未退出（goroutine 泄漏）")
	}
}

func TestStopScheduleTickerIdempotentAndNilSafe(t *testing.T) {
	stopScheduleTicker(nil, nil) // nil 安全

	ticker := time.NewTicker(time.Hour)
	stop := make(chan struct{})
	stopScheduleTicker(ticker, stop)
	stopScheduleTicker(ticker, stop) // 重复关闭不得 panic
	select {
	case <-stop:
	default:
		t.Fatal("stop 通道应已关闭")
	}
}
