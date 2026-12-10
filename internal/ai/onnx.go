package ai

import (
	"bytes"
	"fmt"
	"image"
	"os"

	"github.com/disintegration/imaging"
	ort "github.com/yalue/onnxruntime_go"
)

type ImageScanner struct {
	enabled   bool
	modelPath string
}

func NewImageScanner(enabled bool, modelPath string) (*ImageScanner, error) {
	if !enabled {
		return &ImageScanner{enabled: false}, nil
	}
	if _, err := os.Stat(modelPath); err != nil {
		return nil, fmt.Errorf("onnx model not found at %s: %w", modelPath, err)
	}
	libPath := "/opt/homebrew/opt/onnxruntime/lib/libonnxruntime.dylib"
	if _, err := os.Stat(libPath); err == nil {
		ort.SetSharedLibraryPath(libPath)
	}
	if err := ort.InitializeEnvironment(); err != nil {
		return nil, fmt.Errorf("init onnxruntime: %w", err)
	}
	return &ImageScanner{enabled: true, modelPath: modelPath}, nil
}

func (s *ImageScanner) Enabled() bool {
	return s.enabled
}

func (s *ImageScanner) ExtractEmbedding(imgBytes []byte) ([]float32, error) {
	if !s.enabled {
		return nil, fmt.Errorf("onnx image scan is disabled")
	}
	src, _, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	resized := imaging.Fill(src, 224, 224, imaging.Center, imaging.Lanczos)

	inputData := make([]float32, 1*3*224*224)
	mean := [3]float32{0.485, 0.456, 0.406}
	std := [3]float32{0.229, 0.224, 0.225}

	for y := 0; y < 224; y++ {
		for x := 0; x < 224; x++ {
			r, g, b, _ := resized.At(x, y).RGBA()
			rf := (float32(r>>8)/255.0 - mean[0]) / std[0]
			gf := (float32(g>>8)/255.0 - mean[1]) / std[1]
			bf := (float32(b>>8)/255.0 - mean[2]) / std[2]
			idx := y*224 + x
			inputData[0*224*224+idx] = rf
			inputData[1*224*224+idx] = gf
			inputData[2*224*224+idx] = bf
		}
	}

	inputShape := ort.NewShape(1, 3, 224, 224)
	inputTensor, err := ort.NewTensor(inputShape, inputData)
	if err != nil {
		return nil, fmt.Errorf("create input tensor: %w", err)
	}
	defer inputTensor.Destroy()

	outputShape := ort.NewShape(1, 512)
	outputTensor, err := ort.NewEmptyTensor[float32](outputShape)
	if err != nil {
		return nil, fmt.Errorf("create output tensor: %w", err)
	}
	defer outputTensor.Destroy()

	session, err := ort.NewAdvancedSession(s.modelPath, []string{"pixel_values"}, []string{"image_embeds"}, []ort.Value{inputTensor}, []ort.Value{outputTensor}, nil)
	if err != nil {
		return nil, fmt.Errorf("create onnx session: %w", err)
	}
	defer session.Destroy()

	if err := session.Run(); err != nil {
		return nil, fmt.Errorf("run onnx inference: %w", err)
	}

	out := outputTensor.GetData()
	vec := make([]float32, len(out))
	copy(vec, out)
	return vec, nil
}
