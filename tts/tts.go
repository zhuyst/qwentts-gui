package tts

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path"
)

// Config TTS 配置
type Config struct {
	APIKey     string
	Model      string
	Voice      string
	Mode       string
	SpeechRate float64
	PitchRate  float64
	Volume     float64 // 0/1.0 = 不变，0.5 = 半音量，2.0 = 两倍音量
	FfmpegPath string
	ResultPath string
}

// Provider TTS 合成后端接口
type Provider interface {
	Synthesize(text string, fname string) error
}

type TTS struct {
	cfg      *Config
	provider Provider
}

func NewTTS(cfg *Config) (*TTS, error) {
	if err := os.MkdirAll(cfg.ResultPath, os.ModePerm); err != nil {
		return nil, err
	}

	var provider Provider
	switch cfg.Mode {
	case "ws", "websocket":
		provider = NewWSProvider(cfg)
	default:
		provider = NewHTTPProvider(cfg)
	}

	return &TTS{cfg: cfg, provider: provider}, nil
}

// NewTaskParams 创建任务的参数
type NewTaskParams struct {
	Text       string
	SpeechRate float64
	PitchRate  float64
	Volume     float64
}

type Task struct {
	TaskId string
	Cache  bool
	Fname  string
	Err    error

	tts  *TTS
	text string
}

func (t *TTS) NewTask(params *NewTaskParams) (*Task, error) {
	j, _ := json.Marshal(map[string]interface{}{
		"model":       t.cfg.Model,
		"voice":       t.cfg.Voice,
		"text":        params.Text,
		"speech_rate": params.SpeechRate,
		"pitch_rate":  params.PitchRate,
		"volume":      params.Volume,
	})
	md5Str := md5String(string(j))
	taskId := fmt.Sprintf("%s-%d", md5Str, len(params.Text))
	fname := path.Join(t.cfg.ResultPath, fmt.Sprintf("tts2-%s.wav", taskId))

	if isFileExist(fname) {
		log.Printf("[tts] cache hit: %s", taskId)
		return &Task{
			TaskId: taskId,
			Fname:  fname,
			Cache:  true,
			tts:    t,
			text:   params.Text,
		}, nil
	}

	return &Task{
		TaskId: taskId,
		Fname:  fname,
		Cache:  false,
		tts:    t,
		text:   params.Text,
	}, nil
}

func (task *Task) Run() (string, error) {
	if task.Cache {
		return task.Fname, nil
	}

	log.Printf("[tts] synthesizing: %q", task.text)

	tmpFname := task.Fname + ".tmp"
	if err := task.tts.provider.Synthesize(task.text, tmpFname); err != nil {
		os.Remove(tmpFname)
		task.Err = err
		return "", err
	}

	if err := os.Rename(tmpFname, task.Fname); err != nil {
		os.Remove(tmpFname)
		task.Err = err
		return "", fmt.Errorf("rename file: %w", err)
	}

	log.Printf("[tts] done: %s", task.Fname)
	return task.Fname, nil
}

func isFileExist(p string) bool {
	_, err := os.Stat(p)
	return err == nil || !os.IsNotExist(err)
}

func md5String(str string) string {
	h := md5.New()
	h.Write([]byte(str))
	return hex.EncodeToString(h.Sum(nil))
}
