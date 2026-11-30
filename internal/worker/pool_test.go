package worker

import (
	"testing"
	"time"
)

// 任务 panic 不能杀死进程，也不能卡住 worker 名额（P2-3）。
func TestSubmitRecoversTaskPanic(t *testing.T) {
	p := NewPool(1)
	if err := p.Submit(func() { panic("boom") }); err != nil {
		t.Fatalf("submit panic task: %v", err)
	}
	done := make(chan struct{})
	// panic 任务的 recover 是异步的：等待 worker 名额释放后再提交后续任务
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := p.Submit(func() { close(done) })
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("submit follow-up task: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker slot not released after panic; follow-up task never ran")
	}
	p.Wait()
}

// 池满时 Submit 必须立即返回错误，而不是阻塞调用方（HTTP handler 线程）。
func TestSubmitReturnsErrPoolFullInsteadOfBlocking(t *testing.T) {
	p := NewPool(1)
	block := make(chan struct{})
	if err := p.Submit(func() { <-block }); err != nil {
		t.Fatalf("submit first: %v", err)
	}

	returned := make(chan error, 1)
	go func() { returned <- p.Submit(func() {}) }()
	select {
	case err := <-returned:
		if err != ErrPoolFull {
			t.Fatalf("err=%v want ErrPoolFull", err)
		}
	case <-time.After(2 * time.Second):
		close(block)
		t.Fatal("Submit blocked when pool was full")
	}
	close(block)
	p.Wait()
}

func TestNewPoolNonPositiveSizeFallsBack(t *testing.T) {
	p := NewPool(0)
	if err := p.Submit(func() {}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	p.Wait()
}
