package tts

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

const normalizeSampleRate = 48000

// applyAudioEffects 通过 ffmpeg 对音频文件做语速、音调、音量后处理。
// 对于 WS 模式，语速和音调已由服务端处理，传 1.0 即可跳过对应滤波器。
func applyAudioEffects(fname, binPath string, speechRate, pitchRate, volume float64) error {
	filterStr := buildAudioFilters(speechRate, pitchRate, volume)
	if filterStr == "" {
		return nil
	}

	tmpOutput := fname + ".processed.wav"
	cmd := exec.Command(binPath,
		"-y", "-loglevel", "error",
		"-i", fname,
		"-af", filterStr,
		tmpOutput,
	)
	log.Printf("[tts ffmpeg] %s", cmd.String())

	output, err := cmd.CombinedOutput()
	if err != nil {
		os.Remove(tmpOutput)
		return fmt.Errorf("ffmpeg: %w, output: %s", err, string(output))
	}

	if err := os.Remove(fname); err != nil {
		os.Remove(tmpOutput)
		return fmt.Errorf("remove original: %w", err)
	}
	if err := os.Rename(tmpOutput, fname); err != nil {
		return fmt.Errorf("rename processed: %w", err)
	}
	return nil
}

// buildAudioFilters 构建 ffmpeg -af 滤波链字符串。
// speechRate: 1.0 = 不变；pitchRate: 1.0 = 不变；volume: 1.0 = 不变（0 视为不变）。
func buildAudioFilters(speechRate, pitchRate, volume float64) string {
	needSpeech := speechRate > 0 && speechRate != 1.0
	needPitch  := pitchRate > 0 && pitchRate != 1.0
	needVolume := volume > 0 && volume != 1.0

	if !needSpeech && !needPitch && !needVolume {
		return ""
	}

	var filters []string

	tempoValue := 1.0
	if needSpeech {
		tempoValue = speechRate
	}

	if needPitch {
		targetRate := int(float64(normalizeSampleRate) * pitchRate)
		filters = append(filters,
			fmt.Sprintf("aresample=%d", normalizeSampleRate),
			fmt.Sprintf("asetrate=%d", targetRate),
			fmt.Sprintf("aresample=%d", normalizeSampleRate),
		)
		tempoValue /= pitchRate
	}

	if tempoValue != 1.0 {
		for tempoValue < 0.5 {
			filters = append(filters, "atempo=0.5")
			tempoValue /= 0.5
		}
		filters = append(filters, fmt.Sprintf("atempo=%.4f", tempoValue))
	}

	if needVolume {
		filters = append(filters, fmt.Sprintf("volume=%.4f", volume))
	}

	return strings.Join(filters, ",")
}
