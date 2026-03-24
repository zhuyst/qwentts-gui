package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"qwentts/audioplayer"
	"qwentts/tts"

	"github.com/BurntSushi/toml"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	ConfigProdFilePath = "./etc/config.toml"
	ConfigDevFilePath  = "./etc/config-dev.toml"
)

var (
	appConfig *AppConfig
	resultDir = "./result/"
)

type AppConfig struct {
	APIKey     string  `toml:"api_key"`
	Model      string  `toml:"model"`
	Voice      string  `toml:"voice"`
	Mode       string  `toml:"mode"`
	SpeechRate float64 `toml:"speech_rate"`
	PitchRate  float64 `toml:"pitch_rate"`
	FfmpegPath string  `toml:"ffmpeg_path"`
}

// ConfigInfo 对外暴露的配置信息
type ConfigInfo struct {
	Model string `json:"model"`
	Voice string `json:"voice"`
	Mode  string `json:"mode"`
}

// GenerateParams 生成语音的参数
type GenerateParams struct {
	Text       string  `json:"text"`
	SpeechRate float64 `json:"speech_rate"`
	PitchRate  float64 `json:"pitch_rate"`
	Volume     float64 `json:"volume"` // 0/1.0=不变, 0.5=半音量, 2.0=两倍音量
	Autoplay   bool    `json:"autoplay"`
}

type TTSService struct {
	player *audioplayer.AudioPlayer
}

func NewTTSService() *TTSService {

	if err := os.MkdirAll(resultDir, 0755); err != nil {
		log.Printf("创建结果目录失败: %v", err)
	}

	player, err := audioplayer.NewAudioPlayer()
	if err != nil {
		log.Fatalf("初始化音频播放器失败: %v", err)
	}

	// 播放自然结束时，通过 Wails 事件通知前端更新播放状态
	player.OnComplete = func() {
		if app := application.Get(); app != nil {
			app.Event.Emit("playback:completed")
		}
	}

	return &TTSService{player: player}
}

func (s *TTSService) Init(a *application.App) {
	var err error
	envInfo := a.Env.Info()
	appConfig, err = loadConfig(&envInfo)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
}

func loadConfig(envInfo *application.EnvironmentInfo) (*AppConfig, error) {
	var configFilePath string
	if envInfo.Debug {
		configFilePath = ConfigDevFilePath
	} else {
		configFilePath = ConfigProdFilePath
	}

	data, err := os.ReadFile(configFilePath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %v，请确认 %s 存在", err, configFilePath)
	}

	var cfg AppConfig
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %v", err)
	}

	if cfg.APIKey == "" {
		return nil, fmt.Errorf("配置文件中缺少 api_key")
	}
	if cfg.FfmpegPath == "" {
		cfg.FfmpegPath = "./bin/ffmpeg.exe"
	}
	if cfg.Mode == "" {
		cfg.Mode = "http"
	}

	log.Printf("配置加载成功: model=%s, voice=%s, mode=%s", cfg.Model, cfg.Voice, cfg.Mode)
	return &cfg, nil
}

// GetConfig 获取当前配置信息
func (s *TTSService) GetConfig(ctx context.Context) ConfigInfo {
	return ConfigInfo{
		Model: appConfig.Model,
		Voice: appConfig.Voice,
		Mode:  appConfig.Mode,
	}
}

// GenerateVoice 生成语音，返回文件名（用于下载）
func (s *TTSService) GenerateVoice(ctx context.Context, params GenerateParams) (string, error) {
	if params.Text == "" {
		return "", fmt.Errorf("文本不能为空")
	}

	speechRate := params.SpeechRate
	if speechRate <= 0 {
		speechRate = 1.0
	}
	pitchRate := params.PitchRate
	if pitchRate <= 0 {
		pitchRate = 1.0
	}
	volume := params.Volume
	if volume <= 0 {
		volume = 1.0
	}

	ttsCfg := &tts.Config{
		APIKey:     appConfig.APIKey,
		Model:      appConfig.Model,
		Voice:      appConfig.Voice,
		Mode:       appConfig.Mode,
		SpeechRate: speechRate,
		PitchRate:  pitchRate,
		Volume:     volume,
		FfmpegPath: appConfig.FfmpegPath,
		ResultPath: resultDir,
	}

	t, err := tts.NewTTS(ttsCfg)
	if err != nil {
		return "", fmt.Errorf("初始化 TTS 失败: %v", err)
	}

	task, err := t.NewTask(&tts.NewTaskParams{
		Text:       params.Text,
		SpeechRate: speechRate,
		PitchRate:  pitchRate,
		Volume:     volume,
	})
	if err != nil {
		return "", fmt.Errorf("创建任务失败: %v", err)
	}

	fname, err := task.Run()
	if err != nil {
		return "", fmt.Errorf("生成语音失败: %v", err)
	}

	baseName := filepath.Base(fname)

	if params.Autoplay {
		if err := s.player.Play(fname); err != nil {
			log.Printf("自动播放失败: %v", err)
		}
	}

	return baseName, nil
}

// PlayAudio 播放已生成的音频文件
func (s *TTSService) PlayAudio(ctx context.Context, fileName string) error {
	filePath := filepath.Join(resultDir, fileName)
	return s.player.Play(filePath)
}

// StopAudio 停止当前播放
func (s *TTSService) StopAudio(ctx context.Context) {
	s.player.Stop()
}

// SaveAudioFile 将生成的音频保存到指定路径
func (s *TTSService) SaveAudioFile(ctx context.Context, fileName string, targetPath string) error {
	sourcePath := filepath.Join(resultDir, fileName)

	sourceFile, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("打开源文件失败: %v", err)
	}
	defer sourceFile.Close()

	targetFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("创建目标文件失败: %v", err)
	}
	defer targetFile.Close()

	if _, err = io.Copy(targetFile, sourceFile); err != nil {
		return fmt.Errorf("复制文件失败: %v", err)
	}

	return nil
}
