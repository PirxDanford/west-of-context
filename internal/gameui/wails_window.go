package gameui

import (
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"io/fs"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed frontend/*
var frontendAssets embed.FS

type SessionMetadata struct {
	GameID        string `json:"gameId"`
	GameVersion   string `json:"gameVersion"`
	StoryID       string `json:"storyId"`
	StateRevision uint64 `json:"stateRevision"`
	ActionCount   uint64 `json:"actionCount"`
}

type DashboardData struct {
	Connection      ConnectionStatus `json:"connection"`
	StorylineCount  int              `json:"storylineCount"`
	LatestOperation string           `json:"latestOperation"`
	LatestOutcome   string           `json:"latestOutcome"`
	SceneSequence   uint64           `json:"sceneSequence"`
	View            string           `json:"view"`
	Session         *SessionMetadata `json:"session,omitempty"`
}

type ScenePresentation struct {
	GameID        string `json:"gameId"`
	StateRevision uint64 `json:"stateRevision"`
	MIMEType      string `json:"mimeType"`
	DataBase64    string `json:"dataBase64"`
}

type WailsWindow struct {
	engine     *game.Engine
	controller *Controller
	connection ConnectionActions
	ctx        context.Context
}

func NewWailsWindow(engine *game.Engine, controller *Controller, connection ConnectionActions) *WailsWindow {
	return &WailsWindow{engine: engine, controller: controller, connection: connection}
}

func (w *WailsWindow) Run() error {
	assets, err := fs.Sub(frontendAssets, "frontend")
	if err != nil {
		return err
	}
	return wails.Run(&options.App{
		Title:            "West of Context",
		Width:            1080,
		Height:           760,
		MinWidth:         780,
		MinHeight:        600,
		BackgroundColour: options.NewRGB(11, 19, 18),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{w},
		OnStartup:        w.onStartup,
		OnShutdown:       w.onShutdown,
	})
}

func (w *WailsWindow) onStartup(ctx context.Context) {
	w.ctx = ctx
	w.controller.initializeAudio()
	w.controller.ShowLibrary()
}

func (w *WailsWindow) onShutdown(context.Context) {
	w.ctx = nil
}

func (w *WailsWindow) GetDashboardState() DashboardData {
	state := w.controller.Snapshot()
	connection := ConnectionStatus{Message: "MCP listener status unavailable"}
	if w.connection.Status != nil {
		connection = w.connection.Status()
	}
	data := DashboardData{
		Connection:      connection,
		StorylineCount:  state.StorylineCount,
		LatestOperation: state.LastOperation,
		LatestOutcome:   state.LastOutcome,
		View:            string(state.View),
	}
	if state.View == ViewGame && state.GameID != "" {
		data.SceneSequence = w.controller.SceneImageSequence(state.GameID)
		context, err := w.engine.GetGameContext(state.GameID)
		if err != nil {
			data.View = string(ViewLibrary)
			data.LatestOperation = "Selected game is unavailable"
			return data
		}
		actionCount, err := w.engine.GetGameActionCount(state.GameID)
		if err != nil {
			data.View = string(ViewLibrary)
			data.LatestOperation = "Selected game is unavailable"
			return data
		}
		data.Session = &SessionMetadata{
			GameID:        context.GameID,
			GameVersion:   context.GameVersion,
			StoryID:       context.StoryID,
			StateRevision: context.StateRevision,
			ActionCount:   actionCount,
		}
	}
	return data
}

func (w *WailsWindow) GetScenePresentation() *ScenePresentation {
	state := w.controller.Snapshot()
	if state.View != ViewGame || state.GameID == "" {
		return nil
	}
	context, err := w.engine.GetGameContext(state.GameID)
	if err != nil {
		return nil
	}
	artifact, ok := w.controller.GetSceneImage(state.GameID)
	if !ok || artifact.StateRevision != context.StateRevision {
		return nil
	}
	return &ScenePresentation{
		GameID:        artifact.GameID,
		StateRevision: artifact.StateRevision,
		MIMEType:      artifact.MIMEType,
		DataBase64:    base64.StdEncoding.EncodeToString(artifact.Data),
	}
}

func (w *WailsWindow) CopyMCPSetup(useLAN bool) error {
	if w.ctx == nil || w.connection.CopySetup == nil {
		return errors.New("MCP connection setup is unavailable")
	}
	setup, err := w.connection.CopySetup(useLAN)
	if err != nil {
		return errors.New("could not create MCP setup; check listener status")
	}
	if err := runtime.ClipboardSetText(w.ctx, setup); err != nil {
		return errors.New("could not copy MCP setup to the clipboard")
	}
	return nil
}

func (w *WailsWindow) RotatePairingToken() error {
	if w.connection.RotateToken == nil {
		return errors.New("pairing-token rotation is unavailable")
	}
	if err := w.connection.RotateToken(); err != nil {
		return errors.New("could not rotate the pairing token; check the OS credential store")
	}
	return nil
}

func (w *WailsWindow) SetLANAccess(enabled bool) error {
	if w.connection.SetLANAccess == nil {
		return errors.New("LAN access controls are unavailable")
	}
	if err := w.connection.SetLANAccess(enabled); err != nil {
		return errors.New("could not change LAN access; local connections remain available")
	}
	return nil
}
