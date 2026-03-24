import * as TTSService from "../bindings/qwentts/ttsservice.js";
import { Dialogs, Events } from "@wailsio/runtime";

let currentFileName = "";

const textInput      = document.getElementById('text-input');
const rateEle        = document.getElementById('rate');
const rateValEle     = document.getElementById('rate-value');
const pitchEle       = document.getElementById('pitch');
const pitchValEle    = document.getElementById('pitch-value');
const volumeEle      = document.getElementById('volume');
const volumeValEle   = document.getElementById('volume-value');
const generateBtn    = document.getElementById('generate');
const playBtn        = document.getElementById('play');
const stopBtn        = document.getElementById('stop');
const downloadBtn    = document.getElementById('download');
const autoplayCheck  = document.getElementById('autoplay');
const voiceInfoEle   = document.getElementById('voice-info');
const loadingOverlay = document.getElementById('loading-overlay');
const loadingText    = document.getElementById('loading-text');
const playbackStatus = document.getElementById('playback-status');

function showLoading(msg = '生成中...') {
    loadingText.textContent = msg;
    loadingOverlay.classList.add('show');
}

function hideLoading() {
    loadingOverlay.classList.remove('show');
}

function setPlayingState(playing) {
    if (playing) {
        playbackStatus.classList.remove('hidden');
        stopBtn.disabled = false;
        playBtn.disabled = true;
    } else {
        playbackStatus.classList.add('hidden');
        stopBtn.disabled = true;
        playBtn.disabled = !currentFileName;
    }
}

/** 将滑块整数值转为倍率字符串，统一精度 */
function sliderToRate(intVal) {
    return (parseInt(intVal) / 100).toFixed(2);
}

/** 滑块显示值更新 */
rateEle.addEventListener('input', () => {
    rateValEle.textContent = sliderToRate(rateEle.value);
});

pitchEle.addEventListener('input', () => {
    pitchValEle.textContent = sliderToRate(pitchEle.value);
});

volumeEle.addEventListener('input', () => {
    volumeValEle.textContent = volumeEle.value;
});

/** 初始化：读取配置信息 */
async function init() {
    try {
        const cfg = await TTSService.GetConfig();
        if (cfg && cfg.voice) {
            const modeLabel = (cfg.mode === 'ws' || cfg.mode === 'websocket') ? 'WebSocket' : 'HTTP';
            voiceInfoEle.textContent = `音色: ${cfg.voice}  |  模型: ${cfg.model}  |  模式: ${modeLabel}`;
        }
    } catch (err) {
        console.warn('获取配置失败:', err);
    }
}

/** 生成语音 */
generateBtn.addEventListener('click', async () => {
    const text = textInput.value.trim();
    if (!text) {
        alert('请输入要转换的文本');
        return;
    }

    const speechRate = parseFloat(sliderToRate(rateEle.value));
    const pitchRate  = parseFloat(sliderToRate(pitchEle.value));
    const volume     = parseFloat(sliderToRate(volumeEle.value));
    const autoplay   = autoplayCheck.checked;

    generateBtn.disabled = true;
    showLoading('生成中...');

    try {
        const fileName = await TTSService.GenerateVoice({
            text:        text,
            speech_rate: speechRate,
            pitch_rate:  pitchRate,
            volume:      volume,
            autoplay:    autoplay,
        });

        currentFileName = fileName;
        downloadBtn.disabled = false;
        playBtn.disabled = false;

        if (autoplay) {
            setPlayingState(true);
        }
    } catch (err) {
        console.error('生成失败:', err);
        alert('生成失败: ' + err);
    } finally {
        generateBtn.disabled = false;
        hideLoading();
    }
});

/** 播放按钮 */
playBtn.addEventListener('click', async () => {
    if (!currentFileName) return;
    try {
        await TTSService.PlayAudio(currentFileName);
        setPlayingState(true);
    } catch (err) {
        console.error('播放失败:', err);
        alert('播放失败: ' + err);
    }
});

/** 停止按钮 */
stopBtn.addEventListener('click', async () => {
    try {
        await TTSService.StopAudio();
        setPlayingState(false);
    } catch (err) {
        console.error('停止失败:', err);
    }
});

/** 下载按钮 */
downloadBtn.addEventListener('click', async () => {
    if (!currentFileName) return;

    try {
        const defaultName = textInput.value.trim().substring(0, 30)
            .replace(/[^\w\u4e00-\u9fa5]/g, '_') + '.wav';

        const filePath = await Dialogs.SaveFile({
            Title:           '保存音频文件',
            DefaultFilename: defaultName,
            Filters: [
                { DisplayName: 'WAV 音频文件', Pattern: '*.wav' },
                { DisplayName: '所有文件',     Pattern: '*.*'   },
            ],
        });

        if (!filePath) return;

        showLoading('保存中...');
        await TTSService.SaveAudioFile(currentFileName, filePath);
        hideLoading();
        alert('文件保存成功！');
    } catch (err) {
        console.error('保存失败:', err);
        hideLoading();
        alert('保存失败: ' + err);
    }
});

// 监听后端播放完成事件，重置播放状态
Events.On("playback:completed", () => {
    setPlayingState(false);
});

document.addEventListener('DOMContentLoaded', init);
