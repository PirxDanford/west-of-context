package mcpserver

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

const maxSceneSVGBytes = 1 << 20

type displayGameSVGInput struct {
	GameID        string `json:"game_id" jsonschema:"Local game ID returned by start_game"`
	StateRevision uint64 `json:"state_revision" jsonschema:"Current game state revision shown by get_game_context"`
	SVG           string `json:"svg" jsonschema:"Client-created SVG markup to render"`
}

func renderSceneSVG(svg string) ([]byte, int, int, error) {
	if len(svg) == 0 || len(svg) > maxSceneSVGBytes {
		return nil, 0, 0, fmt.Errorf("SVG size must be between 1 byte and %d bytes", maxSceneSVGBytes)
	}
	if strings.TrimSpace(svg) == "" {
		return nil, 0, 0, fmt.Errorf("SVG content must not be blank")
	}
	icon, err := oksvg.ReadIconStream(strings.NewReader(svg), oksvg.StrictErrorMode)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("parse SVG: %w", err)
	}
	viewBox := icon.ViewBox
	if viewBox.W <= 0 || viewBox.H <= 0 || math.IsNaN(viewBox.W) || math.IsNaN(viewBox.H) || math.IsInf(viewBox.W, 0) || math.IsInf(viewBox.H, 0) {
		return nil, 0, 0, fmt.Errorf("SVG must have a finite, positive view box")
	}
	scale := math.Min(1, math.Min(float64(maxSceneImageSide)/viewBox.W, float64(maxSceneImageSide)/viewBox.H))
	scale = math.Min(scale, math.Sqrt(float64(maxSceneImagePixels)/(viewBox.W*viewBox.H)))
	width := int(math.Floor(viewBox.W * scale))
	height := int(math.Floor(viewBox.H * scale))
	if width < 1 || height < 1 {
		return nil, 0, 0, fmt.Errorf("SVG dimensions are too small to render")
	}
	rendered := image.NewRGBA(image.Rect(0, 0, width, height))
	icon.SetTarget(0, 0, float64(width), float64(height))
	icon.Draw(rasterx.NewDasher(width, height, rasterx.NewScannerGV(width, height, rendered, rendered.Bounds())), 1)
	var output bytes.Buffer
	if err := png.Encode(&output, rendered); err != nil {
		return nil, 0, 0, fmt.Errorf("encode rendered SVG: %w", err)
	}
	return output.Bytes(), width, height, nil
}
