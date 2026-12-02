package media

import (
	"encoding/binary"
	"encoding/json"
	"testing"
)

// Port of upstream ttsProviders/gemini.js: Gemini TTS answers the native
// generateContent shape (responseModalities AUDIO), returns inlineData PCM
// (audio/L16;rate=N), and the client voice arrives as a "/Voice" suffix on the
// model string ("gemini/gemini-3.1-flash-tts-preview/Zephyr"). The generic
// OpenAI /audio/speech forward cannot serve this provider.

func TestSplitGeminiTTSVoice(t *testing.T) {
	model, voice := splitGeminiTTSVoice("gemini-3.1-flash-tts-preview/Zephyr")
	if model != "gemini-3.1-flash-tts-preview" || voice != "Zephyr" {
		t.Fatalf("model=%q voice=%q", model, voice)
	}
	model, voice = splitGeminiTTSVoice("gemini-3.1-flash-tts-preview")
	if model != "gemini-3.1-flash-tts-preview" || voice != "" {
		t.Fatalf("no-suffix: model=%q voice=%q", model, voice)
	}
	model, voice = splitGeminiTTSVoice("gemini-2.5-flash-preview-tts/Aoede")
	if model != "gemini-2.5-flash-preview-tts" || voice != "Aoede" {
		t.Fatalf("multi-seg: model=%q voice=%q", model, voice)
	}
}

func TestBuildGeminiTTSRequest(t *testing.T) {
	payload := buildGeminiTTSRequest("gemini-3.1-flash-tts-preview", "Hello there", "Zephyr")
	raw, _ := json.Marshal(payload)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	gen := m["generationConfig"].(map[string]any)
	mods := gen["responseModalities"].([]any)
	if len(mods) != 1 || mods[0] != "AUDIO" {
		t.Fatalf("modalities = %v", mods)
	}
	voice := gen["speechConfig"].(map[string]any)["voiceConfig"].(map[string]any)["prebuiltVoiceConfig"].(map[string]any)["voiceName"]
	if voice != "Zephyr" {
		t.Fatalf("voiceName = %v", voice)
	}
	text := m["contents"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"]
	if text != "Hello there" {
		t.Fatalf("text = %v", text)
	}
}

const geminiTTSFixture = `{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"audio/L16;rate=24000","data":"AQIDAw=="}}]}}]}`

func TestParseGeminiTTSAudio(t *testing.T) {
	pcm, rate, err := parseGeminiTTSAudio([]byte(geminiTTSFixture))
	if err != nil {
		t.Fatal(err)
	}
	if rate != 24000 {
		t.Fatalf("rate = %d", rate)
	}
	if len(pcm) != 4 {
		t.Fatalf("pcm len = %d", len(pcm))
	}
}

func TestParseGeminiTTSAudioErrors(t *testing.T) {
	if _, _, err := parseGeminiTTSAudio([]byte(`{"candidates":[]}`)); err == nil {
		t.Fatal("empty candidates accepted")
	}
	if _, _, err := parseGeminiTTSAudio([]byte(`{"error":{"message":"quota"}}`)); err == nil {
		t.Fatal("error body accepted")
	}
}

func TestPCMToWAV(t *testing.T) {
	pcm := []byte{1, 0, 2, 0, 3, 0}
	wav := pcmToWAV(pcm, 24000)
	if string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		t.Fatalf("magic = %q", wav[:12])
	}
	if binary.LittleEndian.Uint32(wav[24:28]) != 24000 {
		t.Fatal("sample rate mismatch")
	}
	if binary.LittleEndian.Uint16(wav[22:24]) != 1 {
		t.Fatal("not mono")
	}
	if binary.LittleEndian.Uint16(wav[34:36]) != 16 {
		t.Fatal("not 16-bit")
	}
	if int(binary.LittleEndian.Uint32(wav[40:44])) != len(pcm) {
		t.Fatal("data size mismatch")
	}
	if int(binary.LittleEndian.Uint32(wav[4:8])) != len(wav)-8 {
		t.Fatal("riff size mismatch")
	}
}
