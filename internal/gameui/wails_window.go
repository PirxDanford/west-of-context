package gameui

import (
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"sync"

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
	StartedAt     string `json:"startedAt,omitempty"`
	LastPlayedAt  string `json:"lastPlayedAt,omitempty"`
}

type LiveAction struct {
	Number  uint64 `json:"number"`
	Command string `json:"command"`
	Outcome string `json:"outcome"`
	Status  string `json:"status"`
}

type LiveScene struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Exits       []string `json:"exits,omitempty"`
	Entities    []string `json:"entities,omitempty"`
}

func formatExit(exit game.Exit) string {
	if exit.Name == "" {
		return exit.Direction + ": unexplored"
	}
	return exit.Direction + ": " + exit.Name
}

const liveActionLimit = 12

type DashboardData struct {
	Connection      ConnectionStatus          `json:"connection"`
	StorylineCount  int                       `json:"storylineCount"`
	LatestOperation string                    `json:"latestOperation"`
	LatestOutcome   string                    `json:"latestOutcome"`
	SceneSequence   uint64                    `json:"sceneSequence"`
	View            string                    `json:"view"`
	Session         *SessionMetadata          `json:"session,omitempty"`
	Scene           *LiveScene                `json:"scene,omitempty"`
	DiscoveredMap   []game.DiscoveredLocation `json:"discoveredMap,omitempty"`
	Puzzles         []game.PuzzleView         `json:"puzzles,omitempty"`
	AvailableExits  []game.Exit               `json:"availableExits,omitempty"`
	Playtest        bool                      `json:"playtest,omitempty"`
	RecentActions   []LiveAction              `json:"recentActions,omitempty"`
}

type ScenePresentation struct {
	GameID        string `json:"gameId"`
	StateRevision uint64 `json:"stateRevision"`
	MIMEType      string `json:"mimeType"`
	DataBase64    string `json:"dataBase64"`
}

type WailsWindow struct {
	engine            *game.Engine
	controller        *Controller
	connection        ConnectionActions
	playtest          bool
	ctx               context.Context
	reportMu          sync.Mutex
	reportSession     uint64
	nextReportSession uint64
	diagnosticReport  string
	replayMu          sync.Mutex
	replayCancel      context.CancelFunc
	replaySession     uint64
	replayTimeline    *ReplayTimeline
	replaySteps       []ReplayStep
	replayFrames      map[int]string
}

func NewWailsWindow(engine *game.Engine, controller *Controller, connection ConnectionActions) *WailsWindow {
	return &WailsWindow{engine: engine, controller: controller, connection: connection}
}

func (w *WailsWindow) EnablePlaytestControls() {
	w.playtest = true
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
	state := w.controller.Snapshot()
	if state.View != ViewGame || state.GameID == "" {
		w.controller.ShowLibrary()
	}
}

func (w *WailsWindow) onShutdown(context.Context) {
	w.ctx = nil
	w.reportMu.Lock()
	w.reportSession = 0
	w.diagnosticReport = ""
	w.reportMu.Unlock()
	w.replayMu.Lock()
	if w.replayCancel != nil {
		w.replayCancel()
	}
	w.replayTimeline = nil
	w.replaySteps = nil
	w.replayFrames = nil
	w.replayMu.Unlock()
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
		Playtest:        w.playtest,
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
		scene := &LiveScene{Name: context.Location.Name, Description: context.Location.Description}
		for _, exit := range context.Location.Exits {
			scene.Exits = append(scene.Exits, formatExit(exit))
		}
		for _, entity := range context.Location.Entities {
			scene.Entities = append(scene.Entities, entity.Name)
		}
		data.Scene = scene
		data.DiscoveredMap = context.DiscoveredMap
		data.Puzzles = context.Location.Puzzles
		data.AvailableExits = context.Location.Exits
		if actionCount > 0 {
			from := uint64(1)
			if actionCount > liveActionLimit {
				from = actionCount - liveActionLimit + 1
			}
			to := actionCount
			if actions, err := w.engine.ListGameActions(state.GameID, game.HistoryQuery{From: &from, To: &to}); err == nil {
				for i := len(actions) - 1; i >= 0; i-- {
					data.RecentActions = append(data.RecentActions, LiveAction{
						Number:  actions[i].ActionNumber,
						Command: actions[i].Command,
						Outcome: actions[i].Outcome,
						Status:  string(actions[i].Status),
					})
				}
			}
		}
		for _, summary := range w.engine.ListGames() {
			if summary.ID == context.GameID {
				data.Session.StartedAt = summary.CreatedAt
				data.Session.LastPlayedAt = summary.UpdatedAt
				break
			}
		}
	}
	return data
}

func (w *WailsWindow) PlayAction(gameID, action, target, answer string) (game.ActionResult, error) {
	if !w.playtest {
		return game.ActionResult{}, errors.New("direct play controls are available only in an isolated playtest")
	}
	state := w.controller.Snapshot()
	if state.View != ViewGame || state.GameID != gameID {
		return game.ActionResult{}, errors.New("the selected game has changed; refresh and try again")
	}
	var result game.ActionResult
	var err error
	switch action {
	case "move":
		result, err = w.engine.Move(gameID, target, game.VerbosityNormal)
	case "answer":
		result, err = w.engine.AnswerPuzzle(gameID, target, answer, game.VerbosityNormal)
	case "hint":
		result, err = w.engine.RequestPuzzleHint(gameID, target, game.VerbosityNormal)
	default:
		return game.ActionResult{}, errors.New("unsupported play action")
	}
	if result.ActionNumber > 0 {
		w.controller.RecordAction(gameID, result.ActionNumber)
		w.controller.SetLastOutcome(result.Outcome)
		w.controller.SetLastOperation(fmt.Sprintf("Action %d %s", result.ActionNumber, result.Status))
	}
	return result, err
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

func (w *WailsWindow) RevokePairingToken() error {
	if w.connection.RevokeToken == nil {
		return errors.New("pairing-token revocation is unavailable")
	}
	if err := w.connection.RevokeToken(); err != nil {
		return errors.New("could not revoke the pairing token; check the OS credential store")
	}
	return nil
}

func (w *WailsWindow) SetMCPPort(port int) error {
	if w.connection.SetPort == nil {
		return errors.New("MCP port controls are unavailable")
	}
	if err := w.connection.SetPort(port); err != nil {
		return errors.New("could not use that port; it may be in use. The previous port is unchanged")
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

func (w *WailsWindow) DecideMCPAccess(id uint64, approve bool) error {
	if w.connection.Decide == nil {
		return errors.New("connection approval is unavailable")
	}
	if err := w.connection.Decide(id, approve); err != nil {
		return errors.New("connection approval is no longer available")
	}
	return nil
}

func (w *WailsWindow) ReleaseMCPAccess() error {
	if w.connection.Release == nil {
		return errors.New("connection release is unavailable")
	}
	if err := w.connection.Release(); err != nil {
		return errors.New("could not release connection access")
	}
	return nil
}
