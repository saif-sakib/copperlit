package notify

import (
	"encoding/binary"
	"math"
	"sync"
)

type SoundKind string

const (
	SoundOvertime SoundKind = "overtime"
	SoundSolve    SoundKind = "solve"
	SoundStart    SoundKind = "start"
	SoundPause    SoundKind = "pause"
)

const wavSampleRate = 44100

type synthNote struct {
	freq     float64
	startSec float64
	durSec   float64
	peakGain float64
	wave     string
}

var (
	wavMu    sync.Mutex
	wavCache = make(map[SoundKind][]byte)
)

func presetSpec(kind SoundKind) (float64, []synthNote) {
	switch kind {
	case SoundOvertime:
		// Cool resonant dual-phrase E-major bell chime (~1.25s)
		return 1.25, []synthNote{
			{freq: 329.63, startSec: 0.00, durSec: 0.50, peakGain: 0.14, wave: "sine"},     // E4 warmth
			{freq: 659.25, startSec: 0.00, durSec: 0.34, peakGain: 0.25, wave: "triangle"}, // E5
			{freq: 830.61, startSec: 0.11, durSec: 0.34, peakGain: 0.25, wave: "triangle"}, // G#5
			{freq: 987.77, startSec: 0.22, durSec: 0.38, peakGain: 0.27, wave: "triangle"}, // B5
			{freq: 1318.51, startSec: 0.25, durSec: 0.36, peakGain: 0.10, wave: "sine"},    // E6 shimmer
			{freq: 659.25, startSec: 0.56, durSec: 0.66, peakGain: 0.15, wave: "sine"},     // E5 bell body
			{freq: 987.77, startSec: 0.56, durSec: 0.66, peakGain: 0.25, wave: "triangle"}, // B5 bell chord
			{freq: 1318.51, startSec: 0.56, durSec: 0.66, peakGain: 0.15, wave: "sine"},    // E6 bell shimmer
		}
	case SoundSolve:
		// Uplifting C5 -> E5 -> G5 -> C6 victory arpeggio (~0.95s)
		return 0.95, []synthNote{
			{freq: 523.25, startSec: 0.00, durSec: 0.24, peakGain: 0.24, wave: "triangle"}, // C5
			{freq: 659.25, startSec: 0.09, durSec: 0.24, peakGain: 0.24, wave: "triangle"}, // E5
			{freq: 783.99, startSec: 0.18, durSec: 0.26, peakGain: 0.25, wave: "triangle"}, // G5
			{freq: 1046.50, startSec: 0.28, durSec: 0.64, peakGain: 0.29, wave: "triangle"}, // C6
			{freq: 1318.51, startSec: 0.31, durSec: 0.58, peakGain: 0.12, wave: "sine"},     // E6
			{freq: 1567.98, startSec: 0.35, durSec: 0.56, peakGain: 0.09, wave: "sine"},     // G6
		}
	case SoundStart:
		return 0.24, []synthNote{
			{freq: 659.25, startSec: 0.00, durSec: 0.11, peakGain: 0.18, wave: "sine"}, // E5
			{freq: 880.00, startSec: 0.07, durSec: 0.16, peakGain: 0.20, wave: "sine"}, // A5
		}
	case SoundPause:
		return 0.24, []synthNote{
			{freq: 880.00, startSec: 0.00, durSec: 0.11, peakGain: 0.18, wave: "sine"}, // A5
			{freq: 659.25, startSec: 0.07, durSec: 0.16, peakGain: 0.18, wave: "sine"}, // E5
		}
	default:
		return presetSpec(SoundOvertime)
	}
}

// wavBytes returns a cached 44.1 kHz 16-bit mono RIFF/WAVE encoding for kind.
func wavBytes(kind SoundKind) []byte {
	wavMu.Lock()
	defer wavMu.Unlock()
	if b, ok := wavCache[kind]; ok {
		return b
	}
	dur, notes := presetSpec(kind)
	b := renderWAV(dur, notes)
	wavCache[kind] = b
	return b
}

func renderWAV(durationSec float64, notes []synthNote) []byte {
	numSamples := max(1, int(math.Ceil(durationSec*wavSampleRate)))
	dataSize := numSamples * 2
	buf := make([]byte, 44+dataSize)

	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)                // PCM chunk size
	binary.LittleEndian.PutUint16(buf[20:22], 1)                 // PCM format
	binary.LittleEndian.PutUint16(buf[22:24], 1)                 // mono
	binary.LittleEndian.PutUint32(buf[24:28], wavSampleRate)     // sample rate
	binary.LittleEndian.PutUint32(buf[28:32], wavSampleRate*2)   // byte rate
	binary.LittleEndian.PutUint16(buf[32:34], 2)                 // block align
	binary.LittleEndian.PutUint16(buf[34:36], 16)                // bits per sample
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))

	for i := range numSamples {
		t := float64(i) / wavSampleRate
		var mix float64
		for _, n := range notes {
			if t < n.startSec || t >= n.startSec+n.durSec {
				continue
			}
			local := t - n.startSec
			env := 1.0
			if local < 0.012 {
				env = local / 0.012
			}
			decay := math.Exp(-5.5 * (local / n.durSec))
			if rem := n.durSec - local; rem < 0.025 {
				decay *= rem / 0.025
			}
			phase := 2 * math.Pi * n.freq * local
			var osc float64
			if n.wave == "triangle" {
				osc = (2 / math.Pi) * math.Asin(math.Sin(phase))
			} else {
				osc = math.Sin(phase)
			}
			mix += osc * n.peakGain * env * decay
		}
		sample := math.Tanh(mix)
		pcm := int16(max(-32767.0, min(32767.0, math.Round(sample*32767.0))))
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(pcm))
	}
	return buf
}
