package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"image"

	"github.com/click-spirit/click-spirit/core"
	"github.com/click-spirit/click-spirit/core/imagematch"
	"github.com/click-spirit/click-spirit/platform"
)

func main() {
	os.Exit(run(os.Args))
}

// Exit codes: 0 done, 1 error, 2 wrong usage, 130 stopped by Ctrl+C (the
// usual code for a program ended by SIGINT).
const (
	exitOK      = 0
	exitError   = 1
	exitUsage   = 2
	exitStopped = 130
)

// quietLevel is above every slog level: without -v the command prints only
// its own Chinese messages, not the English log lines behind them.
const quietLevel = slog.Level(100)

// setupLogs reads -v (info) or -vv (debug) right after the program name and
// sends logs to stderr. Without them no log lines are shown.
func setupLogs(args []string) []string {
	level := quietLevel
	for len(args) > 1 && (args[1] == "-v" || args[1] == "-vv") {
		if args[1] == "-vv" {
			level = slog.LevelDebug
		} else if level > slog.LevelInfo {
			level = slog.LevelInfo
		}
		args = append([]string{args[0]}, args[2:]...)
	}
	core.SetLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
	cliLog().Debug("cli start", "args", args[1:], "log_level", level.String())
	return args
}

func cliLog() *slog.Logger { return core.Logger("cmd/clicker") }

func run(args []string) int {
	args = setupLogs(args)
	if len(args) < 2 {
		usage()
		return 2
	}
	switch args[1] {
	case "sample":
		return cmdSample(args[2:])
	case "validate":
		return cmdValidate(args[2:])
	case "run":
		return cmdRun(args[2:])
	case "pos":
		return cmdPos()
	case "match":
		return cmdMatch(args[2:])
	case "-h", "-help", "--help", "help":
		usage()
		return 0
	default:
		cliLog().Warn("unknown command", "cmd", args[1])
		fmt.Fprintf(os.Stderr, "未知指令 %q\n", args[1])
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `點擊精靈 clicker

用法:
  clicker [-v|-vv] 指令 …   （-v 顯示一般 log，-vv 再加 debug log，寫到 stderr）
  clicker sample [-f] -o file.json
  clicker validate file.json
  clicker run [-dry-run] [-screen 寬x高] file.json
  clicker pos
  clicker match [-threshold 0.9] 模板.png 截圖.png   （也可以是 JPEG）

run 會在收到 Ctrl+C 時停止。腳本的 emergency_hotkey 會在非 dry-run 時武裝。
-dry-run 只印出動作，不移動游標；會用 -screen 或偵測到的螢幕大小檢查點是否在螢幕內。
sample 不會覆寫已存在的檔案，除非加 -f。
validate 也會打開找圖步驟的模板圖片（相對路徑從腳本所在資料夾找）。
結束碼：0 完成、1 錯誤、2 用法不對、130 被 Ctrl+C 停止。
pos 印出游標座標；此平台若不支援會結束並回傳錯誤。
match 在截圖裡找模板，印出 JSON。找到且沒有錯誤時結束碼為 0。
`)
}

func cmdSample(args []string) int {
	fs := flag.NewFlagSet("sample", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	out := fs.String("o", "", "輸出 JSON 路徑")
	force := fs.Bool("f", false, "檔案已存在時覆寫")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *out == "" {
		fmt.Fprintln(os.Stderr, "sample: 需要 -o 路徑")
		return 2
	}
	if _, err := os.Stat(*out); err == nil && !*force {
		cliLog().Warn("sample target exists", "path", *out)
		fmt.Fprintf(os.Stderr, "sample: %s 已存在，沒有覆寫；要覆寫請加 -f\n", *out)
		return exitError
	}
	cliLog().Debug("writing sample", "path", *out, "force", *force)
	if err := core.NewSample().Save(*out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(*out)
	return 0
}

func cmdValidate(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "validate: 需要一個 JSON 檔")
		return 2
	}
	s, err := core.Load(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := s.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := s.CheckTemplates(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cliLog().Info("script valid", "file", args[0], "steps", len(s.Steps))
	fmt.Println("ok")
	return 0
}

func cmdRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dry := fs.Bool("dry-run", false, "只記錄點擊，不控制游標")
	screen := fs.String("screen", "", "dry-run 時用來檢查座標的螢幕大小，寬x高")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var screenW, screenH int
	if *screen != "" {
		w, h, err := core.ParseScreenSize(*screen)
		if err != nil {
			fmt.Fprintln(os.Stderr, "run: -screen", err)
			return exitUsage
		}
		screenW, screenH = w, h
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "run: 需要一個 JSON 檔")
		return 2
	}
	script, err := core.Load(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := script.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, "驗證失敗:", err)
		return 1
	}
	if err := script.CheckTemplates(); err != nil {
		fmt.Fprintln(os.Stderr, "驗證失敗:", err)
		return 1
	}

	var clicker core.Clicker
	if *dry {
		if screenW == 0 {
			screenW, screenH = detectScreen()
		}
		clicker = dryClicker{w: screenW, h: screenH}
		if screenW > 0 {
			fmt.Printf("dry-run（螢幕 %dx%d）\n", screenW, screenH)
		} else {
			fmt.Println("dry-run（不知道螢幕大小，不檢查座標）")
		}
	} else {
		clicker, err = platform.New()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("backend", platform.Name())
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runner := &core.Runner{
		Clicker: clicker,
		OnEvent: printEvent,
	}
	if cap, ok := clicker.(core.ScreenCapturer); ok {
		runner.Capturer = cap
	}
	if !*dry && script.EmergencyHotkey != "" {
		src, herr := platform.NewHotkey(script.EmergencyHotkey)
		if herr != nil {
			fmt.Fprintln(os.Stderr, herr)
			return 1
		}
		if herr = src.Start(func() { runner.Stop() }); herr != nil {
			src.Stop()
			fmt.Fprintln(os.Stderr, herr)
			return 1
		}
		defer src.Stop()
	}
	cliLog().Info("running script", "file", fs.Arg(0), "dry_run", *dry)
	err = runner.Run(ctx, script)
	if err != nil {
		if errors.Is(err, core.ErrStopped) {
			fmt.Println("已停止")
			return exitStopped
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("完成")
	return 0
}

func cmdPos() int {
	c, err := platform.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	loc, ok := c.(core.CursorLocator)
	if !ok {
		fmt.Fprintln(os.Stderr, "此平台不支援讀取游標座標")
		return 1
	}
	x, y, err := loc.CursorPos()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("%d %d\n", x, y)
	return 0
}

func printEvent(ev core.Event) {
	fmt.Printf("event kind=%s loop=%d step=%d rep=%d x=%d y=%d button=%s\n",
		ev.Kind, ev.Loop, ev.StepIndex, ev.Repetition, ev.Step.X, ev.Step.Y, ev.Step.Button)
	if ev.Err != nil {
		fmt.Printf("event error %s\n", ev.Err.Error())
	}
}

// dryClicker prints actions instead of doing them. With a known screen size
// it also reports points off the screen, like a real run would.
type dryClicker struct{ w, h int }

func (d dryClicker) ScreenSize() (int, int, error) { return d.w, d.h, nil }

// detectScreen asks the real backend for the screen size, for dry-run checks.
// 0, 0 means unknown.
func detectScreen() (int, int) {
	c, err := platform.New()
	if err != nil {
		cliLog().Debug("no backend for dry-run screen size", "err", err)
		return 0, 0
	}
	if cl, ok := c.(interface{ Close() error }); ok {
		defer cl.Close()
	}
	sz, ok := c.(core.ScreenSizer)
	if !ok {
		return 0, 0
	}
	w, h, err := sz.ScreenSize()
	if err != nil {
		cliLog().Debug("screen size unknown", "err", err)
		return 0, 0
	}
	cliLog().Debug("dry-run screen size", "w", w, "h", h)
	return w, h
}

func (dryClicker) MoveTo(x, y int) error {
	fmt.Printf("move %d %d\n", x, y)
	return nil
}

func (dryClicker) Click(b core.Button, count, holdMs int) error {
	fmt.Printf("click %s x%d hold %dms\n", b, count, holdMs)
	return nil
}

func cmdMatch(args []string) int {
	fs := flag.NewFlagSet("match", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	th := fs.Float64("threshold", 0.9, "分數門檻，0 到 1；0 時用 0.9")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "match: 需要模板圖與截圖（PNG 或 JPEG）")
		return 2
	}
	if *th < 0 || *th > 1 {
		cliLog().Warn("match threshold out of range", "threshold", *th)
		fmt.Fprintf(os.Stderr, "match: -threshold 要在 0 到 1 之間，現在是 %g\n", *th)
		return 2
	}
	templ, err := loadImage(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	screen, err := loadImage(fs.Arg(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	hit := imagematch.MatchImages(screen, templ, *th)
	cliLog().Info("match done", "found", hit.Found, "score", hit.Score, "error", hit.Error)
	fmt.Println(hit.JSON())
	if hit.Error != "" || !hit.Found {
		return 1
	}
	return 0
}

// loadImage reads a PNG or JPEG file.
func loadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("找不到圖片檔 %s", path)
	}
	if err != nil {
		return nil, fmt.Errorf("打不開圖片檔 %s：%w", path, err)
	}
	defer f.Close()
	img, err := imagematch.DecodeImage(f)
	if err != nil {
		return nil, fmt.Errorf("%s：%w", path, err)
	}
	cliLog().Debug("image loaded", "path", path, "size", img.Bounds().Size())
	return img, nil
}
