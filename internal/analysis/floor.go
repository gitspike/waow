package analysis

import "math"

// The log has no map of the room. A floor is the ground that units walked on in the saved pulls
// of a boss. It shows where units were, not where the walls are: ground that is not marked can
// be a wall, or a place where nobody went.

const (
	floorCell  = 50   // 1/100 yard: half a yard
	floorReach = 4    // cells around a unit that count as ground: 2 yards
	floorGap   = 1500 // ms: two samples further apart are not joined
	floorJump  = 1600 // 1/100 yard: a longer step is a charge or a teleport, and can cross a wall
	floorPart  = 50   // parts smaller than 1/50 of the largest part are left out
)

// Floor is a grid. X and Y are the corner in the south-west, in world coordinates (1/100 yard).
// Cells has W*H values, row by row from the south: 0 is not walked on, 1 to 255 is how much.
type Floor struct {
	Pulls int    `json:"pulls"`
	Cell  int    `json:"cell"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Cells []byte `json:"cells"`
}

func cellOf(v int) int { return int(math.Floor(float64(v) / floorCell)) }

// WalkedFloor adds up the tracks of players and enemies. It gives nil if there are none.
func WalkedFloor(pulls []*Replay) *Floor {
	count := map[[2]int]int{}
	for _, r := range pulls {
		for _, u := range r.Units {
			if u.Kind == "pet" {
				continue // totems and pets stand in odd places
			}
			for i, p := range u.Track {
				x, y := p[1]+r.Origin[0], p[2]+r.Origin[1]
				count[[2]int{cellOf(x), cellOf(y)}]++
				if i == 0 {
					continue
				}
				q := u.Track[i-1]
				dx, dy := p[1]-q[1], p[2]-q[2]
				d := math.Hypot(float64(dx), float64(dy))
				if p[0]-q[0] > floorGap || d > floorJump {
					continue
				}
				for k, n := 1, int(d/floorCell); k < n; k++ {
					count[[2]int{cellOf(x - dx*k/n), cellOf(y - dy*k/n)}]++
				}
			}
		}
	}
	ground := map[[2]int]int{} // cell -> uses of the cells in reach
	for c, n := range count {
		for dx := -floorReach; dx <= floorReach; dx++ {
			for dy := -floorReach; dy <= floorReach; dy++ {
				if dx*dx+dy*dy <= floorReach*floorReach {
					ground[[2]int{c[0] + dx, c[1] + dy}] += n
				}
			}
		}
	}
	keepLargeParts(ground)
	if len(ground) == 0 {
		return nil
	}
	x0, y0, x1, y1, most := math.MaxInt, math.MaxInt, math.MinInt, math.MinInt, 0
	for c, n := range ground {
		x0, y0, x1, y1, most = min(x0, c[0]), min(y0, c[1]), max(x1, c[0]), max(y1, c[1]), max(most, n)
	}
	f := &Floor{Pulls: len(pulls), Cell: floorCell, X: x0 * floorCell, Y: y0 * floorCell, W: x1 - x0 + 1, H: y1 - y0 + 1}
	f.Cells = make([]byte, f.W*f.H)
	for c, n := range ground {
		f.Cells[(c[1]-y0)*f.W+c[0]-x0] = byte(1 + 254*math.Log1p(float64(n))/math.Log1p(float64(most)))
	}
	return f
}

// keepLargeParts removes small islands, such as one sample far from the fight.
func keepLargeParts(ground map[[2]int]int) {
	part, sizes := map[[2]int]int{}, []int{}
	for c := range ground {
		if _, ok := part[c]; ok {
			continue
		}
		id, todo := len(sizes), [][2]int{c}
		sizes = append(sizes, 0)
		part[c] = id
		for len(todo) > 0 {
			c := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			sizes[id]++
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				n := [2]int{c[0] + d[0], c[1] + d[1]}
				if _, ok := ground[n]; !ok {
					continue
				}
				if _, ok := part[n]; !ok {
					part[n] = id
					todo = append(todo, n)
				}
			}
		}
	}
	largest := 0
	for _, n := range sizes {
		largest = max(largest, n)
	}
	for c, id := range part {
		if sizes[id]*floorPart < largest {
			delete(ground, c)
		}
	}
}
