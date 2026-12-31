package main

import (
	"slices"
	"sync"
)

// 最近 30 次心跳测量约覆盖一分钟。0 表示这一次没有及时收到回应。
// 在独立的发送协程里更新，界面按需读取副本。断开后随连接一起释放。
type roundTrips struct {
	mu      sync.Mutex
	samples []int
}

func (r *roundTrips) add(ms int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ms == 0 && len(r.samples) == 0 {
		return
	}
	if len(r.samples) == 30 {
		copy(r.samples, r.samples[1:])
		r.samples = r.samples[:29]
	}
	r.samples = append(r.samples, ms)
}
func (r *roundTrips) values() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.samples)
}

// 仅本地界面使用，不能将直连数据当成成员间的中转延迟。
type linkHealth struct {
	Version       string `json:"version,omitempty"`
	Interruptions uint64 `json:"interruptions"`
	Samples       []int  `json:"samples,omitempty"`
}

func peerVersion(s string) string {
	if len(s) > 32 {
		return ""
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '.' || c == '-' || c == '+') {
			return ""
		}
	}
	return s
}
