package tts

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	uuid "github.com/satori/go.uuid"
)

const (
	dashScopeWSBaseURL = "wss://dashscope.aliyuncs.com/api-ws/v1/realtime"
	wsSampleRate       = 48000
)

type WSProvider struct {
	apiKey     string
	voice      string
	speechRate float64
	pitchRate  float64
	volume     float64
	ffmpegPath string
	wsURL      string
}

func NewWSProvider(cfg *Config) *WSProvider {
	ffmpegPath := cfg.FfmpegPath
	if ffmpegPath == "" {
		ffmpegPath = "./bin/ffmpeg.exe"
	}
	wsURL := fmt.Sprintf("%s?model=%s", dashScopeWSBaseURL, url.QueryEscape(cfg.Model))
	return &WSProvider{
		apiKey:     cfg.APIKey,
		voice:      cfg.Voice,
		speechRate: cfg.SpeechRate,
		pitchRate:  cfg.PitchRate,
		volume:     cfg.Volume,
		ffmpegPath: ffmpegPath,
		wsURL:      wsURL,
	}
}

type wsEvent struct {
	Type  string   `json:"type"`
	Delta string   `json:"delta,omitempty"`
	Error *wsError `json:"error,omitempty"`
}

type wsError struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (p *WSProvider) Synthesize(text string, fname string) error {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+p.apiKey)

	conn, _, err := websocket.DefaultDialer.Dial(p.wsURL, header)
	if err != nil {
		return fmt.Errorf("ws connect: %w", err)
	}
	defer conn.Close()

	var (
		audioChunks    [][]byte
		sessionCreated = make(chan struct{})
		sessionReady   = make(chan struct{})
		committed      = make(chan struct{})
		responseDone   = make(chan struct{})
		errCh          = make(chan error, 1)
		createdOnce    sync.Once
		updatedOnce    sync.Once
		committedOnce  sync.Once
		doneOnce       sync.Once
	)

	go func() {
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				select {
				case errCh <- fmt.Errorf("ws read: %w", err):
				default:
				}
				return
			}

			var event wsEvent
			if err := json.Unmarshal(msg, &event); err != nil {
				log.Printf("[tts ws] unmarshal event: %v", err)
				continue
			}

			switch event.Type {
			case "error":
				errMsg := "unknown error"
				if event.Error != nil {
					errMsg = fmt.Sprintf("code=%s, message=%s", event.Error.Code, event.Error.Message)
				}
				select {
				case errCh <- fmt.Errorf("tts ws error: %s", errMsg):
				default:
				}
				return

			case "session.created":
				createdOnce.Do(func() { close(sessionCreated) })

			case "session.updated":
				updatedOnce.Do(func() { close(sessionReady) })

			case "input_text_buffer.committed":
				committedOnce.Do(func() { close(committed) })

			case "response.audio.delta":
				if event.Delta != "" {
					audioBytes, err := base64.StdEncoding.DecodeString(event.Delta)
					if err != nil {
						log.Printf("[tts ws] decode audio delta: %v", err)
						continue
					}
					audioChunks = append(audioChunks, audioBytes)
				}

			case "response.done":
				doneOnce.Do(func() { close(responseDone) })
				return

			case "session.finished":
				doneOnce.Do(func() { close(responseDone) })
				return

			default:
				log.Printf("[tts ws] event: %s", event.Type)
			}
		}
	}()

	select {
	case <-sessionCreated:
	case err := <-errCh:
		return err
	case <-time.After(10 * time.Second):
		return fmt.Errorf("tts ws: timeout waiting for session created")
	}

	session := map[string]interface{}{
		"mode":            "commit",
		"voice":           p.voice,
		"language_type":   "Chinese",
		"response_format": "wav",
		"sample_rate":     wsSampleRate,
	}
	if p.speechRate > 0 {
		session["speech_rate"] = p.speechRate
	}
	if p.pitchRate > 0 {
		session["pitch_rate"] = p.pitchRate
	}

	if err := p.sendEvent(conn, map[string]interface{}{
		"type":    "session.update",
		"session": session,
	}); err != nil {
		return fmt.Errorf("send session.update: %w", err)
	}

	select {
	case <-sessionReady:
	case err := <-errCh:
		return err
	case <-time.After(10 * time.Second):
		return fmt.Errorf("tts ws: timeout waiting for session updated")
	}

	if err := p.sendEvent(conn, map[string]interface{}{
		"type": "input_text_buffer.append",
		"text": text,
	}); err != nil {
		return fmt.Errorf("send append text: %w", err)
	}

	if err := p.sendEvent(conn, map[string]interface{}{
		"type": "input_text_buffer.commit",
	}); err != nil {
		return fmt.Errorf("send commit: %w", err)
	}

	select {
	case <-committed:
	case err := <-errCh:
		return err
	case <-time.After(10 * time.Second):
		return fmt.Errorf("tts ws: timeout waiting for commit ack")
	}

	if err := p.sendEvent(conn, map[string]interface{}{
		"type": "session.finish",
	}); err != nil {
		return fmt.Errorf("send session.finish: %w", err)
	}

	select {
	case <-responseDone:
	case err := <-errCh:
		return err
	case <-time.After(60 * time.Second):
		return fmt.Errorf("tts ws: timeout waiting for response")
	}

	if len(audioChunks) == 0 {
		return fmt.Errorf("tts ws: no audio data received")
	}

	if err := writeAudioChunks(fname, audioChunks); err != nil {
		return err
	}

	// WS 模式语速/音调由服务端处理，此处只用 ffmpeg 处理音量
	return applyAudioEffects(fname, p.ffmpegPath, 1.0, 1.0, p.volume)
}

func (p *WSProvider) sendEvent(conn *websocket.Conn, event map[string]interface{}) error {
	event["event_id"] = fmt.Sprintf("event_%s", uuid.NewV4().String())
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}
	return conn.WriteMessage(websocket.TextMessage, data)
}

func writeAudioChunks(fname string, chunks [][]byte) error {
	f, err := os.Create(fname)
	if err != nil {
		return fmt.Errorf("create audio file: %w", err)
	}
	defer f.Close()

	for _, chunk := range chunks {
		if _, err := f.Write(chunk); err != nil {
			return fmt.Errorf("write audio data: %w", err)
		}
	}

	return nil
}
