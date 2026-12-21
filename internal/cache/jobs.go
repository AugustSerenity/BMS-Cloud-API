package cache

import (
	"errors"
	"sort"
	"time"
)

type Interval struct {
	Start string `json:"startdt"`
	End   string `json:"enddt"`
}
type Job struct {
	ID   uint64 `json:"id"`
	SN   string `json:"sn"`
	Kind string `json:"kind"`
	Interval
	State   string    `json:"state"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	Peer    string    `json:"peer,omitempty"`
	Packets int       `json:"packets"`
}

func (j Job) active() bool {
	return j.State == "queued" || j.State == "offered" || j.State == "sent426"
}

type FileStatus struct {
	SN     string    `json:"sn"`
	MD5    string    `json:"md5"`
	Status string    `json:"status"`
	Peer   string    `json:"peer"`
	At     time.Time `json:"at"`
}

type Queue struct {
	Jobs    []Job        `json:"jobs"`
	Reports []FileStatus `json:"reports"`
	Known   []string     `json:"known"`
}

func (c *Cache) Known(sn string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, e := range c.entries {
		if e.sn == sn {
			return true
		}
	}
	return false
}

func (c *Cache) Queue() Queue {
	c.mu.RLock()
	defer c.mu.RUnlock()
	seen := map[string]bool{}
	for _, e := range c.entries {
		seen[e.sn] = true
	}
	names := []string{}
	for sn := range seen {
		names = append(names, sn)
	}
	sort.Strings(names)
	return Queue{append([]Job{}, c.jobs...), append([]FileStatus{}, c.reports...), names}
}

func (c *Cache) Create(sn, kind string, span Interval) (Job, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	expired := -1
	for i, j := range c.jobs {
		if !j.active() {
			if expired < 0 {
				expired = i
			}
			continue
		}
		if j.SN == sn && j.Kind == kind && j.Interval == span {
			return Job{}, errors.New("Такое задание уже ожидает выполнения")
		}
	}
	if len(c.jobs) >= 200 {
		if expired < 0 {
			return Job{}, errors.New("Очередь заполнена")
		}
		c.jobs = append(c.jobs[:expired], c.jobs[expired+1:]...)
	}
	c.seq++
	now := time.Now()
	j := Job{ID: c.seq, SN: sn, Kind: kind, Interval: span, State: "queued", Created: now, Updated: now}
	c.jobs = append(c.jobs, j)
	return j, nil
}

func (c *Cache) Cancel(id uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, j := range c.jobs {
		if j.ID == id && j.active() {
			c.jobs[i].State = "cancelled"
			c.jobs[i].Updated = time.Now()
			return true
		}
	}
	return false
}

// Пустой peer означает просмотр очереди через локальную панель.
func (c *Cache) Poll(sn, kind, peer string, firstOnly bool) []Interval {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Interval{}
	for i := range c.jobs {
		j := &c.jobs[i]
		if j.SN != sn || j.Kind != kind || !j.active() {
			continue
		}
		if kind == "archive" {
			if firstOnly && len(out) > 0 {
				break
			}
			out = append(out, j.Interval)
			if peer == "" {
				continue
			}
			j.State = "offered"
		} else {
			if peer == "" || j.State != "sent426" {
				continue
			}
			j.State = "polled"
		}
		j.Updated = time.Now()
		j.Peer = peer
	}
	return out
}

// DELETE подтверждает только перечисленные интервалы. Повторный DELETE идемпотентен.
func (c *Cache) Complete(sn, peer string, spans []Interval) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	pending := make(map[Interval]bool)
	for _, s := range spans {
		pending[s] = true
	}
	for _, j := range c.jobs {
		if j.SN == sn && j.Kind == "archive" && (j.State == "offered" || j.State == "done") {
			delete(pending, j.Interval)
		}
	}
	if len(pending) > 0 {
		return false
	}
	for _, s := range spans {
		pending[s] = true
	}
	for i := range c.jobs {
		j := &c.jobs[i]
		if j.SN == sn && j.Kind == "archive" && j.State == "offered" && pending[j.Interval] {
			j.State = "done"
			j.Updated = time.Now()
			j.Peer = peer
		}
	}
	return true
}

// Вызывается после успешного сохранения пакета. 426 выдаётся ровно один раз.
func (c *Cache) Measurement(sn, stamp, peer string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	notify := false
	for i := range c.jobs {
		j := &c.jobs[i]
		if j.SN != sn {
			continue
		}
		if j.State == "offered" && stamp >= j.Start && stamp <= j.End {
			j.Packets++
		}
		if j.Kind == "probe" && j.State == "queued" {
			j.State = "sent426"
			j.Peer = peer
			j.Updated = time.Now()
			notify = true
		}
	}
	return notify
}

func (c *Cache) Report(items []FileStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(items) > 100 {
		items = items[len(items)-100:]
	}
	c.reports = append(c.reports, items...)
	if len(c.reports) > 100 {
		c.reports = c.reports[len(c.reports)-100:]
	}
}
