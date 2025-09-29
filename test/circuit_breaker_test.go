package test

import (
	"fmt"
	"testing"
	"time"
)

const (
	// 默认配置
	DefaultFailLimit = 3
	DefaultCooldown  = time.Second * 5
)

type CircuitBreaker struct {
	state     State
	failLimit int           // 全局配置，不再从 state 拿
	cooldown  time.Duration // 全局 cooldown 配置
}

func NewCircuitBreaker(failLimit int, cooldown time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		failLimit: failLimit,
		cooldown:  cooldown,
		state: &CloserdState{
			FailLimit: failLimit,
			FailCount: 0,
		},
	}
}

func (cb *CircuitBreaker) Call(f func() error) error {
	return cb.state.Call(cb, f)
}

type State interface {
	Call(cb *CircuitBreaker, fn func() error) error
	Name() string
}

// -------- Closed State --------
type CloserdState struct {
	FailCount int
	FailLimit int
}

func (s *CloserdState) Call(cb *CircuitBreaker, fn func() error) error {
	err := fn()
	if err != nil {
		s.FailCount++
		if s.FailCount >= s.FailLimit {
			fmt.Println("fail, back to open")
			cb.state = &OpenState{
				openAt:   time.Now(),
				cooldown: cb.cooldown,
			}
		}
	} else {
		// 成功就重置计数
		s.FailCount = 0
	}
	return err
}
func (s *CloserdState) Name() string {
	return "closed"
}

// -------- Open State --------
type OpenState struct {
	openAt   time.Time
	cooldown time.Duration
}

func (s *OpenState) Call(cb *CircuitBreaker, fn func() error) error {
	// 如果冷却期过了，进入 HalfOpen 状态
	if time.Since(s.openAt) > s.cooldown {
		cb.state = &HalfOpenState{
			failCount: 0,
			failLimit: cb.failLimit / 2, // 半开的失败阈值更小
		}
		fmt.Println("open is back to half-open")
		return cb.state.Call(cb, fn) // 用 HalfOpenState 的逻辑来处理这次调用
	}
	return fmt.Errorf("circuit is open")
}
func (s *OpenState) Name() string {
	return "open"
}

// -------- HalfOpen State --------
type HalfOpenState struct {
	failCount int
	failLimit int
}

func (s *HalfOpenState) Call(cb *CircuitBreaker, fn func() error) error {
	err := fn()
	if err != nil {
		s.failCount++
		// 一旦超过限制，就回到 Open
		if s.failCount >= s.failLimit {
			cb.state = &OpenState{
				openAt:   time.Now(),
				cooldown: cb.cooldown,
			}
			fmt.Println("half-open fail, back to open")
		}
	} else {
		// 成功 → 回到 Closed，恢复正常阈值
		cb.state = &CloserdState{
			FailCount: 0,
			FailLimit: cb.failLimit,
		}
		fmt.Println("half-open success, back to closed")
	}
	return err
}
func (s *HalfOpenState) Name() string {
	return "half-open"
}
func TestCiruitBreaker(t *testing.T) {
	cb := NewCircuitBreaker(3, time.Second*1)
	successCnt := 0
	for i := 0; i <= 3; i++ {
		cb.Call(func() error {
			fmt.Println("calling")
			successCnt++
			return fmt.Errorf("error")
		})
	}
	err := cb.Call(func() error {
		fmt.Println("calling")
		successCnt++
		return nil
	})
	if err != nil {
		fmt.Println(err)
	}
	time.Sleep(time.Second * 1)
	cb.Call(func() error {
		fmt.Println("calling")
		successCnt++
		return nil
	})
	cb.Call(func() error {
		fmt.Println("calling")
		successCnt++
		return nil

	})
	fmt.Printf("successCnt: %d", successCnt)

}
