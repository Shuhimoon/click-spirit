package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Button is a mouse button name stored in a script.
type Button string

const (
	ButtonLeft   Button = "left"
	ButtonRight  Button = "right"
	ButtonMiddle Button = "middle"
)

// Valid reports whether b is left, right, or middle.
func (b Button) Valid() bool {
	switch b {
	case ButtonLeft, ButtonRight, ButtonMiddle:
		return true
	default:
		return false
	}
}

// Target kinds. An empty kind is a point at the step's X, Y.
const (
	TargetPoint  = "point"
	TargetCircle = "circle"
	TargetImage  = "image"
)

// What to do when an image template is not on screen.
// Empty means skip.
const (
	OnNotFoundSkip = "skip"
	OnNotFoundWait = "wait"
	OnNotFoundStop = "stop"
)

// DefaultImageThreshold is used when an image target omits threshold or sets 0.
const DefaultImageThreshold = 0.9

// Region is a search rectangle in capture pixels. Origin is the top-left of the capture.
type Region struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Target is an optional click location. Old scripts omit it and click X, Y.
type Target struct {
	Kind        string  `json:"kind"`
	CX          int     `json:"cx,omitempty"`
	CY          int     `json:"cy,omitempty"`
	R           int     `json:"r,omitempty"`
	Template    string  `json:"template,omitempty"`
	TemplateB64 string  `json:"template_b64,omitempty"`
	Threshold   float64 `json:"threshold,omitempty"`
	Region      *Region `json:"region,omitempty"`
	OffsetX     int     `json:"offset_x,omitempty"`
	OffsetY     int     `json:"offset_y,omitempty"`
	OnNotFound  string  `json:"on_not_found,omitempty"`
	TimeoutMs   int     `json:"timeout_ms,omitempty"`
	PollMs      int     `json:"poll_ms,omitempty"`
}

// KindOrPoint returns the target kind. Empty means a point.
func (t Target) KindOrPoint() string {
	if t.Kind == "" {
		return TargetPoint
	}
	return t.Kind
}

// EffectiveThreshold returns the image-match threshold. Zero means the default.
func (t Target) EffectiveThreshold() float64 {
	if t.Threshold <= 0 {
		return DefaultImageThreshold
	}
	return t.Threshold
}

// NotFoundOrSkip returns the image miss behavior. Empty means skip.
func (t Target) NotFoundOrSkip() string {
	if t.OnNotFound == "" {
		return OnNotFoundSkip
	}
	return t.OnNotFound
}

// Step is one click in a script.
// Clicks of 0 means one click. IntervalMs of 0 means the script default.
// Repeat of 0 or 1 runs the step once; a larger Repeat runs it that many
// times consecutively. The interval is applied after every repetition.
type Step struct {
	X          int     `json:"x"`
	Y          int     `json:"y"`
	Button     Button  `json:"button"`
	Clicks     int     `json:"clicks"`
	IntervalMs int     `json:"interval_ms"`
	HoldMs     int     `json:"hold_ms"`
	Repeat     int     `json:"repeat,omitempty"`
	Target     *Target `json:"target,omitempty"`
}

// target returns a copy of the step target. A nil target is a point.
func (s Step) target() Target {
	if s.Target == nil {
		return Target{}
	}
	return *s.Target
}

// EffectiveClicks returns the click count to perform. Zero means one.
func (s Step) EffectiveClicks() int {
	if s.Clicks == 0 {
		return 1
	}
	return s.Clicks
}

// EffectiveIntervalMs returns the delay after this step.
// Zero uses defaultMs, which is the script's default interval.
func (s Step) EffectiveIntervalMs(defaultMs int) int {
	if s.IntervalMs == 0 {
		return defaultMs
	}
	return s.IntervalMs
}

// EffectiveRepeat returns how many times this step runs before the next one.
// Zero and one both mean once.
func (s Step) EffectiveRepeat() int {
	if s.Repeat <= 1 {
		return 1
	}
	return s.Repeat
}

// Script is a click script. Repeat of 0 means loop forever.
type Script struct {
	Version           int    `json:"version"`
	Name              string `json:"name"`
	Steps             []Step `json:"steps"`
	Repeat            int    `json:"repeat"`
	DefaultIntervalMs int    `json:"default_interval_ms"`
	LoopIntervalMs    int    `json:"loop_interval_ms"`
	// StartDelayMs is the legacy fine-grained start pause. It still runs,
	// after the countdown, so older scripts behave as before.
	StartDelayMs int `json:"start_delay_ms,omitempty"`
	// StartDelaySec is 「幾秒後開始此腳本」: a visible countdown before the
	// first click. Nil (field missing in older files) means
	// DefaultStartDelaySec; 0 starts immediately.
	StartDelaySec *int `json:"start_delay_s,omitempty"`
	// EmergencyHotkey is an optional chord such as "F12" or "Ctrl+Shift+Esc".
	// The engine arms it when a hotkey backend is configured. Empty leaves the
	// current hotkey alone.
	EmergencyHotkey string `json:"emergency_hotkey,omitempty"`
	// BaseDir is the folder relative template paths are read from. Load sets
	// it to the script file's folder. It is not saved.
	BaseDir string `json:"-"`
}

// Validate checks the script. Steps must be non-empty. Numeric fields must
// be non-negative. Each button must be valid, X and Y must be >= 0, and
// clicks must be in 0..3 (0 means one click at run time).
func (s *Script) Validate() error {
	if s == nil {
		return errors.New("腳本是空的")
	}
	if len(s.Steps) == 0 {
		return errors.New("steps 不能是空的：腳本至少要有一個步驟")
	}
	if err := checkScriptNumbers(s); err != nil {
		return err
	}
	if s.EmergencyHotkey != "" {
		if _, err := ParseHotkey(s.EmergencyHotkey); err != nil {
			return fmt.Errorf("emergency_hotkey（緊急停止快捷鍵）看不懂：%w", err)
		}
	}
	for i, st := range s.Steps {
		if err := validateStep(i, st); err != nil {
			return err
		}
	}
	return nil
}

func validateStep(i int, st Step) error {
	n := i + 1 // the app numbers steps from 1
	if st.X < 0 || st.Y < 0 {
		return fmt.Errorf("第 %d 步的 x、y 不能小於 0（現在是 %d, %d）", n, st.X, st.Y)
	}
	switch {
	case st.IntervalMs < 0:
		return fmt.Errorf("第 %d 步的 interval_ms（點完後等待）不能小於 0", n)
	case st.HoldMs < 0:
		return fmt.Errorf("第 %d 步的 hold_ms（按住時間）不能小於 0", n)
	case st.HoldMs > MaxHoldMs:
		return fmt.Errorf("第 %d 步的 hold_ms（按住時間）最多 %d 毫秒，現在是 %d（Android 的手勢不能更長）", n, MaxHoldMs, st.HoldMs)
	case st.Repeat < 0:
		return fmt.Errorf("第 %d 步的 repeat（重複次數）不能小於 0", n)
	}
	if !st.Button.Valid() {
		return fmt.Errorf("第 %d 步的 button 只能是 left、right 或 middle，現在是 %q", n, st.Button)
	}
	if st.Clicks < 0 || st.Clicks > 3 {
		return fmt.Errorf("第 %d 步的 clicks（連點次數）要在 0 到 3 之間，現在是 %d", n, st.Clicks)
	}
	return validateTarget(n, st.Target)
}

func validateTarget(n int, t *Target) error {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case "", TargetPoint:
		return nil
	case TargetCircle:
		if t.CX < 0 || t.CY < 0 || t.R < 0 {
			return fmt.Errorf("第 %d 步的圓形範圍 cx、cy、r 不能小於 0", n)
		}
		return nil
	case TargetImage:
		if t.Template == "" && t.TemplateB64 == "" {
			return fmt.Errorf("第 %d 步是找圖片，但沒有 template（模板圖片）", n)
		}
		if t.Threshold < 0 || t.Threshold > 1 {
			return fmt.Errorf("第 %d 步的 threshold（相似度門檻）要在 0 到 1 之間，現在是 %g", n, t.Threshold)
		}
		switch t.OnNotFound {
		case "", OnNotFoundSkip, OnNotFoundWait, OnNotFoundStop:
		default:
			return fmt.Errorf("第 %d 步的 on_not_found 只能是 skip、wait 或 stop，現在是 %q", n, t.OnNotFound)
		}
		if t.TimeoutMs < 0 {
			return fmt.Errorf("第 %d 步的 timeout_ms（等待上限）不能小於 0", n)
		}
		if t.OnNotFound == OnNotFoundWait && t.TimeoutMs == 0 {
			return fmt.Errorf("第 %d 步設定找不到時等待，但 timeout_ms（等待上限）是 0；請填要等多少毫秒，例如 10000", n)
		}
		if t.PollMs < 0 {
			return fmt.Errorf("第 %d 步的 poll_ms（重找間隔）不能小於 0", n)
		}
		if t.Region != nil {
			r := t.Region
			if r.X < 0 || r.Y < 0 || r.W < 0 || r.H < 0 {
				return fmt.Errorf("第 %d 步的 region（搜尋範圍）x、y、w、h 不能小於 0", n)
			}
		}
		return nil
	default:
		return fmt.Errorf("第 %d 步的目標 kind 只能是 point、circle 或 image，現在是 %q", n, t.Kind)
	}
}

func (s *Script) Marshal() ([]byte, error) {
	if s == nil {
		return nil, errors.New("nil script")
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Unmarshal parses script JSON. A file without a "repeat" key runs once:
// Repeat 0 means "loop forever", and a hand-written script that simply
// leaves the key out must not turn into an endless click loop.
// A UTF-8 byte-order mark (left by Windows Notepad) is ignored. Content after
// the script and repeated keys are refused, since only one of the copies
// would be used.
func Unmarshal(data []byte) (*Script, error) {
	if rest, ok := bytes.CutPrefix(data, []byte("\xEF\xBB\xBF")); ok {
		scriptLog().Debug("script starts with a UTF-8 BOM; ignoring it")
		data = rest
	}
	if first := firstByte(data); first != 0 && first != '{' {
		scriptLog().Warn("script json is not an object", "first", string(first))
		return nil, fmt.Errorf("腳本最外層要是一個物件 {…}，現在開頭是 %q", string(first))
	}
	var s Script
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		scriptLog().Warn("script json rejected", "err", err, "bytes", len(data))
		return nil, explainJSONError(data, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		scriptLog().Warn("script json has trailing content", "offset", dec.InputOffset())
		return nil, fmt.Errorf("腳本後面多出其他內容（第 %d 個位元組之後），一個檔案只能放一個腳本", dec.InputOffset())
	}
	if where, key, ok := duplicateKey(data); ok {
		scriptLog().Warn("script json repeats a key", "where", where, "key", key)
		return nil, fmt.Errorf("%s的 %q 欄位重複出現，只能寫一次", where, key)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err == nil {
		if _, ok := keys["repeat"]; !ok {
			scriptLog().Info("script has no repeat; running it once", "name", s.Name)
			s.Repeat = 1
		}
	}
	scriptLog().Debug("script parsed", "name", s.Name, "steps", len(s.Steps), "repeat", s.Repeat)
	return &s, nil
}

func firstByte(data []byte) byte {
	t := bytes.TrimLeft(data, " \t\r\n")
	if len(t) == 0 {
		return 0
	}
	return t[0]
}

// duplicateKey walks the JSON and returns where the first repeated object
// key is ("腳本" or "第 N 步") and the key.
func duplicateKey(data []byte) (where, key string, found bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var walk func(at string, inSteps bool) bool
	walk = func(at string, inSteps bool) bool {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		d, ok := tok.(json.Delim)
		if !ok {
			return false
		}
		switch d {
		case '{':
			seen := map[string]bool{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return false
				}
				k, _ := kt.(string)
				if seen[k] {
					where, key, found = at, k, true
					return true
				}
				seen[k] = true
				if walk(at, at == "腳本" && k == "steps") {
					return true
				}
			}
		case '[':
			for i := 0; dec.More(); i++ {
				child := at
				if inSteps {
					child = fmt.Sprintf("第 %d 步", i+1)
				}
				if walk(child, false) {
					return true
				}
			}
		}
		_, _ = dec.Token() // the closing } or ]
		return false
	}
	walk("腳本", false)
	return where, key, found
}

// scriptJSONError shows a Chinese message but keeps the encoding/json error
// for errors.As, without printing its Go type names.
type scriptJSONError struct {
	msg string
	err error
}

func (e *scriptJSONError) Error() string { return e.msg }
func (e *scriptJSONError) Unwrap() error { return e.err }

// explainJSONError turns encoding/json errors into a Chinese message. The
// original error stays wrapped for errors.As.
func explainJSONError(data []byte, err error) error {
	msg := err.Error()
	if name, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
		return &scriptJSONError{fmt.Sprintf("%s裡有不認得的欄位 %s，可能是打錯字", stepOfError(data), name), err}
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		field := typeErr.Field
		where := "腳本"
		if rest, ok := strings.CutPrefix(field, "steps."); ok {
			where, field = stepOfError(data), rest
		}
		if field == "" {
			return &scriptJSONError{fmt.Sprintf("腳本最外層要是一個物件 {…}，現在是%s", jsonKindName(typeErr.Value)), err}
		}
		return &scriptJSONError{fmt.Sprintf("%s的 %s 要是%s，現在是%s", where, field, goTypeName(typeErr.Type.String()), jsonKindName(typeErr.Value)), err}
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return &scriptJSONError{fmt.Sprintf("腳本不是正確的 JSON（第 %d 個位元組附近）", syntaxErr.Offset), err}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return &scriptJSONError{"腳本的 JSON 沒寫完（可能少了 } 或 ]）", err}
	}
	return fmt.Errorf("腳本不是正確的 JSON：%w", err)
}

// stepOfError decodes the steps one at a time and names the first one that
// does not decode ("第 N 步"), or "腳本" when no single step is to blame.
func stepOfError(data []byte) string {
	var raw struct {
		Steps []json.RawMessage `json:"steps"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return "腳本"
	}
	for i, r := range raw.Steps {
		var st Step
		dec := json.NewDecoder(bytes.NewReader(r))
		dec.DisallowUnknownFields()
		if dec.Decode(&st) != nil {
			return fmt.Sprintf("第 %d 步", i+1)
		}
	}
	return "腳本"
}

// goTypeName names a Go type the way a script author thinks of it.
func goTypeName(t string) string {
	switch strings.TrimPrefix(t, "*") {
	case "int", "int64", "float64", "float32":
		return "數字"
	case "string", "core.Button":
		return "文字（加雙引號）"
	case "bool":
		return " true 或 false"
	case "[]core.Step":
		return "陣列 [ … ]"
	default:
		return "物件 { … }"
	}
}

// jsonKindName names the JSON value that was found.
func jsonKindName(v string) string {
	switch {
	case v == "string":
		return "文字"
	case v == "number" || strings.HasPrefix(v, "number "):
		return "數字"
	case v == "bool":
		return " true/false"
	case v == "array":
		return "陣列"
	case v == "object":
		return "物件"
	default:
		return " " + v
	}
}

// Save writes the script as indented JSON.
func (s *Script) Save(path string) error {
	b, err := s.Marshal()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Load reads a script from path and remembers its folder in BaseDir, so a
// relative template path is read next to the script. It does not validate.
func Load(path string) (*Script, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		scriptLog().Warn("script file missing", "path", path)
		return nil, fmt.Errorf("找不到腳本檔 %s", path)
	}
	if err != nil {
		scriptLog().Warn("script file unreadable", "path", path, "err", err)
		return nil, fmt.Errorf("讀不到腳本檔 %s：%w", path, err)
	}
	s, err := Unmarshal(b)
	if err != nil {
		return nil, err
	}
	if abs, aerr := filepath.Abs(path); aerr == nil {
		s.BaseDir = filepath.Dir(abs)
	} else {
		s.BaseDir = filepath.Dir(path)
	}
	scriptLog().Debug("script loaded", "path", path, "base_dir", s.BaseDir)
	return s, nil
}

// NewSample returns a small script that shows every field.
func NewSample() *Script {
	return &Script{
		Version:           1,
		Name:              "示範腳本",
		Repeat:            1,
		DefaultIntervalMs: 100,
		LoopIntervalMs:    500,
		StartDelaySec:     intPtr(DefaultStartDelaySec),
		Steps: []Step{
			{X: 100, Y: 200, Button: ButtonLeft, Clicks: 1, IntervalMs: 50, HoldMs: 0},
			{X: 300, Y: 400, Button: ButtonRight, Clicks: 2, IntervalMs: 0, HoldMs: 30},
		},
	}
}

// MaxHoldMs is the longest press a step may hold. Android's accessibility
// gestures cannot be longer than 60 s, so desktop scripts share the limit.
const MaxHoldMs = 60000

// MinInfiniteGapMs is the shortest wait after a click in an endless script
// (Repeat 0). It keeps a script with every interval at 0 from firing
// thousands of clicks per second, which leaves no time to reach Stop.
const MinInfiniteGapMs = 10

// DefaultStartDelaySec is the countdown used when start_delay_s is missing.
const DefaultStartDelaySec = 3

// MaxStartDelaySec caps the countdown at one hour.
const MaxStartDelaySec = 3600

// MaxStartDelayMs caps the legacy extra start pause at one hour too.
const MaxStartDelayMs = 3_600_000

// EffectiveStartDelaySec is the countdown length in whole seconds.
func (s *Script) EffectiveStartDelaySec() int {
	if s == nil || s.StartDelaySec == nil {
		return DefaultStartDelaySec
	}
	return *s.StartDelaySec
}

// SetStartDelaySec stores an explicit countdown (0 = start immediately).
func (s *Script) SetStartDelaySec(n int) {
	s.StartDelaySec = &n
}

func intPtr(n int) *int { return &n }

// StartDelay returns a pointer for Script.StartDelaySec literals.
func StartDelay(sec int) *int { return &sec }

func checkScriptNumbers(s *Script) error {
	switch {
	case s.Version < 0 || s.Version > ScriptVersion:
		return fmt.Errorf("version 是 %d，這個版本的點擊精靈只看得懂 %d", s.Version, ScriptVersion)
	case s.Repeat < 0:
		return errors.New("repeat（重複次數）不能小於 0（0 代表無限重複）")
	case s.DefaultIntervalMs < 0:
		return errors.New("default_interval_ms（預設間隔）不能小於 0")
	case s.LoopIntervalMs < 0:
		return errors.New("loop_interval_ms（每輪間隔）不能小於 0")
	case s.StartDelayMs < 0:
		return errors.New("start_delay_ms（開始前額外等待）不能小於 0")
	case s.StartDelayMs > MaxStartDelayMs:
		return fmt.Errorf("start_delay_ms（開始前額外等待）最多 %d 毫秒（1 小時），現在是 %d", MaxStartDelayMs, s.StartDelayMs)
	case s.StartDelaySec != nil && (*s.StartDelaySec < 0 || *s.StartDelaySec > MaxStartDelaySec):
		return fmt.Errorf("start_delay_s（開始倒數秒數）要在 0 到 %d 之間，現在是 %d", MaxStartDelaySec, *s.StartDelaySec)
	}
	return nil
}

// ScriptVersion is the newest script format this build understands. 0 is
// accepted as the same format (files written before the field existed).
const ScriptVersion = 1
