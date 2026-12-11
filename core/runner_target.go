package core

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/click-spirit/click-spirit/core/imagematch"
)

// prepareTemplates loads every image step's template before the first click,
// so a bad file stops the run before anything is clicked. Relative paths are
// read from baseDir (the script's folder) when it is set.
func prepareTemplates(steps []Step, baseDir string) ([]*imagematch.Gray, error) {
	out := make([]*imagematch.Gray, len(steps))
	for i, step := range steps {
		if step.target().KindOrPoint() != TargetImage {
			continue
		}
		g, err := loadTemplate(step.target(), baseDir)
		if err != nil {
			return nil, fmt.Errorf("第 %d 步：%w", i+1, err)
		}
		runLog().Debug("template loaded", "step", i, "w", g.W, "h", g.H)
		out[i] = g
	}
	return out, nil
}

// CheckTemplates opens and decodes every image step's template, the same way
// a run does, and returns the first problem in Chinese with its step number.
// Validate only checks the fields; this also reads the files.
func (s *Script) CheckTemplates() error {
	if s == nil {
		return errors.New("腳本是空的")
	}
	_, err := prepareTemplates(s.Steps, s.BaseDir)
	if err != nil {
		scriptLog().Warn("template check failed", "err", err)
		return err
	}
	scriptLog().Debug("templates checked", "steps", len(s.Steps))
	return nil
}

func loadTemplate(t Target, baseDir string) (*imagematch.Gray, error) {
	img, err := decodeTemplate(t, baseDir)
	if err != nil {
		return nil, err
	}
	g := imagematch.FromImage(img)
	if g.W <= 0 || g.H <= 0 {
		return nil, errors.New("模板圖片是空的")
	}
	return g, nil
}

// templatePath resolves a relative template path against baseDir.
func templatePath(p, baseDir string) string {
	if p == "" || filepath.IsAbs(p) || baseDir == "" {
		return p
	}
	return filepath.Join(baseDir, p)
}

func decodeTemplate(t Target, baseDir string) (image.Image, error) {
	if t.TemplateB64 != "" {
		raw, err := decodeBase64Image(t.TemplateB64)
		if err != nil {
			return nil, fmt.Errorf("template_b64 不是正確的 base64：%w", err)
		}
		img, err := imagematch.DecodePNG(raw)
		if err != nil {
			return nil, fmt.Errorf("template_b64 的模板圖片：%w", err)
		}
		return img, nil
	}
	if t.Template == "" {
		return nil, errors.New("找圖步驟需要 template 或 template_b64")
	}
	path := templatePath(t.Template, baseDir)
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		runLog().Warn("template file missing", "path", path)
		return nil, fmt.Errorf("找不到模板檔 %s", path)
	}
	if err != nil {
		runLog().Warn("template file unreadable", "path", path, "err", err)
		return nil, fmt.Errorf("打不開模板檔 %s：%w", path, err)
	}
	defer f.Close()
	img, err := imagematch.DecodePNGFrom(f)
	if err != nil {
		return nil, fmt.Errorf("模板檔 %s：%w", path, err)
	}
	return img, nil
}

func decodeBase64Image(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, ','); i >= 0 && strings.Contains(strings.ToLower(s[:i]), "base64") {
		s = s[i+1:]
	}
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', ' ', '\t':
			return -1
		default:
			return r
		}
	}, s)
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// locate resolves the pixel to click. skip is true when an image miss is ignored.
func (f flight) locate(ctx context.Context, step Step, templ *imagematch.Gray) (x, y int, skip bool, err error) {
	t := step.target()
	switch t.KindOrPoint() {
	case TargetPoint:
		return step.X, step.Y, false, nil
	case TargetCircle:
		x, y = PointInDisc(t.CX, t.CY, t.R, f.unit(), f.unit())
		return x, y, false, nil
	case TargetImage:
		return f.locateImage(ctx, t, templ)
	default:
		return 0, 0, false, fmt.Errorf("不認得的目標種類 %q", t.Kind)
	}
}

func (f flight) unit() float64 {
	if f.rand != nil {
		return f.rand()
	}
	return 0
}

func (f flight) locateImage(ctx context.Context, t Target, templ *imagematch.Gray) (int, int, bool, error) {
	if f.capturer == nil {
		return 0, 0, false, ErrNoCapturer
	}
	if templ == nil {
		return 0, 0, false, errors.New("模板圖片沒有載入")
	}
	mode := t.NotFoundOrSkip()
	threshold := t.EffectiveThreshold()
	poll := t.PollMs
	if poll <= 0 {
		poll = 100
	}
	var deadline time.Time
	if mode == OnNotFoundWait {
		deadline = f.clock().Add(time.Duration(t.TimeoutMs) * time.Millisecond)
	}
	for {
		if err := ctx.Err(); err != nil {
			return 0, 0, false, err
		}
		img, err := f.capturer.Capture()
		if err != nil {
			return 0, 0, false, err
		}
		screen := imagematch.FromImage(img)
		region := imageRegion(screen, t.Region)
		var best imagematch.ScaledResult
		if region.Empty() {
			// An empty region would mean "whole screen" to imagematch. The
			// user asked for a place that is not on this screen: a miss.
			runLog().Warn("search region is outside the screen", "region", t.Region, "screen_w", screen.W, "screen_h", screen.H)
			best.Score = -1
		} else {
			best, err = imagematch.FindBestScaledContext(ctx, screen, templ, region, threshold, nil)
			if err != nil {
				if isContextErr(err) {
					runLog().Info("image search cancelled")
				}
				return 0, 0, false, err
			}
		}
		runLog().Debug("image search", "score", best.Score, "scale", best.Scale, "threshold", threshold, "x", best.X, "y", best.Y)
		if best.Score >= threshold {
			x := best.X + best.W/2 + t.OffsetX
			y := best.Y + best.H/2 + t.OffsetY
			if x < 0 {
				x = 0
			}
			if y < 0 {
				y = 0
			}
			return x, y, false, nil
		}
		switch mode {
		case OnNotFoundSkip:
			return 0, 0, true, nil
		case OnNotFoundStop:
			return 0, 0, false, ErrImageNotFound
		case OnNotFoundWait:
			if t.TimeoutMs <= 0 || !f.clock().Before(deadline) {
				return 0, 0, false, ErrImageNotFound
			}
			if err := f.sleep(ctx, time.Duration(poll)*time.Millisecond); err != nil {
				return 0, 0, false, err
			}
		default:
			return 0, 0, false, fmt.Errorf("on_not_found 只能是 skip、wait 或 stop，現在是 %q", mode)
		}
	}
}

func (f flight) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now()
}

func imageRegion(screen *imagematch.Gray, reg *Region) image.Rectangle {
	full := image.Rect(0, 0, screen.W, screen.H)
	if reg == nil || reg.W <= 0 || reg.H <= 0 {
		return full
	}
	return image.Rect(reg.X, reg.Y, reg.X+reg.W, reg.Y+reg.H).Intersect(full)
}
