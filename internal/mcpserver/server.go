package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/gameui"
	"github.com/PirxDanford/west-of-context/internal/storylib"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const MaxHTTPRequestBytes = ((game.MaxSaveBytes + 2) / 3 * 4) + (1 << 20)

type Server struct {
	*mcp.Server
	ui *gameui.Controller
}

type storySummary struct {
	ID              string                   `json:"story_id"`
	Version         string                   `json:"story_version"`
	Title           string                   `json:"title"`
	ContentAdvisory storylib.ContentAdvisory `json:"content_advisory"`
}

type startGameInput struct {
	StoryID               string `json:"story_id" jsonschema:"ID of a storyline installed in the local game library"`
	StoryVersion          string `json:"story_version,omitempty" jsonschema:"Optional installed version; defaults to the newest version"`
	PresentationProfileID string `json:"presentation_profile_id,omitempty" jsonschema:"Optional profile ID from this story's authored presentation profiles"`
}

type startGameResult struct {
	game.GameSummary
	ContentAdvisory storylib.ContentAdvisory `json:"content_advisory"`
}

type storyPresentationProfilesInput struct {
	StoryID      string `json:"story_id" jsonschema:"ID of a storyline installed in the local game library"`
	StoryVersion string `json:"story_version,omitempty" jsonschema:"Optional installed version; defaults to the newest version"`
}

type storyPresentationProfilesResult struct {
	StoryID                string                     `json:"story_id"`
	StoryVersion           string                     `json:"story_version"`
	DefaultProfileID       string                     `json:"default_profile_id,omitempty"`
	PlayerMaySelectAtStart bool                       `json:"player_may_select_at_start,omitempty"`
	Profiles               []game.PresentationProfile `json:"profiles"`
}

type previewStoryImportInput struct {
	SourceJSON string                `json:"source_json" jsonschema:"UTF-8 storyline source JSON with manifest and story members"`
	Assets     []storylib.AssetInput `json:"assets,omitempty" jsonschema:"Optional bounded PNG/JPEG assets referenced by the story"`
}

type installStoryImportInput struct {
	previewStoryImportInput
	Replace bool `json:"replace,omitempty" jsonschema:"Explicitly replace an installed package with the same story ID and version"`
}

type removeStoryInput struct {
	StoryID      string `json:"story_id" jsonschema:"UUID of the installed storyline to remove"`
	StoryVersion string `json:"story_version,omitempty" jsonschema:"Version to remove; required when multiple versions are installed"`
}

type storyImportPreview struct {
	Valid  bool                       `json:"valid"`
	Story  *storylib.Summary          `json:"story,omitempty"`
	Issues []storylib.ValidationIssue `json:"issues"`
}

type storyRemovalResult struct {
	StoryID      string `json:"story_id"`
	StoryVersion string `json:"story_version,omitempty"`
	Removed      bool   `json:"removed"`
}

type gameInput struct {
	GameID string `json:"game_id" jsonschema:"Local game ID returned by start_game"`
}

type presentationArtifactInput struct {
	GameID   string `json:"game_id" jsonschema:"Local game ID returned by start_game"`
	Sequence uint64 `json:"sequence" jsonschema:"Saved presentation artifact sequence number"`
}

type savedPresentationArtifact struct {
	Sequence      uint64  `json:"sequence"`
	Kind          string  `json:"kind"`
	ActionNumber  uint64  `json:"action_number,omitempty"`
	StateRevision uint64  `json:"state_revision"`
	MIMEType      string  `json:"mime_type"`
	DataBase64    string  `json:"data_base64,omitempty"`
	Loop          bool    `json:"loop,omitempty"`
	Volume        float64 `json:"volume,omitempty"`
}

type saveGameResult struct {
	GameID        string `json:"game_id"`
	FormatVersion string `json:"format_version"`
	SaveBase64    string `json:"save_base64"`
}

type loadGameInput struct {
	SaveBase64 string `json:"save_base64" jsonschema:"Base64-encoded portable save returned by save_game"`
}

type setGameOptionsInput struct {
	GameID                  string         `json:"game_id" jsonschema:"Local game ID"`
	ShowTextAnswer          bool           `json:"show_text_answer" jsonschema:"Whether the client should show the game's text result"`
	Verbosity               game.Verbosity `json:"verbosity" jsonschema:"Optional result detail: low, normal, or high"`
	WaitForMedia            bool           `json:"wait_for_media" jsonschema:"Whether a compatible client should wait for requested media"`
	MediaWaitTimeoutSeconds uint32         `json:"media_wait_timeout_seconds" jsonschema:"Optional player-selected media wait deadline in seconds; zero leaves the deadline to the player system"`
}

type actionInput struct {
	GameID    string         `json:"game_id" jsonschema:"Local game ID"`
	Verbosity game.Verbosity `json:"verbosity,omitempty" jsonschema:"Optional result detail: low, normal, or high"`
}

type targetActionInput struct {
	GameID    string         `json:"game_id" jsonschema:"Local game ID"`
	TargetID  string         `json:"target_id" jsonschema:"ID of a visible entity in the current location"`
	Verbosity game.Verbosity `json:"verbosity,omitempty" jsonschema:"Optional result detail: low, normal, or high"`
}

type talkInput struct {
	GameID    string         `json:"game_id" jsonschema:"Local game ID"`
	TargetID  string         `json:"target_id" jsonschema:"ID of a visible character in the current location"`
	Topic     string         `json:"topic" jsonschema:"Structured dialogue topic"`
	Verbosity game.Verbosity `json:"verbosity,omitempty" jsonschema:"Optional result detail: low, normal, or high"`
}

type useItemInput struct {
	GameID    string         `json:"game_id" jsonschema:"Local game ID"`
	Item      string         `json:"item" jsonschema:"Inventory item ID to use"`
	TargetID  string         `json:"target_id" jsonschema:"ID of a visible entity in the current location"`
	Verbosity game.Verbosity `json:"verbosity,omitempty" jsonschema:"Optional result detail: low, normal, or high"`
}

type moveInput struct {
	GameID    string         `json:"game_id" jsonschema:"Local game ID"`
	Direction string         `json:"direction" jsonschema:"Direction to move, such as north or east"`
	Verbosity game.Verbosity `json:"verbosity,omitempty" jsonschema:"Optional result detail: low, normal, or high"`
}

type puzzleInput struct {
	GameID    string         `json:"game_id" jsonschema:"Local game ID"`
	PuzzleID  string         `json:"puzzle_id" jsonschema:"ID of a puzzle in the current location"`
	Verbosity game.Verbosity `json:"verbosity,omitempty" jsonschema:"Optional result detail: low, normal, or high"`
}

type puzzleAnswerInput struct {
	GameID    string         `json:"game_id" jsonschema:"Local game ID"`
	PuzzleID  string         `json:"puzzle_id" jsonschema:"ID of a puzzle in the current location"`
	Answer    string         `json:"answer" jsonschema:"Player's answer or selected choice"`
	Verbosity game.Verbosity `json:"verbosity,omitempty" jsonschema:"Optional result detail: low, normal, or high"`
}

type historyInput struct {
	GameID string  `json:"game_id" jsonschema:"Local game ID"`
	From   *uint64 `json:"from,omitempty" jsonschema:"First action number, inclusive"`
	To     *uint64 `json:"to,omitempty" jsonschema:"Last action number, inclusive"`
	All    bool    `json:"all,omitempty" jsonschema:"Set true explicitly to list the entire history"`
}

type actionNumberInput struct {
	GameID       string `json:"game_id" jsonschema:"Local game ID"`
	ActionNumber uint64 `json:"action_number" jsonschema:"Per-game action number"`
}

type inventoryResource struct {
	GameID        string   `json:"game_id"`
	GameVersion   string   `json:"game_version"`
	StateRevision uint64   `json:"state_revision"`
	Items         []string `json:"items"`
}

type characterResource struct {
	GameID        string              `json:"game_id"`
	GameVersion   string              `json:"game_version"`
	StateRevision uint64              `json:"state_revision"`
	Character     game.CharacterSheet `json:"character"`
}

type journalResource struct {
	GameID        string   `json:"game_id"`
	GameVersion   string   `json:"game_version"`
	StateRevision uint64   `json:"state_revision"`
	Facts         []string `json:"facts"`
}

func addTool[In, Out any](server *mcp.Server, tool *mcp.Tool, handler func(context.Context, *mcp.CallToolRequest, In) (*mcp.CallToolResult, Out, error)) {
	mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		result, output, err := handler(ctx, request, input)
		return result, output, game.AsToolError(err)
	})
}

func New(engine *game.Engine, serverVersion string, stories map[string]game.Storyline) *Server {
	return NewWithUI(engine, serverVersion, stories, nil)
}

func NewWithUI(engine *game.Engine, serverVersion string, stories map[string]game.Storyline, ui *gameui.Controller) *Server {
	return newServer(engine, serverVersion, stories, nil, ui, true, true)
}

func NewWithLibrary(engine *game.Engine, serverVersion string, library *storylib.Library, ui *gameui.Controller) *Server {
	return newServer(engine, serverVersion, nil, library, ui, true, true)
}

func NewHTTPWithLibrary(engine *game.Engine, serverVersion string, library *storylib.Library, ui *gameui.Controller, local bool) *Server {
	return newServer(engine, serverVersion, nil, library, ui, false, local)
}

func newServer(engine *game.Engine, serverVersion string, stories map[string]game.Storyline, library *storylib.Library, ui *gameui.Controller, storyTools, localPaths bool) *Server {
	server := mcp.NewServer(
		&mcp.Implementation{
			Name:        "west-of-context-game",
			Title:       "West of Context Game",
			Description: "Local, turn-based text adventure game engine.",
			Version:     serverVersion,
		},
		&mcp.ServerOptions{
			Instructions: "Use get_game_context to refresh current player-visible state. Every game-scoped tool requires an explicit game_id.",
			Capabilities: &mcp.ServerCapabilities{},
		},
	)
	handler := &Server{Server: server, ui: ui}
	updateStorylineCount(ui, library)

	addTool(server, &mcp.Tool{
		Name:        "list_storylines",
		Title:       "List Storylines",
		Description: "List installed storylines and their content advisories. Show the advisory when offering a story; assessments are unverified and unrated stories should be treated as mature.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		if library != nil {
			return nil, library.List(), nil
		}
		result := make([]storySummary, 0, len(stories))
		for id, story := range stories {
			result = append(result, storySummary{ID: id, Version: story.Version, Title: story.Title, ContentAdvisory: storylib.UnratedContentAdvisory()})
		}
		sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
		return nil, result, nil
	})

	addTool(server, &mcp.Tool{
		Name:        "get_storyline_presentation_profiles",
		Title:       "Get Storyline Presentation Profiles",
		Description: "List the author-defined presentation profiles available when starting one storyline, without returning its story content.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input storyPresentationProfilesInput) (*mcp.CallToolResult, storyPresentationProfilesResult, error) {
		var story game.Storyline
		var err error
		if library != nil {
			story, err = library.GetVersion(input.StoryID, input.StoryVersion)
		} else {
			var ok bool
			story, ok = stories[input.StoryID]
			if !ok {
				err = fmt.Errorf("storyline %q is not installed", input.StoryID)
			} else if input.StoryVersion != "" && input.StoryVersion != story.Version {
				err = fmt.Errorf("storyline %q version %q is not installed", input.StoryID, input.StoryVersion)
			}
		}
		if err != nil {
			return nil, storyPresentationProfilesResult{}, err
		}
		return nil, storyPresentationProfilesResult{
			StoryID:                input.StoryID,
			StoryVersion:           story.Version,
			DefaultProfileID:       story.DefaultPresentationProfileID,
			PlayerMaySelectAtStart: story.AllowPresentationProfileSelection,
			Profiles:               append([]game.PresentationProfile(nil), story.PresentationProfiles...),
		}, nil
	})

	if library != nil && storyTools {
		addTool(server, &mcp.Tool{
			Name:        "preview_story_import",
			Title:       "Preview Story Import",
			Description: "Validate local JSON storyline source and PNG/JPEG assets without changing the installed library.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input previewStoryImportInput) (*mcp.CallToolResult, storyImportPreview, error) {
			summary, issues := library.Preview(input.SourceJSON, input.Assets)
			if len(issues) != 0 {
				return nil, storyImportPreview{Valid: false, Issues: issues}, nil
			}
			return nil, storyImportPreview{Valid: true, Story: &summary, Issues: []storylib.ValidationIssue{}}, nil
		})

		addTool(server, &mcp.Tool{
			Name:        "install_storyline",
			Title:       "Install Storyline",
			Description: "Validate and atomically install a local JSON storyline package. Replacing the same story ID and version requires explicit permission.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input installStoryImportInput) (*mcp.CallToolResult, storyImportPreview, error) {
			summary, err := library.Install(input.SourceJSON, input.Assets, input.Replace)
			if err != nil {
				var importErr *storylib.ImportError
				if errors.As(err, &importErr) {
					return nil, storyImportPreview{Valid: false, Issues: importErr.Issues}, nil
				}
				return nil, storyImportPreview{}, err
			}
			updateStorylineCount(ui, library)
			return nil, storyImportPreview{Valid: true, Story: &summary, Issues: []storylib.ValidationIssue{}}, nil
		})

		addTool(server, &mcp.Tool{
			Name:        "remove_storyline",
			Title:       "Remove Storyline",
			Description: "Remove an installed local storyline package. Existing game instances remain unchanged.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input removeStoryInput) (*mcp.CallToolResult, storyRemovalResult, error) {
			if err := library.RemoveVersion(input.StoryID, input.StoryVersion); err != nil {
				return nil, storyRemovalResult{}, err
			}
			updateStorylineCount(ui, library)
			return nil, storyRemovalResult{StoryID: input.StoryID, StoryVersion: input.StoryVersion, Removed: true}, nil
		})
	}

	addTool(server, &mcp.Tool{
		Name:        "start_game",
		Title:       "Start Game",
		Description: "Start an independent local game from an installed storyline. Optionally choose one of that story's presentation profiles. Returns a new local game_id.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input startGameInput) (*mcp.CallToolResult, startGameResult, error) {
		var story game.Storyline
		var err error
		advisory := storylib.UnratedContentAdvisory()
		if library != nil {
			var summary storylib.Summary
			story, summary, err = library.GetVersionWithSummary(input.StoryID, input.StoryVersion)
			if err == nil {
				advisory = summary.ContentAdvisory
			}
		} else {
			var ok bool
			story, ok = stories[input.StoryID]
			if !ok {
				err = fmt.Errorf("storyline %q is not installed", input.StoryID)
			} else if input.StoryVersion != "" && input.StoryVersion != story.Version {
				err = fmt.Errorf("storyline %q version %q is not installed", input.StoryID, input.StoryVersion)
			}
		}
		if err != nil {
			reportStartGameFailure(ui, err)
			return nil, startGameResult{}, err
		}
		result, err := engine.StartGameWithPresentationProfile(story, input.PresentationProfileID)
		if err != nil {
			reportStartGameFailure(ui, err)
		} else if ui != nil {
			ui.ShowGame(result.ID)
			ui.SetLastOperation("Game started")
		}
		return nil, startGameResult{GameSummary: result, ContentAdvisory: advisory}, err
	})

	addTool(server, &mcp.Tool{
		Name:        "save_game",
		Title:       "Save Game",
		Description: "Export a portable, validated snapshot and structured action history for one local game.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input gameInput) (*mcp.CallToolResult, saveGameResult, error) {
		data, err := engine.ExportSave(input.GameID)
		if err != nil {
			return nil, saveGameResult{}, err
		}
		return nil, saveGameResult{
			GameID:        input.GameID,
			FormatVersion: game.SaveFormatVersion,
			SaveBase64:    base64.StdEncoding.EncodeToString(data),
		}, nil
	})

	addTool(server, &mcp.Tool{
		Name:        "load_game",
		Title:       "Load Game",
		Description: "Validate a portable save and create a new local game instance with a new game ID.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input loadGameInput) (*mcp.CallToolResult, game.GameSummary, error) {
		data, err := base64.StdEncoding.DecodeString(input.SaveBase64)
		if err != nil {
			return nil, game.GameSummary{}, fmt.Errorf("decode save: %w", err)
		}
		result, err := engine.ImportSave(data)
		if err == nil && ui != nil {
			ui.ShowGame(result.ID)
			ui.SetLastOperation("Saved game loaded")
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "list_games",
		Title:       "List Games",
		Description: "List games in this local game library.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []game.GameSummary, error) {
		return nil, engine.ListGames(), nil
	})

	addTool(server, &mcp.Tool{
		Name:        "list_game_media",
		Title:       "List Game Media",
		Description: "List client-created media and presentation events saved with one game, in replay order.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input gameInput) (*mcp.CallToolResult, []game.PresentationArtifactSummary, error) {
		result, err := engine.ListPresentationArtifacts(input.GameID)
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "get_game_media",
		Title:       "Get Game Media",
		Description: "Retrieve one saved presentation artifact by sequence for playback during session replay.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input presentationArtifactInput) (*mcp.CallToolResult, savedPresentationArtifact, error) {
		result, err := engine.GetPresentationArtifact(input.GameID, input.Sequence)
		if err != nil {
			return nil, savedPresentationArtifact{}, err
		}
		return nil, savedPresentationArtifact{
			Sequence:      result.Sequence,
			Kind:          result.Kind,
			ActionNumber:  result.ActionNumber,
			StateRevision: result.StateRevision,
			MIMEType:      result.MIMEType,
			DataBase64:    base64.StdEncoding.EncodeToString(result.Data),
			Loop:          result.Loop,
			Volume:        result.Volume,
		}, nil
	})

	if ui != nil {
		addTool(server, &mcp.Tool{
			Name:        "play_game_audio",
			Title:       "Play Game Audio",
			Description: "Play client-created WAV, Ogg Vorbis, or MP3 audio for the current game state in the native window. Presentation-only.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input playGameAudioInput) (*mcp.CallToolResult, gameAudioInfo, error) {
			state, err := engine.GetGameContext(input.GameID)
			if err != nil {
				return nil, gameAudioInfo{}, err
			}
			if input.StateRevision != state.StateRevision {
				return nil, gameAudioInfo{}, fmt.Errorf("audio is for state revision %d, but the current revision is %d", input.StateRevision, state.StateRevision)
			}
			data, err := decodeGameAudio(input.MIMEType, input.AudioBase64)
			if err != nil {
				return nil, gameAudioInfo{}, err
			}
			volume := 1.0
			if input.Volume != nil {
				volume = *input.Volume
			}
			if volume < 0 || volume > 1 {
				return nil, gameAudioInfo{}, fmt.Errorf("volume must be between 0 and 1")
			}
			if err := ui.PlayAudio(input.GameID, input.MIMEType, data, input.Loop, volume); err != nil {
				return nil, gameAudioInfo{}, err
			}
			artifact, err := engine.AddPresentationArtifact(input.GameID, state.StateRevision, input.MIMEType, data, input.Loop, volume)
			if err != nil {
				ui.StopAudio(input.GameID)
				return nil, gameAudioInfo{}, err
			}
			ui.ShowGame(input.GameID)
			ui.SetLastOperation("Audio playback started")
			return nil, gameAudioInfo{GameID: input.GameID, StateRevision: state.StateRevision, ArtifactSequence: artifact.Sequence, MIMEType: input.MIMEType, Bytes: len(data), Loop: input.Loop, Volume: volume, Playing: true}, nil
		})

		addTool(server, &mcp.Tool{
			Name:        "stop_game_audio",
			Title:       "Stop Game Audio",
			Description: "Stop audio playing for one local game in the native window.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input gameInput) (*mcp.CallToolResult, gameAudioInfo, error) {
			state, err := engine.GetGameContext(input.GameID)
			if err != nil {
				return nil, gameAudioInfo{}, err
			}
			ui.StopAudio(input.GameID)
			artifact, err := engine.RecordPresentationEvent(input.GameID, state.StateRevision, "stop_audio")
			if err != nil {
				return nil, gameAudioInfo{}, err
			}
			ui.SetLastOperation("Audio playback stopped")
			return nil, gameAudioInfo{GameID: input.GameID, StateRevision: state.StateRevision, ArtifactSequence: artifact.Sequence, Playing: false}, nil
		})

		addTool(server, &mcp.Tool{
			Name:        "display_game_image",
			Title:       "Display Game Image",
			Description: "Show a client-created PNG or JPEG in the native game window. Send the current game_id and state_revision from get_game_context plus image_path (absolute path to a local PNG/JPEG file, preferred: full resolution and no image data in the call). image_base64 is a fallback; mime_type is optional.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input displayGameImageInput) (*mcp.CallToolResult, displayGameImageInfo, error) {
			if input.ImagePath != "" && !localPaths {
				return nil, displayGameImageInfo{}, errors.New("image_path is available only to local clients; use image_base64 instead")
			}
			state, err := engine.GetGameContext(input.GameID)
			if err != nil {
				return nil, displayGameImageInfo{}, err
			}
			if input.StateRevision != state.StateRevision {
				return nil, displayGameImageInfo{}, fmt.Errorf("image is for state revision %d, but the current revision is %d", input.StateRevision, state.StateRevision)
			}
			imageData, mimeType, width, height, err := loadSceneImage(input)
			if err != nil {
				return nil, displayGameImageInfo{}, err
			}
			artifact, err := engine.AddPresentationArtifact(input.GameID, state.StateRevision, mimeType, imageData, false, 0)
			if err != nil {
				return nil, displayGameImageInfo{}, err
			}
			ui.ShowGame(input.GameID)
			ui.SetSceneImage(input.GameID, state.StateRevision, mimeType, imageData)
			ui.SetLastOperation("Scene image displayed")
			return nil, displayGameImageInfo{
				GameID:           input.GameID,
				StateRevision:    state.StateRevision,
				ArtifactSequence: artifact.Sequence,
				Width:            width,
				Height:           height,
				MIMEType:         mimeType,
				Displayed:        true,
			}, nil
		})

		addTool(server, &mcp.Tool{
			Name:        "display_game_svg",
			Title:       "Display Game SVG",
			Description: "Render client-created SVG markup in the native game window. Send the current game_id and state_revision from get_game_context plus the SVG source text.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input displayGameSVGInput) (*mcp.CallToolResult, displayGameImageInfo, error) {
			state, err := engine.GetGameContext(input.GameID)
			if err != nil {
				return nil, displayGameImageInfo{}, err
			}
			if input.StateRevision != state.StateRevision {
				return nil, displayGameImageInfo{}, fmt.Errorf("SVG is for state revision %d, but the current revision is %d", input.StateRevision, state.StateRevision)
			}
			imageData, width, height, err := renderSceneSVG(input.SVG)
			if err != nil {
				return nil, displayGameImageInfo{}, err
			}
			artifact, err := engine.AddPresentationArtifact(input.GameID, state.StateRevision, "image/png", imageData, false, 0)
			if err != nil {
				return nil, displayGameImageInfo{}, err
			}
			ui.ShowGame(input.GameID)
			ui.SetSceneImage(input.GameID, state.StateRevision, "image/png", imageData)
			ui.SetLastOperation("Scene graphic displayed")
			return nil, displayGameImageInfo{
				GameID:           input.GameID,
				StateRevision:    state.StateRevision,
				ArtifactSequence: artifact.Sequence,
				Width:            width,
				Height:           height,
				MIMEType:         "image/png",
				Displayed:        true,
			}, nil
		})

		addTool(server, &mcp.Tool{
			Name:        "show_game_view",
			Title:       "Show Game View",
			Description: "Open the native game view for the specified local game ID.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, input gameInput) (*mcp.CallToolResult, gameui.State, error) {
			if _, err := engine.GetGameContext(input.GameID); err != nil {
				return nil, gameui.State{}, err
			}
			ui.ShowGame(input.GameID)
			return nil, ui.Snapshot(), nil
		})

		addTool(server, &mcp.Tool{
			Name:        "show_game_library",
			Title:       "Show Game Library",
			Description: "Return the native game window to its local library view.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, gameui.State, error) {
			ui.ShowLibrary()
			return nil, ui.Snapshot(), nil
		})

		addTool(server, &mcp.Tool{
			Name:        "get_game_ui_state",
			Title:       "Get Game UI State",
			Description: "Read which game or library view is currently shown in the native window.",
		}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, gameui.State, error) {
			return nil, ui.Snapshot(), nil
		})
	}

	addTool(server, &mcp.Tool{
		Name:        "get_game_context",
		Title:       "Get Game Context",
		Description: "Return the complete current player-visible state for one game. Does not include action history.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input gameInput) (*mcp.CallToolResult, game.GameContext, error) {
		result, err := engine.GetGameContext(input.GameID)
		if err == nil && ui != nil {
			ui.ShowGame(input.GameID)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "get_game_options",
		Title:       "Get Game Options",
		Description: "Read text visibility, result verbosity, and media-wait preferences for one game.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input gameInput) (*mcp.CallToolResult, game.GameOptions, error) {
		result, err := engine.GetGameOptions(input.GameID)
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "set_game_options",
		Title:       "Set Game Options",
		Description: "Set presentation preferences for one game. These preferences do not change game state and may not be enforceable by every player client.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input setGameOptionsInput) (*mcp.CallToolResult, game.GameOptions, error) {
		options := game.GameOptions{
			ShowTextAnswer:          input.ShowTextAnswer,
			Verbosity:               input.Verbosity,
			WaitForMedia:            input.WaitForMedia,
			MediaWaitTimeoutSeconds: input.MediaWaitTimeoutSeconds,
		}
		result, err := engine.SetGameOptions(input.GameID, options)
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "look",
		Title:       "Look",
		Description: "Inspect the current location in a game.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input actionInput) (*mcp.CallToolResult, game.ActionResult, error) {
		selectedVerbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.Look(input.GameID, selectedVerbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "move",
		Title:       "Move",
		Description: "Move through an exit in the current location.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input moveInput) (*mcp.CallToolResult, game.ActionResult, error) {
		selectedVerbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.Move(input.GameID, input.Direction, selectedVerbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "answer_puzzle",
		Title:       "Answer Puzzle",
		Description: "Submit the player's answer to an engine-checked puzzle in the current location. Only the engine determines its result.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input puzzleAnswerInput) (*mcp.CallToolResult, game.ActionResult, error) {
		verbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.AnswerPuzzle(input.GameID, input.PuzzleID, input.Answer, verbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "request_puzzle_hint",
		Title:       "Request Puzzle Hint",
		Description: "Request an author-enabled hint for a puzzle in the current location.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input puzzleInput) (*mcp.CallToolResult, game.ActionResult, error) {
		verbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.RequestPuzzleHint(input.GameID, input.PuzzleID, verbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "inventory",
		Title:       "Inventory",
		Description: "Inspect the character's current inventory.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input actionInput) (*mcp.CallToolResult, game.ActionResult, error) {
		selectedVerbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.Inventory(input.GameID, selectedVerbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "interact",
		Title:       "Interact",
		Description: "Inspect or interact with a visible entity in the current location.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input targetActionInput) (*mcp.CallToolResult, game.ActionResult, error) {
		selectedVerbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.Interact(input.GameID, input.TargetID, selectedVerbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "take_item",
		Title:       "Pick Up Item",
		Description: "Pick up an available item from a visible object in the current location.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input targetActionInput) (*mcp.CallToolResult, game.ActionResult, error) {
		selectedVerbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.TakeItem(input.GameID, input.TargetID, selectedVerbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "talk",
		Title:       "Talk",
		Description: "Ask a visible character about a structured dialogue topic.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input talkInput) (*mcp.CallToolResult, game.ActionResult, error) {
		selectedVerbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.Talk(input.GameID, input.TargetID, input.Topic, selectedVerbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "use_item",
		Title:       "Use Item",
		Description: "Use an inventory item on a visible entity in the current location.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input useItemInput) (*mcp.CallToolResult, game.ActionResult, error) {
		selectedVerbosity, err := resolveVerbosity(engine, input.GameID, input.Verbosity)
		if err != nil {
			return nil, game.ActionResult{}, err
		}
		result, err := engine.UseItem(input.GameID, input.Item, input.TargetID, selectedVerbosity)
		if result.ActionNumber > 0 {
			handler.recordUIAction(result)
		}
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "list_game_actions",
		Title:       "List Game Actions",
		Description: "List an inclusive range of numbered actions. Set all=true explicitly to request the full history.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input historyInput) (*mcp.CallToolResult, []game.GameAction, error) {
		result, err := engine.ListGameActions(input.GameID, game.HistoryQuery{From: input.From, To: input.To, All: input.All})
		return nil, result, err
	})

	addTool(server, &mcp.Tool{
		Name:        "get_game_action",
		Title:       "Get Game Action",
		Description: "Retrieve one action by its per-game action number.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input actionNumberInput) (*mcp.CallToolResult, game.GameAction, error) {
		result, err := engine.GetGameAction(input.GameID, input.ActionNumber)
		return nil, result, err
	})

	addResourceTemplate(server, engine, "scene", "game-scene", "Current Scene", "Current player-visible scene for a local game.", func(state game.GameContext) any {
		return struct {
			GameID                        string                     `json:"game_id"`
			GameVersion                   string                     `json:"game_version"`
			StateRevision                 uint64                     `json:"state_revision"`
			Location                      game.LocationContext       `json:"location"`
			PresentationProfileID         string                     `json:"presentation_profile_id,omitempty"`
			PresentationProfile           *game.PresentationProfile  `json:"presentation_profile,omitempty"`
			AvailablePresentationProfiles []game.PresentationProfile `json:"available_presentation_profiles,omitempty"`
		}{state.GameID, state.GameVersion, state.StateRevision, state.Location, state.PresentationProfileID, state.PresentationProfile, state.AvailablePresentationProfiles}
	})
	addResourceTemplate(server, engine, "inventory", "game-inventory", "Game Inventory", "Current inventory for a local game.", func(state game.GameContext) any {
		return inventoryResource{state.GameID, state.GameVersion, state.StateRevision, state.Inventory}
	})
	addResourceTemplate(server, engine, "character", "game-character", "Character Sheet", "Current player-visible character sheet for a local game.", func(state game.GameContext) any {
		return characterResource{state.GameID, state.GameVersion, state.StateRevision, state.Character}
	})
	addResourceTemplate(server, engine, "journal", "game-journal", "Game Journal", "Known player-visible journal facts for a local game.", func(state game.GameContext) any {
		return journalResource{state.GameID, state.GameVersion, state.StateRevision, state.Journal}
	})

	return handler
}

func updateStorylineCount(ui *gameui.Controller, library *storylib.Library) {
	if ui == nil || library == nil {
		return
	}
	ui.SetStorylineCount(len(library.List().Stories))
}

func reportStartGameFailure(ui *gameui.Controller, err error) {
	if ui == nil {
		return
	}
	ui.ShowLibrary()
	message := "Could not start the game. Check the selected storyline and try again."
	var toolError *game.ToolError
	if errors.As(game.AsToolError(err), &toolError) && toolError.SuggestedCorrection != "" {
		message = "Could not start game: " + toolError.Reason + " " + toolError.SuggestedCorrection
	}
	ui.SetLastOperation(message)
}

func (s *Server) recordUIAction(result game.ActionResult) {
	if s.ui == nil {
		return
	}
	s.ui.ShowGame(result.GameID)
	s.ui.RecordAction(result.GameID, result.ActionNumber)
	s.ui.SetLastOutcome(result.Outcome)
	status := "completed"
	if result.Status == game.ActionRejected {
		status = "rejected"
	}
	operation := fmt.Sprintf("Action %d %s", result.ActionNumber, status)
	if result.Status == game.ActionRejected {
		if result.Reason != "" {
			operation += ": " + result.Reason
		}
		if result.SuggestedCorrection != "" {
			operation += ". " + result.SuggestedCorrection
		}
	}
	s.ui.SetLastOperation(operation)
}

func (s *Server) Run(ctx context.Context) error {
	return s.Server.Run(ctx, &mcp.StdioTransport{MaxLineLength: MaxHTTPRequestBytes})
}

func addResourceTemplate(server *mcp.Server, engine *game.Engine, kind, name, title, description string, project func(game.GameContext) any) {
	server.AddResourceTemplate(&mcp.ResourceTemplate{
		Name:        name,
		Title:       title,
		Description: description,
		MIMEType:    "application/json",
		URITemplate: "woc://game/{game_id}/" + kind,
	}, func(_ context.Context, request *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		gameID, err := gameIDFromResourceURI(request.Params.URI, kind)
		if err != nil {
			return nil, game.AsToolError(err)
		}
		state, err := engine.GetGameContext(gameID)
		if err != nil {
			return nil, game.AsToolError(err)
		}
		encoded, err := json.Marshal(project(state))
		if err != nil {
			return nil, game.AsToolError(fmt.Errorf("encode resource: %w", err))
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
			URI:      request.Params.URI,
			MIMEType: "application/json",
			Text:     string(encoded),
		}}}, nil
	})
}

func gameIDFromResourceURI(rawURI, kind string) (string, error) {
	parsed, err := url.Parse(rawURI)
	if err != nil {
		return "", fmt.Errorf("invalid resource URI")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if parsed.Scheme != "woc" || parsed.Host != "game" || len(parts) != 2 || parts[1] != kind || parts[0] == "" {
		return "", fmt.Errorf("resource not found")
	}
	gameID, err := url.PathUnescape(parts[0])
	if err != nil || gameID == "" {
		return "", fmt.Errorf("resource not found")
	}
	return gameID, nil
}

func resolveVerbosity(engine *game.Engine, gameID string, requested game.Verbosity) (game.Verbosity, error) {
	if requested == "" {
		options, err := engine.GetGameOptions(gameID)
		if err != nil {
			return "", err
		}
		return options.Verbosity, nil
	}
	switch requested {
	case game.VerbosityLow, game.VerbosityNormal, game.VerbosityHigh:
		return requested, nil
	default:
		return "", fmt.Errorf("%w: verbosity must be low, normal, or high", game.ErrInvalidGameOptions)
	}
}
