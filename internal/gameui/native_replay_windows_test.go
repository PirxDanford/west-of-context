//go:build windows

package gameui

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	winoptions "github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

func TestNativeReplayView(t *testing.T) {
	if os.Getenv("WEST_OF_CONTEXT_NATIVE_REPLAY_TEST") != "1" {
		t.Skip("set WEST_OF_CONTEXT_NATIVE_REPLAY_TEST=1 to run the WebView2 replay test")
	}
	goruntime.LockOSThread()
	defer goruntime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()
	engine := game.NewEngine("1.4.0")
	started, err := engine.StartGame(game.Storyline{
		ID: "native-test", Version: "1.0.0", Title: "Native Test", StartLocation: "start",
		Locations: map[string]game.Location{"start": {ID: "start", Name: "Starting room", Description: "A visible scene."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sourceImage := image.NewRGBA(image.Rect(0, 0, 20, 20))
	draw.Draw(sourceImage, sourceImage.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	var source bytes.Buffer
	if err := png.Encode(&source, sourceImage); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.AddPresentationArtifact(started.ID, started.StateRevision, "image/png", source.Bytes(), false, 1); err != nil {
		t.Fatal(err)
	}
	controller := NewController()
	controller.ShowGame(started.ID)
	window := NewWailsWindow(engine, controller, ConnectionActions{})
	assets, err := fs.Sub(frontendAssets, "frontend")
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan string, 1)
	var timer *time.Timer
	err = wails.Run(&options.App{
		Title:       "Replay rendering test",
		Width:       1080,
		Height:      760,
		StartHidden: true,
		AssetServer: &assetserver.Options{Assets: assets},
		Windows:     &winoptions.Options{WebviewUserDataPath: t.TempDir()},
		Bind:        []interface{}{window},
		OnStartup: func(ctx context.Context) {
			window.ctx = ctx
			runtime.EventsOn(ctx, "native-replay-test", func(data ...interface{}) {
				message := "missing test result"
				if len(data) > 0 {
					message = fmt.Sprint(data[0])
				}
				select {
				case result <- message:
				default:
				}
				runtime.Quit(ctx)
			})
			timer = time.AfterFunc(30*time.Second, func() {
				select {
				case result <- "native replay test timed out":
				default:
				}
				runtime.Quit(ctx)
			})
		},
		OnDomReady: func(ctx context.Context) {
			runtime.WindowExecJS(ctx, fmt.Sprintf(`(async () => {
				try {
					const backend = window.go.gameui.WailsWindow;
					const session = await backend.BeginReplayReview(%q);
					const preview = await backend.GetReplayPreview(session, 0, {});
					if (preview.sceneName !== 'Starting room' || preview.sceneText !== 'A visible scene.') throw new Error('incorrect replay projection');
					const frame = await renderReplayPlayView(preview);
					await backend.StoreReplayFrame(session, 0, frame);
					window.runtime.EventsEmit('native-replay-test', 'ok');
				} catch (error) {
					window.runtime.EventsEmit('native-replay-test', String(error));
				}
			})();`, started.ID))
		},
	})
	if timer != nil {
		timer.Stop()
	}
	if err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-result:
		if message != "ok" {
			t.Fatal(message)
		}
	default:
		t.Fatal("native replay test returned without a result")
	}
	frame, err := base64.StdEncoding.DecodeString(window.replayFrames[0])
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := png.Decode(bytes.NewReader(frame))
	if err != nil || rendered.Bounds().Dx() != replayVideoWidth || rendered.Bounds().Dy() != replayVideoHeight {
		t.Fatalf("invalid native replay frame: %v", err)
	}
	redPixels := 0
	for y := 0; y < replayVideoHeight; y++ {
		for x := 0; x < replayVideoWidth; x++ {
			r, g, b, _ := rendered.At(x, y).RGBA()
			if r > 0xf000 && g < 0x1000 && b < 0x1000 {
				redPixels++
			}
		}
	}
	if redPixels < 1000 {
		t.Fatalf("saved image missing from native replay frame (%d red pixels)", redPixels)
	}
	if os.Getenv("WEST_OF_CONTEXT_REPLAY_ENCODER") != "" {
		err = ExportReplayVideo(context.Background(), filepath.Join(t.TempDir(), "native-replay.mp4"), *window.replayTimeline,
			ReplayExportSettings{Pacing: "fast"}, []string{window.replayFrames[0]}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
}
