// events.go 非阻塞广播的呼叫域事件总线。
package core

import (
	"sync"
	"time"

	pkgevt "github.com/open-switch/open-switch/pkg/events"
)

// EventBus 向多个订阅者广播呼叫域事件（非阻塞投递）。
type EventBus struct {
	mu       sync.RWMutex
	subs     []chan pkgevt.Event
	capacity int
}

// NewEventBus 创建带缓冲容量的事件总线；buffer≤0 时默认 64。
func NewEventBus(buffer int) *EventBus {
	if buffer <= 0 {
		buffer = 64
	}
	return &EventBus{capacity: buffer}
}

// Subscribe 注册新订阅通道，由调用方消费直至 Close。
func (b *EventBus) Subscribe() <-chan pkgevt.Event {
	ch := make(chan pkgevt.Event, b.capacity)
	b.mu.Lock()
	b.subs = append(b.subs, ch)
	b.mu.Unlock()
	return ch
}

// Publish 向所有订阅者投递事件；通道满时丢弃，避免慢消费者阻塞发布方。
func (b *EventBus) Publish(e pkgevt.Event) {
	if e.Timestamp == 0 {
		e.Timestamp = time.Now().Unix()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs {
		select {
		case ch <- e:
		default:
			// 订阅者处理过慢，丢弃本条以免拖垮呼叫路径
		}
	}
}

// Close 关闭并清空所有订阅通道。
func (b *EventBus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, ch := range b.subs {
		close(ch)
	}
	b.subs = nil
}
