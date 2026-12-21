package cache

import (
	"encoding/json"
	"sync"

	"bms-cloud-api/internal/model"
)

type Kind string

const (
	Gateways Kind = "gateways"
	Devices  Kind = "devices"
	RealData Kind = "realdata"
	Alarms   Kind = "alarms"
)

type entry struct {
	sn   string
	kind Kind
	body json.RawMessage
}

// Cache хранит неизменяемые копии пакетов в порядке приёма.
// Общий лимит защищает память при большом числе серийных номеров.
type Cache struct {
	recall   model.RecallOptions
	jobs     []Job
	reports  []FileStatus
	seq      uint64
	mu       sync.RWMutex
	entries  []entry
	size     int
	requests []model.Request
}

func New() *Cache { return &Cache{} }

func (c *Cache) Save(kind Kind, sn string, bodies ...json.RawMessage) {
	limit := 1
	switch kind {
	case RealData:
		limit = 10
	case Alarms:
		limit = 1000
	}
	if len(bodies) > limit {
		bodies = bodies[len(bodies)-limit:]
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Удаляем устаревшие записи только для данной пары типа и шлюза.
	keep := limit - len(bodies)
	for i := len(c.entries) - 1; i >= 0; i-- {
		e := &c.entries[i]
		if e.sn == sn && e.kind == kind {
			if keep > 0 {
				keep--
				continue
			}
			c.size -= len(e.body)
			e.body = nil
		}
	}
	filtered := c.entries[:0]
	for _, e := range c.entries {
		if e.body != nil {
			filtered = append(filtered, e)
		}
	}
	clear(c.entries[len(filtered):])
	c.entries = filtered
	for _, b := range bodies {
		c.entries = append(c.entries, entry{sn, kind, append(json.RawMessage(nil), b...)})
		c.size += len(b)
	}
	for c.size > 32<<20 || len(c.entries) > 8192 {
		c.size -= len(c.entries[0].body)
		c.entries[0] = entry{}
		c.entries = c.entries[1:]
	}
}

func (c *Cache) Latest(kind Kind, sn string) json.RawMessage {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for i := len(c.entries) - 1; i >= 0; i-- {
		e := c.entries[i]
		if e.kind == kind && e.sn == sn {
			return e.body
		}
	}
	return nil
}

func (c *Cache) Snapshot(kind Kind) map[string][]json.RawMessage {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[string][]json.RawMessage)
	for _, e := range c.entries {
		if kind == e.kind {
			out[e.sn] = append(out[e.sn], e.body)
		}
	}
	return out
}

func (c *Cache) Record(r model.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.requests) == 100 {
		copy(c.requests, c.requests[1:])
		c.requests = c.requests[:99]
	}
	c.requests = append(c.requests, r)
}

func (c *Cache) Requests() []model.Request {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]model.Request{}, c.requests...)
}

func (c *Cache) Recall() model.RecallOptions {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.recall
}
func (c *Cache) SetRecall(opt model.RecallOptions) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recall = opt
}
