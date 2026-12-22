package gameui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	replayVideoWidth  = 1920
	replayVideoHeight = 1080
)

var (
	replayBackground = color.RGBA{R: 16, G: 24, B: 23, A: 255}
	replaySurface    = color.RGBA{R: 24, G: 36, B: 33, A: 255}
	replayLine       = color.RGBA{R: 67, G: 81, B: 74, A: 255}
	replayText       = color.RGBA{R: 238, G: 244, B: 239, A: 255}
	replayMuted      = color.RGBA{R: 170, G: 187, B: 176, A: 255}
	replayAccent     = color.RGBA{R: 164, G: 219, B: 131, A: 255}
)

func renderReplayFrame(timeline ReplayTimeline, step ReplayStep) ([]byte, error) {
	frame := image.NewRGBA(image.Rect(0, 0, replayVideoWidth, replayVideoHeight))
	fillRect(frame, frame.Bounds(), replayBackground)
	parsedFont, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse replay font: %w", err)
	}
	fontFace, err := opentype.NewFace(parsedFont, &opentype.FaceOptions{Size: 36, DPI: 96, Hinting: font.HintingFull})
	if err != nil {
		return nil, fmt.Errorf("load replay font: %w", err)
	}
	drawText(frame, fontFace, replayAccent, 80, 88, "WEST OF CONTEXT")
	storyLabel := timeline.StoryTitle
	if storyLabel == "" {
		storyLabel = timeline.StoryID
	}
	drawText(frame, fontFace, replayMuted, 80, 142, fmt.Sprintf("%s  |  ACTION %d OF %d", storyLabel, step.ActionNumber, timeline.ActionCount))

	sceneRect := image.Rect(80, 190, 1330, 790)
	fillRect(frame, sceneRect, replaySurface)
	if len(step.ImageData) > 0 {
		image, _, err := image.Decode(bytes.NewReader(step.ImageData))
		if err != nil {
			return nil, fmt.Errorf("decode saved scene image for action %d: %w", step.ActionNumber, err)
		}
		drawImageContained(frame, sceneRect, image)
	}

	overlayRect := image.Rect(1370, 190, 1840, 790)
	fillRect(frame, overlayRect, replaySurface)
	strokeRect(frame, overlayRect, replayLine)
	titleRect := overlayRect.Inset(20)
	titleRect.Max.Y = titleRect.Min.Y + 90
	if err := drawFittedText(frame, parsedFont, replayAccent, titleRect, 0, 34, 20, strings.TrimSpace(step.SceneName)); err != nil {
		return nil, err
	}
	sceneText := strings.TrimSpace(step.SceneText)
	if sceneText != "" {
		textRect := overlayRect.Inset(20)
		textRect.Min.Y += 100
		if err := drawFittedText(frame, parsedFont, replayText, textRect, 0, 30, 14, sceneText); err != nil {
			return nil, err
		}
	}

	resultRect := image.Rect(80, 820, 1840, 1040)
	fillRect(frame, resultRect, replaySurface)
	if err := drawFittedText(frame, parsedFont, replayText, resultRect.Inset(24), 2, 40, 14, strings.TrimSpace(step.Outcome)); err != nil {
		return nil, err
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, frame); err != nil {
		return nil, fmt.Errorf("encode replay frame: %w", err)
	}
	return encoded.Bytes(), nil
}

func renderReplayIntro(timeline ReplayTimeline, settings ReplayExportSettings) ([]byte, error) {
	if !settings.IncludeTitle && !settings.IncludeDisclaimer {
		return nil, nil
	}
	frame := image.NewRGBA(image.Rect(0, 0, replayVideoWidth, replayVideoHeight))
	fillRect(frame, frame.Bounds(), replayBackground)
	parsedFont, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse replay font: %w", err)
	}
	fontFace, err := opentype.NewFace(parsedFont, &opentype.FaceOptions{Size: 52, DPI: 96, Hinting: font.HintingFull})
	if err != nil {
		return nil, fmt.Errorf("load replay font: %w", err)
	}
	line := 0
	if settings.IncludeTitle {
		title := timeline.StoryTitle
		if title == "" {
			title = timeline.StoryID
		}
		drawText(frame, fontFace, replayAccent, 120, 420, title)
		line++
	}
	if settings.IncludeDisclaimer {
		drawText(frame, fontFace, replayMuted, 120, 500+line*80, "This replay may reveal story events.")
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, frame); err != nil {
		return nil, fmt.Errorf("encode replay intro: %w", err)
	}
	return encoded.Bytes(), nil
}

func drawText(dst *image.RGBA, face font.Face, ink color.Color, x, y int, text string) {
	drawer := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(ink),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	drawer.DrawString(text)
}

// drawFittedText word-wraps text into rect using the largest font size between
// maxSize and minSize that fits. With maxLines > 0, sizes of 22 and above must
// also fit within that many lines; smaller sizes only have to fit the height.
func drawFittedText(dst *image.RGBA, parsed *opentype.Font, ink color.Color, rect image.Rectangle, maxLines, maxSize, minSize int, text string) error {
	if text == "" {
		return nil
	}
	var face font.Face
	var lines []string
	var lineHeight int
	for size := maxSize; size >= minSize; size-- {
		candidate, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 96, Hinting: font.HintingFull})
		if err != nil {
			return fmt.Errorf("load replay font: %w", err)
		}
		wrapped := wrapText(candidate, text, rect.Dx())
		height := candidate.Metrics().Height.Ceil()
		face, lines, lineHeight = candidate, wrapped, height
		fits := len(wrapped)*height <= rect.Dy()
		if maxLines > 0 && size >= 22 && len(wrapped) > maxLines {
			fits = false
		}
		if fits {
			break
		}
	}
	maxVisible := rect.Dy() / lineHeight
	if maxVisible < 1 {
		maxVisible = 1
	}
	if len(lines) > maxVisible {
		lines = lines[:maxVisible]
		lines[maxVisible-1] = strings.TrimRight(lines[maxVisible-1], " ") + "…"
	}
	y := rect.Min.Y + face.Metrics().Ascent.Ceil()
	for _, line := range lines {
		drawText(dst, face, ink, rect.Min.X, y, line)
		y += lineHeight
	}
	return nil
}

func wrapText(face font.Face, text string, width int) []string {
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		current := ""
		for _, word := range strings.Fields(paragraph) {
			candidate := word
			if current != "" {
				candidate = current + " " + word
			}
			if current != "" && font.MeasureString(face, candidate).Ceil() > width {
				lines = append(lines, current)
				current = word
			} else {
				current = candidate
			}
		}
		lines = append(lines, current)
	}
	return lines
}

func fillRect(dst *image.RGBA, rect image.Rectangle, fill color.Color) {
	draw.Draw(dst, rect, image.NewUniform(fill), image.Point{}, draw.Src)
}

func strokeRect(dst *image.RGBA, rect image.Rectangle, stroke color.Color) {
	for x := rect.Min.X; x < rect.Max.X; x++ {
		dst.Set(x, rect.Min.Y, stroke)
		dst.Set(x, rect.Max.Y-1, stroke)
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		dst.Set(rect.Min.X, y, stroke)
		dst.Set(rect.Max.X-1, y, stroke)
	}
}

func drawImageContained(dst *image.RGBA, target image.Rectangle, source image.Image) {
	if source.Bounds().Empty() {
		return
	}
	sourceWidth := source.Bounds().Dx()
	sourceHeight := source.Bounds().Dy()
	width := target.Dx()
	height := target.Dy()
	if sourceWidth*height > sourceHeight*width {
		height = sourceHeight * width / sourceWidth
	} else {
		width = sourceWidth * height / sourceHeight
	}
	left := target.Min.X + (target.Dx()-width)/2
	top := target.Min.Y + (target.Dy()-height)/2
	destination := image.Rect(left, top, left+width, top+height)
	xdraw.CatmullRom.Scale(dst, destination, source, source.Bounds(), xdraw.Over, nil)
}
