package tts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

const dashScopeURL = "https://dashscope.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation"

type HTTPProvider struct {
	apiKey     string
	model      string
	voice      string
	speechRate float64
	pitchRate  float64
	volume     float64
	ffmpegPath string
}

func NewHTTPProvider(cfg *Config) *HTTPProvider {
	ffmpegPath := cfg.FfmpegPath
	if ffmpegPath == "" {
		ffmpegPath = "./bin/ffmpeg.exe"
	}
	return &HTTPProvider{
		apiKey:     cfg.APIKey,
		model:      cfg.Model,
		voice:      cfg.Voice,
		speechRate: cfg.SpeechRate,
		pitchRate:  cfg.PitchRate,
		volume:     cfg.Volume,
		ffmpegPath: ffmpegPath,
	}
}

type dashScopeRequest struct {
	Model string         `json:"model"`
	Input dashScopeInput `json:"input"`
}

type dashScopeInput struct {
	Text         string `json:"text"`
	Voice        string `json:"voice"`
	LanguageType string `json:"language_type"`
}

type dashScopeResponse struct {
	StatusCode int             `json:"status_code"`
	RequestID  string          `json:"request_id"`
	Code       string          `json:"code"`
	Message    string          `json:"message"`
	Output     dashScopeOutput `json:"output"`
}

type dashScopeOutput struct {
	FinishReason string          `json:"finish_reason"`
	Audio        *dashScopeAudio `json:"audio"`
}

type dashScopeAudio struct {
	URL       string `json:"url"`
	ID        string `json:"id"`
	ExpiresAt int64  `json:"expires_at"`
}

func (p *HTTPProvider) Synthesize(text string, fname string) error {
	reqBody := dashScopeRequest{
		Model: p.model,
		Input: dashScopeInput{
			Text:         text,
			Voice:        p.voice,
			LanguageType: "Chinese",
		},
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, dashScopeURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	var result dashScopeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	if result.Code != "" {
		return fmt.Errorf("dashscope error: code=%s, message=%s", result.Code, result.Message)
	}
	if result.Output.Audio == nil || result.Output.Audio.URL == "" {
		return fmt.Errorf("dashscope response missing audio URL")
	}

	audioResp, err := http.Get(result.Output.Audio.URL)
	if err != nil {
		return fmt.Errorf("download audio: %w", err)
	}
	defer audioResp.Body.Close()

	f, err := os.Create(fname)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	if _, err := io.Copy(f, audioResp.Body); err != nil {
		f.Close()
		return fmt.Errorf("write audio: %w", err)
	}
	f.Close()

	// 语速、音调、音量均通过 ffmpeg 后处理
	return applyAudioEffects(fname, p.ffmpegPath, p.speechRate, p.pitchRate, p.volume)
}
