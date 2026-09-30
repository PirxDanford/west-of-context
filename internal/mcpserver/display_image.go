package mcpserver

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
)

const (
	maxSceneImageBytes  = 16 << 20
	maxSceneImageSide   = 8192
	maxSceneImagePixels = 40_000_000
)

type displayGameImageInput struct {
	GameID        string `json:"game_id" jsonschema:"Local game ID returned by start_game"`
	StateRevision uint64 `json:"state_revision" jsonschema:"Current game state revision shown by get_game_context"`
	MIMEType      string `json:"mime_type" jsonschema:"Image type: image/png or image/jpeg"`
	ImageBase64   string `json:"image_base64" jsonschema:"Base64-encoded PNG or JPEG image data"`
}

type displayGameImageInfo struct {
	GameID           string `json:"game_id"`
	StateRevision    uint64 `json:"state_revision"`
	ArtifactSequence uint64 `json:"artifact_sequence,omitempty"`
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	MIMEType         string `json:"mime_type"`
	Displayed        bool   `json:"displayed"`
}

func decodeSceneImage(mimeType, encoded string) ([]byte, int, int, error) {
	var imageData []byte
	var err error
	switch mimeType {
	case "image/png", "image/jpeg":
		imageData, err = base64.StdEncoding.DecodeString(encoded)
	default:
		return nil, 0, 0, fmt.Errorf("unsupported MIME type %q; use image/png or image/jpeg", mimeType)
	}
	if err != nil {
		return nil, 0, 0, fmt.Errorf("decode base64 image: %w", err)
	}
	if len(imageData) == 0 || len(imageData) > maxSceneImageBytes {
		return nil, 0, 0, fmt.Errorf("image size must be between 1 byte and %d bytes", maxSceneImageBytes)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(imageData))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("decode image header: %w", err)
	}
	if format == "png" && mimeType != "image/png" || format == "jpeg" && mimeType != "image/jpeg" {
		return nil, 0, 0, fmt.Errorf("image data does not match MIME type %q", mimeType)
	}
	if config.Width < 1 || config.Height < 1 || config.Width > maxSceneImageSide || config.Height > maxSceneImageSide || int64(config.Width)*int64(config.Height) > maxSceneImagePixels {
		return nil, 0, 0, fmt.Errorf("image dimensions exceed the %dx%d display limit", maxSceneImageSide, maxSceneImageSide)
	}
	return imageData, config.Width, config.Height, nil
}
