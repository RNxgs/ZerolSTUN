package blacklist

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"zerolstun_gui/internal/model"
)

type entry struct {
	Expire *float64 `json:"expire"`
	Since  float64  `json:"since"`
}

type fileData struct {
	Schema int               `json:"schema"`
	IPs    map[string]*entry `json:"ips"`
}

type Blacklist struct {
	mu      sync.Mutex
	file    string
	entries map[string]*entry
	Warning string
}

func New(file string) *Blacklist {
	b := &Blacklist{file: file, entries: map[string]*entry{}}
	b.load()
	return b
}

func (b *Blacklist) load() {
	raw, err := os.ReadFile(b.file)
	if err != nil {
		return
	}
	var data fileData
	if err := json.Unmarshal(raw, &data); err != nil {
		if _, statErr := os.Stat(b.file); statErr == nil {
			d := time.Now()
			backup := fmt.Sprintf("%s.bad-%s", b.file, d.Format("20060102_150405"))
			if renameErr := os.Rename(b.file, backup); renameErr == nil {
				b.Warning = fmt.Sprintf("[GUI] 黑名单文件无法解析（%s），已备份为 %s。", err.Error(), filepath.Base(backup))
			} else {
				b.Warning = fmt.Sprintf("[GUI] 黑名单文件无法解析（%s），本次按空名单启动。", err.Error())
			}
		}
		return
	}
	now := float64(time.Now().UnixNano()) / 1e9
	for ip, info := range data.IPs {
		if info == nil {
			continue
		}
		if info.Expire != nil && (*info.Expire <= now) {
			continue
		}
		since := info.Since
		if since == 0 {
			since = now
		}
		b.entries[ip] = &entry{Expire: info.Expire, Since: since}
	}
}

func (b *Blacklist) saveLocked() {
	ips := map[string]*entry{}
	for ip, info := range b.entries {
		ips[ip] = &entry{Expire: info.Expire, Since: info.Since}
	}
	raw, err := json.MarshalIndent(fileData{Schema: 1, IPs: ips}, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(b.file), 0o755); err != nil {
		return
	}
	tmp := fmt.Sprintf("%s.%d.tmp", b.file, os.Getpid())
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, b.file)
}

func (b *Blacklist) List() []model.BlacklistEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]model.BlacklistEntry, 0, len(b.entries))
	for ip, info := range b.entries {
		item := model.BlacklistEntry{IP: ip, AddedAt: int64(info.Since * 1000)}
		if info.Expire != nil {
			v := int64(*info.Expire * 1000)
			item.ExpiresAt = &v
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		ai, aj := out[i].ExpiresAt, out[j].ExpiresAt
		if ai == nil && aj == nil {
			return out[i].IP < out[j].IP
		}
		if ai == nil {
			return false
		}
		if aj == nil {
			return true
		}
		if *ai != *aj {
			return *ai < *aj
		}
		return out[i].IP < out[j].IP
	})
	return out
}

func (b *Blacklist) IsBanned(ip string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	info, ok := b.entries[ip]
	if !ok {
		return false
	}
	now := float64(time.Now().UnixNano()) / 1e9
	return info.Expire == nil || *info.Expire > now
}

func (b *Blacklist) Add(ip string, seconds *int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := float64(time.Now().UnixNano()) / 1e9
	info := &entry{Since: now}
	if seconds != nil {
		expire := now + float64(*seconds)
		info.Expire = &expire
	}
	b.entries[ip] = info
	b.saveLocked()
}

func (b *Blacklist) Remove(ip string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.entries[ip]; !ok {
		return false
	}
	delete(b.entries, ip)
	b.saveLocked()
	return true
}

func (b *Blacklist) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = map[string]*entry{}
	b.saveLocked()
}

// Expire 返回已到期并移除的 IP 列表。
func (b *Blacklist) Expire() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := float64(time.Now().UnixNano()) / 1e9
	var expired []string
	for ip, info := range b.entries {
		if info.Expire != nil && *info.Expire <= now {
			expired = append(expired, ip)
			delete(b.entries, ip)
		}
	}
	if len(expired) > 0 {
		b.saveLocked()
	}
	return expired
}

// Entries 返回内部条目快照（ip -> 到期时间），供 engine 启动时下发 ban。
type Entry struct {
	IP     string
	Expire *float64
}

func (b *Blacklist) Entries() []Entry {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Entry, 0, len(b.entries))
	for ip, info := range b.entries {
		out = append(out, Entry{IP: ip, Expire: info.Expire})
	}
	return out
}
