// Command wakecheck runs a wake word over recordings with the detector the device has, and says how many
// of them wake it: once a file, or, with -hours, how often an hour, the files played one after the other.
//
//	go run ./cmd/wakecheck -model justy.tflite [-hours] <folder of 16 kHz mono wav files>...
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/zserge/microwakeword"

	"github.com/HuskerMinion/techo5/echod/internal/lib/mwwfront"
)

const rate = 16000

func main() {
	model := flag.String("model", "", "the .tflite")
	hours := flag.Bool("hours", false, "count wakes an hour, not files")
	window := flag.Int("window", 5, "sliding_window_size of the manifest")
	jobs := flag.Int("jobs", runtime.NumCPU()/2, "files at a time")
	flag.Parse()
	cuts := []float64{0.5, 0.7, 0.8, 0.85, 0.9, 0.95, 0.97, 0.99}
	for _, dir := range flag.Args() {
		files, err := filepath.Glob(filepath.Join(dir, "*.wav"))
		if err != nil || len(files) == 0 {
			log.Fatalf("no recordings in %s: %v", dir, err)
		}
		var mu sync.Mutex
		var wg sync.WaitGroup
		wakes, total := make([]int, len(cuts)), 0
		for j := range *jobs {
			wg.Go(func() {
				det, err := microwakeword.NewDetector(microwakeword.Config{ModelPath: *model, ProbabilityCutoff: 2, SlidingWindowSize: *window, FeaturesStepMs: 10})
				if err != nil {
					log.Fatal(err)
				}
				for i := j; i < len(files); i += *jobs {
					pcm, err := read(files[i])
					if err != nil {
						log.Fatal(files[i], ": ", err)
					}
					n := run(det, pcm, cuts, *hours)
					mu.Lock()
					total += len(pcm)
					for k := range n {
						wakes[k] += n[k]
					}
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		fmt.Printf("%s: %d files, %.2f h\n", dir, len(files), float64(total)/rate/3600)
		for k, c := range cuts {
			if *hours {
				fmt.Printf("  %.2f  %4d wakes  %.2f an hour\n", c, wakes[k], float64(wakes[k])/(float64(total)/rate/3600))
			} else {
				fmt.Printf("  %.2f  %5.1f %%\n", c, 100*float64(wakes[k])/float64(len(files)))
			}
		}
	}
}

// run is how often pcm wakes the detector at each cutoff, at most once a file unless every; after a wake
// the device is deaf for a moment.
//
// The features come from mwwfront, as the device's do for a wake word that is not one of the image's
// (feature/detect: exactFor). The detector's own front end scores lower.
func run(det *microwakeword.Detector, pcm []int16, cuts []float64, every bool) []int {
	const block, window, deaf = rate / 100, rate * 3 / 100, 2 * rate
	det.Reset()
	front := mwwfront.New(10)
	out, last := make([]int, len(cuts)), make([]int, len(cuts))
	// A room, before anything is said and after it.
	pcm = append(append(make([]int16, rate), pcm...), make([]int16, rate/2)...)
	for at := 0; at+window <= len(pcm); at += block {
		frame := make([]int8, mwwfront.Channels)
		for i, v := range front.ProcessFrame(pcm[at : at+window]) {
			frame[i] = int8(max(-128, min(127, (int32(v)*256+333)/666-128)))
		}
		det.ProcessFeatures([][]int8{frame})
		if at < rate/2 {
			continue // still settling
		}
		score := det.SlidingAverage()
		for k, c := range cuts {
			if score >= c && (out[k] == 0 || every && at-last[k] > deaf) {
				out[k]++
				last[k] = at
			}
		}
	}
	return out
}

// read is the samples of a mono 16 kHz wav file, 16 bit or 32 bit float.
func read(path string) ([]int16, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 12 || string(b[:4]) != "RIFF" {
		return nil, fmt.Errorf("not a wav file")
	}
	bits := 0
	for at := 12; at+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[at+4:]))
		body := b[at+8 : min(at+8+size, len(b))]
		switch string(b[at : at+4]) {
		case "fmt ":
			if len(body) < 16 {
				return nil, fmt.Errorf("a short header")
			}
			bits = int(binary.LittleEndian.Uint16(body[14:]))
			if binary.LittleEndian.Uint16(body[2:]) != 1 || binary.LittleEndian.Uint32(body[4:]) != rate {
				return nil, fmt.Errorf("not mono at 16 kHz")
			}
		case "data":
			out := make([]int16, len(body)/max(bits/8, 1))
			for i := range out {
				switch bits {
				case 16:
					out[i] = int16(binary.LittleEndian.Uint16(body[2*i:]))
				case 32:
					f := math.Float32frombits(binary.LittleEndian.Uint32(body[4*i:]))
					out[i] = int16(max(-1, min(1, f)) * 32767)
				default:
					return nil, fmt.Errorf("%d bits a sample", bits)
				}
			}
			return out, nil
		}
		at += 8 + size + size&1
	}
	return nil, fmt.Errorf("no samples")
}
