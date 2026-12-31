package main

import (
	"math"
	"sort"
)

const maxMachines = 8
const maxDisplays = 16

type size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (s size) valid() bool {
	return s.Width >= 100 && s.Height >= 100 && s.Width <= 32768 && s.Height <= 32768
}

type point struct{ x, y int }

// 系统桌面坐标可为负值。macOS 使用逻辑点，Windows 使用 DPI 感知的像素。
type monitor struct {
	Key      string `json:"key"`
	Left     int    `json:"left"`
	Top      int    `json:"top"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	MMWidth  int    `json:"mmWidth,omitempty"`
	MMHeight int    `json:"mmHeight,omitempty"`
}

func (m monitor) contains(x, y int) bool {
	return x >= m.Left && x < m.Left+m.Width && y >= m.Top && y < m.Top+m.Height
}
func (m monitor) valid() bool {
	return len(m.Key) > 0 && len(m.Key) <= 64 && m.Left >= -65536 && m.Left <= 65536 && m.Top >= -65536 && m.Top <= 65536 &&
		(size{m.Width, m.Height}).valid() && (m.MMWidth == 0 && m.MMHeight == 0 || physical(m.MMWidth, m.MMHeight))
}
func physical(w, h int) bool { return w >= 40 && h >= 40 && w <= 3000 && h <= 3000 }

// 过滤投影仪、镜像和旋转后明显错误的物理尺寸；缺失时按相同短边比例估算。
func (m *monitor) measure(w, h int) {
	if (m.Width < m.Height) != (w < h) {
		w, h = h, w
	}
	if physical(w, h) && math.Abs(float64(w*m.Height)/float64(h*m.Width)-1) < 0.18 {
		m.MMWidth, m.MMHeight = w, h
	}
}
func (m monitor) dimensions() (int, int) {
	if physical(m.MMWidth, m.MMHeight) {
		return m.MMWidth, m.MMHeight
	}
	k := 300 / float64(max(1, min(m.Width, m.Height)))
	return min(6000, int(math.Round(float64(m.Width)*k))), min(6000, int(math.Round(float64(m.Height)*k)))
}
func single(d size) []monitor { return []monitor{{Key: "main", Width: d.Width, Height: d.Height}} }
func validMonitors(ms []monitor) bool {
	if len(ms) < 1 || len(ms) > maxDisplays {
		return false
	}
	seen := map[string]bool{}
	for _, m := range ms {
		if !m.valid() || seen[m.Key] {
			return false
		}
		seen[m.Key] = true
	}
	return true
}
func bounds(ms []monitor) (point, size) {
	if len(ms) == 0 {
		return point{}, size{}
	}
	x, y, r, b := ms[0].Left, ms[0].Top, ms[0].Left+ms[0].Width, ms[0].Top+ms[0].Height
	for _, m := range ms[1:] {
		x, y = min(x, m.Left), min(y, m.Top)
		r, b = max(r, m.Left+m.Width), max(b, m.Top+m.Height)
	}
	return point{x, y}, size{r - x, b - y}
}
func sortMonitors(ms []monitor) {
	sort.Slice(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		if a.contains(0, 0) != b.contains(0, 0) {
			return a.contains(0, 0)
		}
		if a.Left != b.Left {
			return a.Left < b.Left
		}
		if a.Top != b.Top {
			return a.Top < b.Top
		}
		return a.Key < b.Key
	})
}

type rules struct {
	FullEdge bool `json:"full_edge,omitempty"`
	Dwell    int  `json:"dwell"`
	Push     int  `json:"push"`
	Corner   int  `json:"corner"`
	Reverse  bool `json:"reverse"`
}

func defaultRules() rules { return rules{Push: 1, Corner: 8} }
func (r rules) valid() bool {
	return r.Dwell >= 0 && r.Dwell <= 1000 && r.Push >= 1 && r.Push <= 80 && r.Corner >= 0 && r.Corner <= 120
}

type placement struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

func (p placement) valid() bool {
	return p.X >= -100000 && p.X <= 100000 && p.Y >= -100000 && p.Y <= 100000 && p.W >= 20 && p.W <= 12000 && p.H >= 20 && p.H <= 12000
}
func (p placement) overlaps(q placement) bool {
	return p.X < q.X+q.W && q.X < p.X+p.W && p.Y < q.Y+q.H && q.Y < p.Y+p.H
}

type tile struct {
	Slot    int       `json:"slot"`
	Monitor monitor   `json:"monitor"`
	Place   placement `json:"place"`
	Speed   int       `json:"speed"`
}
type node struct {
	KeyID    string `json:"key_id,omitempty"`
	Slot     int    `json:"slot"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Online   bool   `json:"online"`
	Ready    bool   `json:"ready"`
	Speed    int    `json:"speed"`
}

type board struct {
	FullEdgeReady bool   `json:"full_edge_ready,omitempty"`
	Revision      uint64 `json:"revision"`
	Tiles         []tile `json:"tiles"`
	Nodes         []node `json:"nodes"`
	Rules         rules  `json:"rules"`
}

func (d board) valid() bool {
	if len(d.Tiles) < 1 || len(d.Tiles) > maxMachines*maxDisplays || !d.Rules.valid() || d.Revision == 0 {
		return false
	}
	counts := [maxMachines + 1]int{}
	for i, t := range d.Tiles {
		if t.Slot < 1 || t.Slot > maxMachines || !t.Monitor.valid() || !t.Place.valid() || t.Speed < 50 || t.Speed > 300 {
			return false
		}
		counts[t.Slot]++
		if counts[t.Slot] > maxDisplays {
			return false
		}
		for _, u := range d.Tiles[:i] {
			if t.Place.overlaps(u.Place) || t.Slot == u.Slot && t.Monitor.Key == u.Monitor.Key {
				return false
			}
		}
	}
	return true
}
func (d board) at(slot, x, y int) int {
	for i, t := range d.Tiles {
		if t.Slot == slot && t.Monitor.contains(x, y) {
			return i
		}
	}
	return -1
}
func (d board) reachable() bool {
	// 两块屏沿 X 或 Y 有交叠，指针就可以跨过中间的空白。
	seen := map[int]bool{0: true}
	queue := []int{0}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		p := d.Tiles[i].Place
		for j, t := range d.Tiles {
			q := t.Place
			if !seen[j] && (p.X < q.X+q.W && q.X < p.X+p.W || p.Y < q.Y+q.H && q.Y < p.Y+p.H) {
				seen[j] = true
				queue = append(queue, j)
			}
		}
	}
	return len(seen) == len(d.Tiles)
}

const (
	right = iota
	left
	bottom
	top
)

func axes(p placement, side int) (int, int, int, int) {
	if side >= bottom {
		return p.Y, p.X, p.H, p.W
	}
	return p.X, p.Y, p.W, p.H
}

func (d board) fullEdge() bool {
	return d.Rules.FullEdge && d.FullEdgeReady && len(d.Tiles) == 2 && d.Tiles[0].Slot != d.Tiles[1].Slot
}

// 沿着鼠标出界点的射线找最近的可用屏幕，可越过空隙或已离线的电脑。
func (d board) next(from, side int, f float64) (int, float64) {
	x, y, w, h := axes(d.Tiles[from].Place, side)
	u := float64(y) + f*float64(h)
	// 只拉伸两块相对的边，不改变屏内的物理速度。错位到对角线的屏幕不能穿越。
	full := d.fullEdge()
	best, gap, pos := -1, math.MaxInt, 0.0
	for i, t := range d.Tiles {
		if i == from || len(d.Nodes) > 0 && !d.live(t.Slot) {
			continue
		}
		tx, ty, tw, th := axes(t.Place, side)
		if y >= ty+th || ty >= y+h || !full && (u < float64(ty) || u > float64(ty+th)) {
			continue
		}
		dist := tx - (x + w)
		if side == left || side == top {
			dist = x - (tx + tw)
		}
		if dist >= 0 && dist < gap {
			if full {
				return i, f
			}
			gap, best, pos = dist, i, (u-float64(ty))/float64(th)
		}
	}
	return best, pos
}
