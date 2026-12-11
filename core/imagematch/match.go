package imagematch

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"math"
	"sort"
	"sync/atomic"
)

// Result is one template placement. X and Y are the top-left of the match.
// Score is the zero-mean normalized cross-correlation in [-1, 1].
type Result struct {
	X, Y  int
	Score float64
}

// Hit is the JSON shape returned to FFI and mobile.
// X and Y are the center of the match (the default click point) when Found
// is true, and 0 when it is not. Score is the best ZNCC even when Found is false.
type Hit struct {
	Found bool    `json:"found"`
	X     int     `json:"x"`
	Y     int     `json:"y"`
	Score float64 `json:"score"`
	// Scale is the template size that matched best: 1 is the saved size,
	// 1.25 means the button looks 25% bigger on this screen.
	Scale float64 `json:"scale"`
	Error string  `json:"error"`
}

// JSON encodes the hit. Marshaling errors become a found:false payload.
func (h Hit) JSON() string {
	b, err := json.Marshal(h)
	if err != nil {
		return `{"found":false,"x":0,"y":0,"score":0,"error":"json"}`
	}
	return string(b)
}

// ErrTemplateTooBig is returned when the template is larger than the screen
// or the search region.
var ErrTemplateTooBig = errors.New("模板圖片比搜尋範圍大")

// DefaultThreshold is the score treated as a match when the caller passes <= 0.
const DefaultThreshold = 0.9

// MatchImages searches screen for template and reports the click point.
func MatchImages(screen, template image.Image, threshold float64) Hit {
	if screen == nil || template == nil {
		return Hit{Error: "沒有圖片"}
	}
	sg := FromImage(screen)
	tg := FromImage(template)
	best, err := FindBestScaled(sg, tg, image.Rectangle{}, threshold, nil)
	if err != nil {
		logger().Warn("match failed", "err", err)
		return Hit{Error: err.Error()}
	}
	return hitFrom(best, threshold)
}

// MatchPNG decodes both PNG blobs and searches.
func MatchPNG(screenPNG, templatePNG []byte, threshold float64) Hit {
	screen, err := DecodePNG(screenPNG)
	if err != nil {
		return Hit{Error: "截圖：" + err.Error()}
	}
	templ, err := DecodePNG(templatePNG)
	if err != nil {
		return Hit{Error: "模板：" + err.Error()}
	}
	return MatchImages(screen, templ, threshold)
}

func hitFrom(best ScaledResult, threshold float64) Hit {
	if threshold <= 0 {
		threshold = DefaultThreshold
	}
	h := Hit{Score: best.Score, Scale: best.Scale}
	if best.Score < threshold {
		return h
	}
	h.Found = true
	h.X = best.X + best.W/2
	h.Y = best.Y + best.H/2
	if h.X < 0 {
		h.X = 0
	}
	if h.Y < 0 {
		h.Y = 0
	}
	return h
}

// FindBest returns the highest-scoring placement of templ inside region.
// An empty region searches the whole screen. The template must fit.
// Large inputs are searched on a shrunk copy first; the best few places found
// there are then refined at full resolution.
func FindBest(screen, templ *Gray, region image.Rectangle) (Result, error) {
	return FindBestContext(context.Background(), screen, templ, region)
}

// FindBestContext is FindBest that gives up with ctx.Err() as soon as ctx is
// cancelled, so a stop does not wait for a long search.
func FindBestContext(ctx context.Context, screen, templ *Gray, region image.Rectangle) (Result, error) {
	if err := checkPair(screen, templ); err != nil {
		return Result{}, err
	}
	region = normalizeRegion(screen, region)
	if region.Dx() < templ.W || region.Dy() < templ.H {
		return Result{}, ErrTemplateTooBig
	}
	return findBest(ctx, screen, templ, region)
}

// FindAll returns placements whose score is at least threshold, after
// non-maximum suppression. Suppression keeps the stronger peak when two
// placements are within half the template's larger side.
func FindAll(screen, templ *Gray, region image.Rectangle, threshold float64) ([]Result, error) {
	if err := checkPair(screen, templ); err != nil {
		return nil, err
	}
	if threshold <= 0 {
		threshold = DefaultThreshold
	}
	region = normalizeRegion(screen, region)
	if region.Dx() < templ.W || region.Dy() < templ.H {
		return nil, ErrTemplateTooBig
	}
	cands, err := scanAll(screen, templ, region, threshold)
	if err != nil {
		return nil, err
	}
	return suppress(cands, templ), nil
}

// topK is how many places the shrunk search keeps for refinement. More than
// one, so a look-alike that wins at low resolution cannot hide the real match.
const topK = 8

// refineMargin is how far, in pixels at each level, refinement looks around a
// place carried down from the level above.
const refineMargin = 6

func findBest(ctx context.Context, screen, templ *Gray, region image.Rectangle) (Result, error) {
	if _, err := prepareTemplate(templ); err != nil {
		return Result{}, err
	}
	screens := []*Gray{screen}
	templs := []*Gray{templ}
	regions := []image.Rectangle{region}
	for len(screens) < 4 {
		s, t, r := screens[len(screens)-1], templs[len(templs)-1], regions[len(regions)-1]
		area := int64(r.Dx()) * int64(r.Dy()) * int64(t.W) * int64(t.H)
		if t.W < 16 || t.H < 16 || s.W < 48 || s.H < 48 || area <= 4_000_000 {
			break
		}
		s2, t2 := downsample(s), downsample(t)
		if t2.W < 8 || t2.H < 8 || s2.W < t2.W || s2.H < t2.H {
			break
		}
		if _, err := prepareTemplate(t2); err != nil {
			break // shrinking flattened the template; search at this level
		}
		// Halving rounds the image size down, so an odd side would put the
		// rounded-up region one pixel past the end of the smaller image.
		r2 := image.Rect(r.Min.X/2, r.Min.Y/2, (r.Max.X+1)/2, (r.Max.Y+1)/2).Intersect(image.Rect(0, 0, s2.W, s2.H))
		if r2.Dx() < t2.W || r2.Dy() < t2.H {
			break
		}
		screens, templs, regions = append(screens, s2), append(templs, t2), append(regions, r2)
	}
	top := len(screens) - 1
	if top == 0 {
		return scanBest(ctx, screen, templ, region)
	}
	cands, err := scanTopK(ctx, screens[top], templs[top], regions[top], topK)
	if err != nil {
		return Result{}, err
	}
	logger().Debug("coarse search", "levels", top, "candidates", len(cands), "best_coarse", cands[0].Score)
	for lvl := top - 1; lvl >= 0; lvl-- {
		t := templs[lvl]
		for i, c := range cands {
			win := image.Rect(
				c.X*2-refineMargin, c.Y*2-refineMargin,
				c.X*2+refineMargin+t.W, c.Y*2+refineMargin+t.H,
			).Intersect(regions[lvl])
			if win.Dx() < t.W || win.Dy() < t.H {
				cands[i].Score = -2
				continue
			}
			r, err := scanBest(ctx, screens[lvl], t, win)
			if err != nil {
				return Result{}, err
			}
			cands[i] = r
		}
	}
	best := Result{Score: -2}
	for _, c := range cands {
		if c.Score > best.Score {
			best = c
		}
	}
	if best.Score < -1 {
		return scanBest(ctx, screen, templ, region)
	}
	return best, nil
}

func checkPair(screen, templ *Gray) error {
	if screen == nil || templ == nil || screen.W <= 0 || screen.H <= 0 || len(screen.Pix) < screen.W*screen.H {
		return errors.New("截圖是空的")
	}
	if templ.W <= 0 || templ.H <= 0 || len(templ.Pix) < templ.W*templ.H {
		return errors.New("模板圖片是空的")
	}
	if templ.W > screen.W || templ.H > screen.H {
		return ErrTemplateTooBig
	}
	return nil
}

func normalizeRegion(screen *Gray, region image.Rectangle) image.Rectangle {
	full := image.Rect(0, 0, screen.W, screen.H)
	if region.Empty() {
		return full
	}
	return region.Intersect(full)
}

type prepared struct {
	t0    []float64
	sumT2 float64
	integ *integral
	tw    int
	th    int
}

func prepareTemplate(templ *Gray) (prepared, error) {
	n := float64(len(templ.Pix))
	var sum float64
	for _, v := range templ.Pix {
		sum += float64(v)
	}
	mean := sum / n
	t0 := make([]float64, len(templ.Pix))
	var sumT2 float64
	for i, v := range templ.Pix {
		d := float64(v) - mean
		t0[i] = d
		sumT2 += d * d
	}
	if sumT2 < 1e-6 {
		return prepared{}, errors.New("模板圖片是一整片同樣的顏色，沒辦法比對")
	}
	return prepared{t0: t0, sumT2: sumT2, tw: templ.W, th: templ.H}, nil
}

func prepare(screen, templ *Gray) (prepared, error) {
	p, err := prepareTemplate(templ)
	if err != nil {
		return p, err
	}
	p.integ = buildIntegral(screen)
	return p, nil
}

var work atomic.Int64

// Work returns how many pixel comparisons searches have made since
// ResetWork. Tests use it to check that a search stays cheap.
func Work() int64 { return work.Load() }

// ResetWork sets Work back to 0.
func ResetWork() { work.Store(0) }

func addWork(positions int64, templ *Gray) {
	if positions > 0 {
		work.Add(positions * int64(templ.W) * int64(templ.H))
	}
}

// scanTopK scores every position and keeps the k best places that are not
// next to each other.
func scanTopK(ctx context.Context, screen, templ *Gray, region image.Rectangle, k int) ([]Result, error) {
	p, err := prepare(screen, templ)
	if err != nil {
		return nil, err
	}
	x1 := region.Max.X - templ.W + 1
	y1 := region.Max.Y - templ.H + 1
	if region.Min.X >= x1 || region.Min.Y >= y1 {
		return nil, ErrTemplateTooBig
	}
	addWork(int64(x1-region.Min.X)*int64(y1-region.Min.Y), templ)
	all := make([]Result, 0, (x1-region.Min.X)*(y1-region.Min.Y))
	for y := region.Min.Y; y < y1; y++ {
		if (y-region.Min.Y)&7 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		for x := region.Min.X; x < x1; x++ {
			all = append(all, Result{X: x, Y: y, Score: p.scoreAt(screen, x, y)})
		}
	}
	return suppressN(all, templ, k), nil
}

func scanBest(ctx context.Context, screen, templ *Gray, region image.Rectangle) (Result, error) {
	p, err := prepare(screen, templ)
	if err != nil {
		return Result{}, err
	}
	x1 := region.Max.X - templ.W + 1
	y1 := region.Max.Y - templ.H + 1
	if region.Min.X >= x1 || region.Min.Y >= y1 {
		return Result{}, ErrTemplateTooBig
	}
	addWork(int64(x1-region.Min.X)*int64(y1-region.Min.Y), templ)
	best := Result{X: region.Min.X, Y: region.Min.Y, Score: -2}
	for y := region.Min.Y; y < y1; y++ {
		if (y-region.Min.Y)&7 == 0 {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
		}
		for x := region.Min.X; x < x1; x++ {
			score := p.scoreAt(screen, x, y)
			if score > best.Score {
				best.X = x
				best.Y = y
				best.Score = score
			}
		}
	}
	if best.Score < -1 {
		best.Score = -1
	}
	return best, nil
}

func scanAll(screen, templ *Gray, region image.Rectangle, threshold float64) ([]Result, error) {
	p, err := prepare(screen, templ)
	if err != nil {
		return nil, err
	}
	x1 := region.Max.X - templ.W + 1
	y1 := region.Max.Y - templ.H + 1
	var out []Result
	for y := region.Min.Y; y < y1; y++ {
		for x := region.Min.X; x < x1; x++ {
			score := p.scoreAt(screen, x, y)
			if score >= threshold {
				out = append(out, Result{X: x, Y: y, Score: score})
			}
		}
	}
	return out, nil
}

func (p prepared) scoreAt(screen *Gray, x, y int) float64 {
	n := float64(p.tw * p.th)
	s, s2 := p.integ.rect(x, y, p.tw, p.th)
	varI := s2 - s*s/n
	if varI < 1e-6 {
		return 0
	}
	cross := 0.0
	for j := 0; j < p.th; j++ {
		row := screen.Pix[(y+j)*screen.W+x : (y+j)*screen.W+x+p.tw]
		base := j * p.tw
		for i := 0; i < p.tw; i++ {
			cross += float64(row[i]) * p.t0[base+i]
		}
	}
	score := cross / math.Sqrt(varI*p.sumT2)
	if score > 1 {
		return 1
	}
	if score < -1 {
		return -1
	}
	return score
}

func suppress(cands []Result, templ *Gray) []Result {
	return suppressN(cands, templ, 0)
}

// suppressN is suppress that stops once it has kept limit places (0 means no
// limit).
func suppressN(cands []Result, templ *Gray, limit int) []Result {
	if len(cands) == 0 {
		return nil
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].Score == cands[j].Score {
			if cands[i].Y == cands[j].Y {
				return cands[i].X < cands[j].X
			}
			return cands[i].Y < cands[j].Y
		}
		return cands[i].Score > cands[j].Score
	})
	radius := templ.W
	if templ.H > radius {
		radius = templ.H
	}
	radius /= 2
	if radius < 1 {
		radius = 1
	}
	kept := make([]Result, 0, len(cands))
	for _, c := range cands {
		if limit > 0 && len(kept) >= limit {
			break
		}
		drop := false
		for _, k := range kept {
			dx := c.X - k.X
			if dx < 0 {
				dx = -dx
			}
			dy := c.Y - k.Y
			if dy < 0 {
				dy = -dy
			}
			if dx <= radius && dy <= radius {
				drop = true
				break
			}
		}
		if !drop {
			kept = append(kept, c)
		}
	}
	return kept
}

// integral is a summed-area table for pixel sums and sums of squares.
type integral struct {
	w    int
	sum  []float64
	sum2 []float64
}

func buildIntegral(g *Gray) *integral {
	stride := g.W + 1
	sum := make([]float64, stride*(g.H+1))
	sum2 := make([]float64, stride*(g.H+1))
	for y := 0; y < g.H; y++ {
		var row, row2 float64
		for x := 0; x < g.W; x++ {
			v := float64(g.Pix[y*g.W+x])
			row += v
			row2 += v * v
			above := y * stride
			here := (y+1)*stride + (x + 1)
			sum[here] = sum[above+(x+1)] + row
			sum2[here] = sum2[above+(x+1)] + row2
		}
	}
	return &integral{w: g.W, sum: sum, sum2: sum2}
}

func (in *integral) rect(x, y, w, h int) (float64, float64) {
	stride := in.w + 1
	x2, y2 := x+w, y+h
	s := in.sum[y2*stride+x2] - in.sum[y*stride+x2] - in.sum[y2*stride+x] + in.sum[y*stride+x]
	s2 := in.sum2[y2*stride+x2] - in.sum2[y*stride+x2] - in.sum2[y2*stride+x] + in.sum2[y*stride+x]
	return s, s2
}
