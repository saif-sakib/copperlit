package notify

import (
	"encoding/binary"
	"testing"
)

func TestNormalizeNotification(t *testing.T) {
	title, body := normalizeNotification("  ", "  hello world  ")
	if title != "Copperlit" || body != "hello world" {
		t.Fatalf("unexpected normalization: title=%q body=%q", title, body)
	}

	title, body = normalizeNotification("  Timer Finished ", " Countdown complete ")
	if title != "Timer Finished" || body != "Countdown complete" {
		t.Fatalf("unexpected normalization: title=%q body=%q", title, body)
	}
}

func TestSynthesizeWAVPresets(t *testing.T) {
	presets := []SoundKind{SoundOvertime, SoundSolve, SoundStart, SoundPause}
	for _, kind := range presets {
		wav := wavBytes(kind)
		if len(wav) <= 44 {
			t.Fatalf("%s: expected non-empty WAV > 44 bytes, got %d", kind, len(wav))
		}
		if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || string(wav[12:16]) != "fmt " || string(wav[36:40]) != "data" {
			t.Fatalf("%s: invalid RIFF/WAVE header", kind)
		}
		riffSize := binary.LittleEndian.Uint32(wav[4:8])
		dataSize := binary.LittleEndian.Uint32(wav[40:44])
		if int(riffSize) != len(wav)-8 || int(dataSize) != len(wav)-44 || dataSize%2 != 0 {
			t.Fatalf("%s: inconsistent WAV chunk sizes riff=%d data=%d total=%d", kind, riffSize, dataSize, len(wav))
		}
		if format := binary.LittleEndian.Uint16(wav[20:22]); format != 1 {
			t.Fatalf("%s: expected PCM format 1, got %d", kind, format)
		}
		if channels := binary.LittleEndian.Uint16(wav[22:24]); channels != 1 {
			t.Fatalf("%s: expected mono channel 1, got %d", kind, channels)
		}
		if rate := binary.LittleEndian.Uint32(wav[24:28]); rate != wavSampleRate {
			t.Fatalf("%s: expected sample rate %d, got %d", kind, wavSampleRate, rate)
		}
		if bits := binary.LittleEndian.Uint16(wav[34:36]); bits != 16 {
			t.Fatalf("%s: expected 16-bit PCM, got %d", kind, bits)
		}
		hasNonZero := false
		for i := 44; i+1 < len(wav); i += 2 {
			if int16(binary.LittleEndian.Uint16(wav[i:i+2])) != 0 {
				hasNonZero = true
				break
			}
		}
		if !hasNonZero {
			t.Fatalf("%s: synthesized WAV contains only silence", kind)
		}
	}
}
