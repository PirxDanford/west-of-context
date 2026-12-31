package gameui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"unicode"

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
	replayMuted      = color.RGBA{R: 170, G: 187, B: 176, A: 255}
	replayAccent     = color.RGBA{R: 164, G: 219, B: 131, A: 255}
)

func prepareReplaySteps(timeline ReplayTimeline) ([]ReplayStep, error) {
	parsed, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse replay font: %w", err)
	}
	titleFace, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 20, DPI: 96, Hinting: font.HintingFull})
	if err != nil {
		return nil, fmt.Errorf("load replay font: %w", err)
	}
	defer titleFace.Close()
	textFace, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 14, DPI: 96, Hinting: font.HintingFull})
	if err != nil {
		return nil, fmt.Errorf("load replay font: %w", err)
	}
	defer textFace.Close()
	pages := func(face font.Face, text string, width, height int) []string {
		perPage := height / face.Metrics().Height.Ceil()
		if perPage < 1 {
			perPage = 1
		}
		runes := []rune(text)
		var result []string
		start, lineStart, lastBreak, lines := 0, 0, -1, 1
		for position := 0; position < len(runes); {
			if runes[position] == '\n' {
				position++
				lineStart, lastBreak = position, -1
				lines++
			} else if position > lineStart && font.MeasureString(face, string(runes[lineStart:position+1])).Ceil() > width {
				if lastBreak >= lineStart {
					position = lastBreak + 1
				}
				lineStart, lastBreak = position, -1
				lines++
			} else {
				if unicode.IsSpace(runes[position]) {
					lastBreak = position
				}
				position++
			}
			if lines > perPage {
				result = append(result, string(runes[start:lineStart]))
				start, lines = lineStart, 1
			}
		}
		if start < len(runes) {
			result = append(result, string(runes[start:]))
		}
		return result
	}
	var result []ReplayStep
	for _, step := range BuildReplaySteps(timeline) {
		titles := pages(titleFace, step.SceneName, 420, 90)
		scenes := pages(textFace, step.SceneText, 420, 460)
		outcomes := pages(textFace, step.Outcome, 1202, 172)
		count := max(1, len(titles), len(scenes), len(outcomes))
		for index := 0; index < count; index++ {
			page := step
			value := func(parts []string) string {
				if len(parts) == 1 {
					return parts[0]
				}
				if index < len(parts) {
					return parts[index]
				}
				return ""
			}
			page.SceneName = value(titles)
			page.SceneText = value(scenes)
			page.Outcome = value(outcomes)
			if index > 0 {
				page.AudioEvents = nil
			}
			result = append(result, page)
		}
	}
	return result, nil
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
	defer fontFace.Close()
	line := 0
	if settings.IncludeTitle {
		title := timeline.StoryTitle
		if title == "" {
			title = timeline.StoryID
		}
		if font.MeasureString(fontFace, title).Ceil() <= replayVideoWidth-240 {
			drawText(frame, fontFace, replayAccent, 120, 420, title)
		} else {
			fitted := false
			for size := 51; size >= 14; size-- {
				candidate, err := opentype.NewFace(parsedFont, &opentype.FaceOptions{Size: float64(size), DPI: 96, Hinting: font.HintingFull})
				if err != nil {
					return nil, fmt.Errorf("load replay intro font: %w", err)
				}
				if font.MeasureString(candidate, title).Ceil() <= replayVideoWidth-240 {
					drawText(frame, candidate, replayAccent, 120, 420, title)
					fitted = true
				}
				candidate.Close()
				if fitted {
					break
				}
			}
			if !fitted {
				return nil, fmt.Errorf("story title is too long for the replay intro")
			}
		}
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

func fillRect(dst *image.RGBA, rect image.Rectangle, fill color.Color) {
	draw.Draw(dst, rect, image.NewUniform(fill), image.Point{}, draw.Src)
}
