package gameui

import "sync"

type View string

const (
	ViewLibrary View = "library"
	ViewGame    View = "game"
)

type State struct {
	View           View   `json:"view"`
	GameID         string `json:"game_id,omitempty"`
	ActionTracker  uint64 `json:"action_tracker"`
	StorylineCount int    `json:"storyline_count"`
	LastOutcome    string `json:"last_outcome,omitempty"`
	LastOperation  string `json:"last_operation,omitempty"`
}

type SceneImage struct {
	GameID        string
	StateRevision uint64
	MIMEType      string
	Data          []byte
	Sequence      uint64
}

type ConnectionErrorCategory string

const (
	ConnectionErrorCredentialStore ConnectionErrorCategory = "credential store unavailable"
	ConnectionErrorListenerStart   ConnectionErrorCategory = "listener could not start"
	ConnectionErrorListenerStopped ConnectionErrorCategory = "listener stopped"
)

type ConnectionStatus struct {
	Port          int                     `json:"port"`
	Listening     bool                    `json:"listening"`
	LANEnabled    bool                    `json:"lanEnabled"`
	LocalURL      string                  `json:"localURL"`
	LANURLs       []string                `json:"lanURLs"`
	Message       string                  `json:"message"`
	ErrorCategory ConnectionErrorCategory `json:"errorCategory,omitempty"`
	SelectedPeer  string                  `json:"selectedPeer,omitempty"`
	Approval      *ConnectionApproval     `json:"approval,omitempty"`
	BridgeError   string                  `json:"bridgeError,omitempty"`
}

type ConnectionApproval struct {
	ID      uint64 `json:"id"`
	Current string `json:"current,omitempty"`
	Address string `json:"address"`
}

type ConnectionActions struct {
	Status       func() ConnectionStatus
	CopySetup    func(useLAN bool) (string, error)
	RotateToken  func() error
	RevokeToken  func() error
	SetLANAccess func(enabled bool) error
	SetPort      func(port int) error
	Decide       func(id uint64, approve bool) error
	Release      func() error
}

type Controller struct {
	mu                 sync.RWMutex
	state              State
	actionTracker      map[string]uint64
	sceneImages        map[string]SceneImage
	sceneImageSequence uint64
	audio              audioController
}

func NewController() *Controller {
	return &Controller{
		state:         State{View: ViewLibrary},
		actionTracker: make(map[string]uint64),
		sceneImages:   make(map[string]SceneImage),
	}
}

func (c *Controller) ShowGame(gameID string) {
	c.mu.Lock()
	if c.state.GameID != gameID {
		c.state.LastOutcome = ""
	}
	c.state.View = ViewGame
	c.state.GameID = gameID
	c.state.ActionTracker = c.actionTracker[gameID]
	c.mu.Unlock()
}

func (c *Controller) ShowLibrary() {
	c.mu.Lock()
	c.state.View = ViewLibrary
	c.state.GameID = ""
	c.state.ActionTracker = 0
	c.state.LastOutcome = ""
	c.mu.Unlock()
}

func (c *Controller) SetStorylineCount(count int) {
	if count < 0 {
		count = 0
	}
	c.mu.Lock()
	c.state.StorylineCount = count
	c.mu.Unlock()
}

func (c *Controller) RecordAction(gameID string, actionNumber uint64) {
	if actionNumber == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.actionTracker[gameID] = actionNumber
	if c.state.View == ViewGame && c.state.GameID == gameID {
		c.state.ActionTracker = actionNumber
	}
}

func (c *Controller) SetSceneImage(gameID string, stateRevision uint64, mimeType string, data []byte) {
	c.mu.Lock()
	c.sceneImageSequence++
	c.sceneImages[gameID] = SceneImage{
		GameID:        gameID,
		StateRevision: stateRevision,
		MIMEType:      mimeType,
		Data:          append([]byte(nil), data...),
		Sequence:      c.sceneImageSequence,
	}
	c.mu.Unlock()
}

func (c *Controller) SceneImageSequence(gameID string) uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sceneImages[gameID].Sequence
}

func (c *Controller) GetSceneImage(gameID string) (SceneImage, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	image, ok := c.sceneImages[gameID]
	if !ok {
		return SceneImage{}, false
	}
	image.Data = append([]byte(nil), image.Data...)
	return image, true
}

func (c *Controller) SetLastOutcome(outcome string) {
	c.mu.Lock()
	c.state.LastOutcome = outcome
	c.mu.Unlock()
}

func (c *Controller) SetLastOperation(operation string) {
	c.mu.Lock()
	c.state.LastOperation = operation
	c.mu.Unlock()
}

func (c *Controller) Snapshot() State {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}
