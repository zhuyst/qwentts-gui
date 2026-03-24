package audioplayer

import (
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/speaker"
	"github.com/gopxl/beep/wav"
)

// AudioPlayer 使用 beep 库实现的音频播放器，支持直接在后端播放 WAV 文件。
// 音量由 ffmpeg 在合成阶段处理，播放器以文件原始音量直接输出。
type AudioPlayer struct {
	mu          sync.Mutex
	sampleRate  beep.SampleRate
	initialized bool
	stopCh      chan struct{}
	// OnComplete 在音频自然播放完毕时调用（被 Stop 强制停止时不调用）
	OnComplete func()
}

func NewAudioPlayer() (*AudioPlayer, error) {
	ap := &AudioPlayer{
		stopCh: make(chan struct{}),
	}
	if err := ap.initSpeaker(); err != nil {
		return nil, err
	}
	return ap, nil
}

func (ap *AudioPlayer) initSpeaker() error {
	ap.sampleRate = beep.SampleRate(44100)
	if err := speaker.Init(ap.sampleRate, ap.sampleRate.N(time.Second/10)); err != nil {
		return fmt.Errorf("speaker init: %w", err)
	}
	ap.initialized = true
	log.Printf("[audioplayer] initialized at %d Hz", ap.sampleRate)
	return nil
}

// Play 播放指定 WAV 文件，自动停止当前正在播放的内容
func (ap *AudioPlayer) Play(filePath string) error {
	if !ap.initialized {
		return fmt.Errorf("audio player not initialized")
	}
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return fmt.Errorf("file not found: %s", filePath)
	}

	ap.mu.Lock()
	old := ap.stopCh
	ap.stopCh = make(chan struct{})
	newStop := ap.stopCh
	ap.mu.Unlock()

	safeClose(old)
	speaker.Clear()

	go ap.playFile(filePath, newStop)
	return nil
}

func (ap *AudioPlayer) playFile(filePath string, stopCh chan struct{}) {
	f, err := os.Open(filePath)
	if err != nil {
		log.Printf("[audioplayer] open %s: %v", filePath, err)
		return
	}
	defer f.Close()

	streamer, format, err := wav.Decode(f)
	if err != nil {
		log.Printf("[audioplayer] decode %s: %v", filePath, err)
		return
	}
	defer streamer.Close()

	// 重采样到 speaker 的采样率
	resampled := beep.Resample(4, format.SampleRate, ap.sampleRate, streamer)

	done := make(chan struct{})
	speaker.Play(beep.Seq(resampled, beep.Callback(func() {
		safeClose(done)
	})))

	log.Printf("[audioplayer] playing: %s", filePath)

	select {
	case <-done:
		log.Printf("[audioplayer] completed: %s", filePath)
		if ap.OnComplete != nil {
			ap.OnComplete()
		}
	case <-stopCh:
		speaker.Clear()
		log.Printf("[audioplayer] stopped: %s", filePath)
	}
}

// Stop 停止当前播放
func (ap *AudioPlayer) Stop() {
	ap.mu.Lock()
	old := ap.stopCh
	ap.stopCh = make(chan struct{})
	ap.mu.Unlock()

	safeClose(old)
	speaker.Clear()
	log.Printf("[audioplayer] stop requested")
}

func safeClose(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}
