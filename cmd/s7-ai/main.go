package main

import (
	"context"
	"flag"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"image"
	"log"
	"os"
	"path/filepath"
	"s7-ai-studio/internal/service"
	"s7-ai-studio/internal/ui"
	"s7-ai-studio/internal/update"
	"s7-ai-studio/platform"
	"time"
)

var version = "1.4.1"

func main() {
	smokeDir := flag.String("smoke-test", "", "验证自有回环演示并保存证据后退出")
	flag.Parse()
	if update.CanInstall() {
		if err := update.Cleanup(); err != nil {
			log.Printf("更新清理告警: %v", err)
		}
	}
	platform.Setup()
	platform.PrewarmFonts()
	a := app.NewWithID("com.s7aistudio.desktop")
	platform.ConfigureApp(a)
	opts := service.Options{}
	if *smokeDir != "" {
		opts.RecordDir = filepath.Join(*smokeDir, "records")
	}
	c := service.New(opts)
	d := ui.NewDesktop(a, c, version)
	d.Show()
	result := make(chan error, 1)
	if *smokeDir != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			e := runSmoke(ctx, c, func() image.Image {
				tick := time.NewTicker(50 * time.Millisecond)
				defer tick.Stop()
				for {
					var im image.Image
					fyne.DoAndWait(func() { im = d.CaptureVerifiedDemo() })
					if usableSmokeImage(im) {
						return im
					}
					select {
					case <-ctx.Done():
						return nil
					case <-tick.C:
					}
				}
			}, *smokeDir)
			result <- e
			fyne.Do(a.Quit)
		}()
	}
	a.Run()
	closeErr := d.Shutdown()
	if closeErr != nil {
		log.Printf("保存记录失败: %v", closeErr)
	}
	if *smokeDir != "" {
		select {
		case e := <-result:
			if e != nil {
				log.Printf("GUI 验证失败: %v", e)
				os.Exit(1)
			}
		default:
			log.Print("GUI 验证被中断")
			os.Exit(1)
		}
	}
	if closeErr != nil {
		os.Exit(1)
	}
}

// Reject blank captures; the UI must also have applied the verified demo revision.
func usableSmokeImage(im image.Image) bool {
	if im == nil {
		return false
	}
	b := im.Bounds()
	if b.Dx() < 64 || b.Dy() < 64 {
		return false
	}
	r0, g0, b0, a0 := im.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y += max(1, b.Dy()/32) {
		for x := b.Min.X; x < b.Max.X; x += max(1, b.Dx()/32) {
			r, g, bl, a := im.At(x, y).RGBA()
			if r != r0 || g != g0 || bl != b0 || a != a0 {
				return true
			}
		}
	}
	return false
}
