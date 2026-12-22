package mcpserver

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
)

const (
	maxSceneImageBytes  = 16 << 20
	maxSceneImageSide   = 8192
	maxSceneImagePixels = 40_000_000
)

type displayGameImageInput struct {
	GameID        string `json:"game_id" jsonschema:"Local game ID returned by start_game"`
	StateRevision uint64 `json:"state_revision" jsonschema:"Current game state revision shown by get_game_context"`
	ImagePath     string `json:"image_path,omitempty" jsonschema:"Absolute path to a local PNG or JPEG file; preferred over image_base64 because no image data passes through the tool call"`
	MIMEType      string `json:"mime_type,omitempty" jsonschema:"Optional image type (image/png or image/jpeg); detected from the image data when omitted"`
	ImageBase64   string `json:"image_base64,omitempty" jsonschema:"Base64-encoded PNG or JPEG image data; use only when image_path is not possible"`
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

// loadSceneImage reads the image from a local file or base64 payload, validates
// it, and returns the bytes with the detected MIME type and dimensions.
func loadSceneImage(input displayGameImageInput) ([]byte, string, int, int, error) {
	if (input.ImagePath == "") == (input.ImageBase64 == "") {
		return nil, "", 0, 0, errors.New("provide exactly one of image_path or image_base64")
	}
	var imageData []byte
	var err error
	if input.ImagePath != "" {
		imageData, err = readSceneImageFile(input.ImagePath)
	} else if base64.StdEncoding.DecodedLen(len(input.ImageBase64)) > maxSceneImageBytes {
		err = fmt.Errorf("image size must be between 1 byte and %d bytes", maxSceneImageBytes)
	} else if imageData, err = base64.StdEncoding.DecodeString(input.ImageBase64); err != nil {
		err = fmt.Errorf("decode base64 image: %w", err)
	}
	if err != nil {
		return nil, "", 0, 0, err
	}
	return validateSceneImage(input.MIMEType, imageData)
}

func readSceneImageFile(path string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("image_path %q must be absolute", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open image_path: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat image_path: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("image_path %q is not a regular file", path)
	}
	if info.Size() < 1 || info.Size() > maxSceneImageBytes {
		return nil, fmt.Errorf("image size must be between 1 byte and %d bytes", maxSceneImageBytes)
	}
	imageData, err := io.ReadAll(io.LimitReader(file, maxSceneImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read image_path: %w", err)
	}
	return imageData, nil
}

func validateSceneImage(mimeType string, imageData []byte) ([]byte, string, int, int, error) {
	if len(imageData) == 0 || len(imageData) > maxSceneImageBytes {
		return nil, "", 0, 0, fmt.Errorf("image size must be between 1 byte and %d bytes", maxSceneImageBytes)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(imageData))
	if err != nil {
		return nil, "", 0, 0, fmt.Errorf("decode image header: %w", err)
	}
	detected := "image/" + format
	if detected != "image/png" && detected != "image/jpeg" {
		return nil, "", 0, 0, fmt.Errorf("unsupported image format %q; use PNG or JPEG", format)
	}
	if mimeType != "" && mimeType != detected {
		return nil, "", 0, 0, fmt.Errorf("image data is %s, which does not match MIME type %q", detected, mimeType)
	}
	if config.Width < 1 || config.Height < 1 || config.Width > maxSceneImageSide || config.Height > maxSceneImageSide || int64(config.Width)*int64(config.Height) > maxSceneImagePixels {
		return nil, "", 0, 0, fmt.Errorf("image dimensions exceed the %dx%d display limit", maxSceneImageSide, maxSceneImageSide)
	}
	return imageData, detected, config.Width, config.Height, nil
}
