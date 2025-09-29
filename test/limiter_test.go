package test

import (
	"context"
	"io"
	"sync"

	"golang.org/x/time/rate"
)

// TransferManager 管理器：支持全局 + 用户限速
type TransferManager struct {
	globalRateLimit  uint
	perUserRateLimit uint

	globalLimiter *rate.Limiter
	userLimiters  map[uint]*rate.Limiter
	activeUsers   map[uint]uint
	activeCounter uint

	mutex sync.Mutex
}

// UserTransferLimitedWriter 限速写入器
type UserTransferLimitedWriter struct {
	limiters []*rate.Limiter
	writer   io.Writer
	ctx      context.Context
}

// NewTransferManager 创建限速管理器
func NewTransferManager(globalLimit uint, userLimit uint) *TransferManager {
	return &TransferManager{
		globalRateLimit:  globalLimit,
		perUserRateLimit: userLimit,
		userLimiters:     make(map[uint]*rate.Limiter),
		activeUsers:      make(map[uint]uint),
	}
}

// RegisterUser 注册用户并创建限速器
func (m *TransferManager) RegisterUser(userID uint) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if _, exists := m.userLimiters[userID]; !exists {
		m.userLimiters[userID] = newTransferLimiter(m.perUserRateLimit, 5*1024*1024)
		m.activeCounter++
		m.UpdateRate()
	}
	m.activeUsers[userID]++
}

// UnregisterUser 注销用户并更新限速器
func (m *TransferManager) UnregisterUser(userID uint) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	m.activeUsers[userID]--
	if m.activeUsers[userID] == 0 {
		delete(m.userLimiters, userID)
		delete(m.activeUsers, userID)
		m.activeCounter--
		m.UpdateRate()
	}
}

// UpdateRate 动态调整每用户限速器速率
func (m *TransferManager) UpdateRate() {
	if m.activeCounter == 0 {
		return
	}
	m.perUserRateLimit = m.globalRateLimit / m.activeCounter
	for _, limiter := range m.userLimiters {
		if limiter != nil {
			limiter.SetLimit(rate.Limit(m.perUserRateLimit))
			limiter.SetBurst(int(m.perUserRateLimit))
		}
	}
}

// GetUserLimiter 获取用户限速器
func (m *TransferManager) GetUserLimiter(userID uint) *rate.Limiter {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.userLimiters[userID]
}

// GetGlobalLimiter 获取全局限速器
func (m *TransferManager) GetGlobalLimiter() *rate.Limiter {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if m.globalLimiter == nil {
		m.globalLimiter = newTransferLimiter(m.globalRateLimit, 5*1024*1024)
	}
	return m.globalLimiter
}

// newTransferLimiter 创建限速器
func newTransferLimiter(limit uint, burst int) *rate.Limiter {
	return rate.NewLimiter(rate.Limit(limit), burst)
}

// NewUserTransferLimitedWriter 构造限速写入器
func NewTransferLimitedWriter(w io.Writer, limiters ...*rate.Limiter) *UserTransferLimitedWriter {
	return &UserTransferLimitedWriter{
		writer:   w,
		limiters: limiters,
		ctx:      context.Background(),
	}
}

// Write 实现 io.Writer 接口
func (w *UserTransferLimitedWriter) Write(p []byte) (int, error) {
	for _, limiter := range w.limiters {
		if limiter != nil {
			if err := limiter.WaitN(w.ctx, len(p)); err != nil {
				return 0, err
			}
		}
	}
	return w.writer.Write(p)
}
