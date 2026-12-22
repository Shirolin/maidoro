package audio

import (
	"encoding/binary"
	"math"
	"strings"
	"sync"
)

const (
	sampleRate = 44100
	numChans   = 1
	bitsPerSmp = 16
)

type note struct {
	freq     float64
	startSec float64
	durSec   float64
	gain     float64
	decay    float64
}

var (
	once        sync.Once
	startBytes  []byte
	breakBytes  []byte
	completeBts []byte
	overtimeBts []byte
)

func initSounds() {
	once.Do(func() {
		// Gentle ascending marimba/chime: C5 -> E5 -> G5
		startBytes = synthWAV(0.80, []note{
			{freq: 523.25, startSec: 0.00, durSec: 0.45, gain: 0.34, decay: 6.5},
			{freq: 659.25, startSec: 0.11, durSec: 0.50, gain: 0.32, decay: 6.0},
			{freq: 783.99, startSec: 0.22, durSec: 0.58, gain: 0.30, decay: 5.5},
		})

		// Warm relaxed windchime: G5 -> E5 -> C5
		breakBytes = synthWAV(0.95, []note{
			{freq: 783.99, startSec: 0.00, durSec: 0.55, gain: 0.30, decay: 5.0},
			{freq: 659.25, startSec: 0.15, durSec: 0.60, gain: 0.30, decay: 4.8},
			{freq: 523.25, startSec: 0.30, durSec: 0.65, gain: 0.32, decay: 4.5},
		})

		// Cheerful celebratory arpeggio: C5 -> E5 -> G5 -> C6
		completeBts = synthWAV(1.30, []note{
			{freq: 523.25, startSec: 0.00, durSec: 0.50, gain: 0.30, decay: 5.5},
			{freq: 659.25, startSec: 0.10, durSec: 0.55, gain: 0.30, decay: 5.2},
			{freq: 783.99, startSec: 0.20, durSec: 0.65, gain: 0.30, decay: 4.8},
			{freq: 1046.50, startSec: 0.32, durSec: 0.95, gain: 0.34, decay: 3.8},
		})

		// Gentle overtime chime: two soft warm notes E5 -> G5 (not the celebrate arpeggio)
		overtimeBts = synthWAV(0.85, []note{
			{freq: 659.25, startSec: 0.00, durSec: 0.50, gain: 0.24, decay: 6.2},
			{freq: 783.99, startSec: 0.14, durSec: 0.58, gain: 0.22, decay: 5.6},
		})
	})
}

// StartWAV returns the synthesized gentle start chime as WAV bytes.
func StartWAV() []byte {
	initSounds()
	return startBytes
}

// BreakWAV returns the synthesized gentle break chime as WAV bytes.
func BreakWAV() []byte {
	initSounds()
	return breakBytes
}

// CompleteWAV returns the synthesized gentle completion chord as WAV bytes.
func CompleteWAV() []byte {
	initSounds()
	return completeBts
}

// BuiltinWAV returns a built-in chime by name ("start", "break", "complete",
// "overtime", optionally with a ".wav" suffix).
func BuiltinWAV(name string) ([]byte, bool) {
	initSounds()
	key := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".wav")
	switch key {
	case "start":
		return startBytes, true
	case "break":
		return breakBytes, true
	case "complete":
		return completeBts, true
	case "overtime":
		return overtimeBts, true
	default:
		return nil, false
	}
}

func synthWAV(totalSec float64, notes []note) []byte {
	totalSamples := int(math.Ceil(totalSec * sampleRate))
	mix := make([]float64, totalSamples)

	const attackSec = 0.008
	const twoPi = 2 * math.Pi

	for _, n := range notes {
		startIdx := int(n.startSec * sampleRate)
		durSamples := int(n.durSec * sampleRate)
		for i := 0; i < durSamples; i++ {
			idx := startIdx + i
			if idx < 0 || idx >= totalSamples {
				continue
			}
			t := float64(i) / sampleRate
			env := math.Exp(-n.decay * t)
			if t < attackSec {
				env *= t / attackSec
			}
			// Soft fade-out in last 20ms to avoid clicks.
			if rem := n.durSec - t; rem < 0.02 {
				env *= math.Max(0, rem/0.02)
			}
			// Fundamental + subtle 2nd & 3rd overtones for warm marimba/windchime tone.
			sig := math.Sin(twoPi*n.freq*t) +
				0.22*math.Sin(twoPi*n.freq*2*t)*math.Exp(-n.decay*1.4*t) +
				0.07*math.Sin(twoPi*n.freq*3*t)*math.Exp(-n.decay*2.0*t)
			mix[idx] += n.gain * env * sig
		}
	}

	return encodePCM16WAV(mix)
}

func encodePCM16WAV(samples []float64) []byte {
	dataSize := len(samples) * (bitsPerSmp / 8) * numChans
	buf := make([]byte, 44+dataSize)

	// RIFF header
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")

	// fmt chunk
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16) // PCM fmt chunk size
	binary.LittleEndian.PutUint16(buf[20:22], 1)  // PCM format
	binary.LittleEndian.PutUint16(buf[22:24], numChans)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	byteRate := sampleRate * numChans * (bitsPerSmp / 8)
	binary.LittleEndian.PutUint32(buf[28:32], uint32(byteRate))
	blockAlign := numChans * (bitsPerSmp / 8)
	binary.LittleEndian.PutUint16(buf[32:34], uint16(blockAlign))
	binary.LittleEndian.PutUint16(buf[34:36], bitsPerSmp)

	// data chunk
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))

	offset := 44
	for _, s := range samples {
		// Soft tanh limiter to prevent harsh clipping when notes overlap.
		if s > 0.95 || s < -0.95 {
			s = math.Tanh(s)
		}
		v := int16(math.Round(s * 32767))
		binary.LittleEndian.PutUint16(buf[offset:offset+2], uint16(v))
		offset += 2
	}
	return buf
}
