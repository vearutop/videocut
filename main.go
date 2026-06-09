// Package main is a slicing/merging ffmpeg facade CLI tool.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	// Check if ffmpeg is available
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		fmt.Println("Error: ffmpeg binary not found in PATH")
		os.Exit(1)
	}

	args := os.Args[1:]
	if len(args) == 0 {
		runCut(nil)
		return
	}

	switch args[0] {
	case "cut":
		runCut(args[1:])
	case "merge":
		runMergeCmd(args[1:])
	case "mix":
		runMixCmd(args[1:])
	default:
		runCut(args)
	}
}

func runCut(args []string) {
	fs := flag.NewFlagSet("cut", flag.ExitOnError)
	input := fs.String("i", "", "Input video file (required)")
	start := fs.String("s", "0", "Start time (e.g. 10, 00:01:30, 1m30s)")
	duration := fs.String("t", "5", "Duration (e.g. 5, 10s, 00:00:05)")
	output := fs.String("o", "", "Output file (default: <name>.<start>.<duration>.ts)")
	_ = fs.Parse(args)

	if *input == "" {
		fmt.Println("Error: Input file is required (-i)")
		fs.Usage()
		os.Exit(1)
	}

	if *output == "" {
		base := strings.TrimSuffix(*input, filepath.Ext(*input))
		cleanStart := sanitizeTime(*start)
		cleanDuration := sanitizeTime(*duration)
		*output = fmt.Sprintf("%s.%s.%s.ts", base, cleanStart, cleanDuration)
	}

	fmt.Printf("Cutting video:\n")
	fmt.Printf("  Input: %s\n", *input)
	fmt.Printf("  Start: %s\n", *start)
	fmt.Printf("  Duration: %s\n", *duration)
	fmt.Printf("  Output: %s\n", *output)

	if err := runFFmpeg(*input, *start, *duration, *output); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Done!")
}

func runFFmpeg(input, start, duration, output string) error {
	args := []string{
		"-ss", start,
		"-i", input,
		"-t", duration,
		"-c", "copy",
		"-bsf:v", "h264_mp4toannexb",
		"-f", "mpegts",
		"-y", // overwrite without asking
		output,
	}

	cmd := exec.Command("ffmpeg", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

func runMergeCmd(args []string) {
	fs := flag.NewFlagSet("merge", flag.ExitOnError)
	dir := fs.String("dir", ".", "Directory to scan for merge mode inputs.")
	output := fs.String("o", "merged.mp4", "Output file.")
	_ = fs.Parse(args)

	if err := runMerge(*dir, *output); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Done!")
}

func runMerge(dir, output string) error {
	inputs, err := mergeInputs(dir)
	if err != nil {
		return err
	}
	if len(inputs) < 2 {
		return fmt.Errorf("merge mode requires at least two ts files in %s", dir)
	}

	tmpDir, err := os.MkdirTemp("", "videocut-merge-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	parts := make([]string, 0, len(inputs))
	for i, input := range inputs {
		part := filepath.Join(tmpDir, fmt.Sprintf("part-%04d.ts", i+1))
		fmt.Printf("Converting %s -> %s\n", input, part)
		if err := runTS(input, part); err != nil {
			return err
		}
		parts = append(parts, part)
	}

	listFile, err := os.CreateTemp(tmpDir, "tslist-*.txt")
	if err != nil {
		return err
	}
	defer listFile.Close()

	w := bufio.NewWriter(listFile)
	for _, part := range parts {
		if _, err := fmt.Fprintf(w, "file '%s'\n", part); err != nil {
			return err
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}

	fmt.Printf("Joining %d clips -> %s\n", len(parts), output)
	args := []string{
		"-f", "concat",
		"-safe", "0",
		"-i", listFile.Name(),
		"-c", "copy",
		"-movflags", "+faststart",
		"-y",
		output,
	}
	cmd := exec.Command("ffmpeg", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runMixCmd(args []string) {
	fs := flag.NewFlagSet("mix", flag.ExitOnError)
	input := fs.String("i", "", "Input video file (required)")
	audio := fs.String("audio", "", "Audio file for mix mode.")
	audioOffset := fs.String("s", "0", "Audio offset for mix mode (e.g. 38m13s).")
	audioVolume := fs.String("vol", "-6dB", "Audio volume adjustment for mix mode (e.g. -4dB).")
	output := fs.String("o", "", "Output file (default: <name>.mixed.mp4)")
	_ = fs.Parse(args)

	if *input == "" || *audio == "" {
		fmt.Println("Error: mix mode requires -i video input and -audio audio input")
		fs.Usage()
		os.Exit(1)
	}

	if *output == "" {
		base := filepath.Base(*input)
		base = strings.TrimSuffix(base, filepath.Ext(base))
		*output = filepath.Join(filepath.Dir(*input), base+".mixed.mp4")
	}

	fmt.Printf("Mixing audio:\n")
	fmt.Printf("  Video: %s\n", *input)
	fmt.Printf("  Audio: %s\n", *audio)
	fmt.Printf("  Offset: %s\n", *audioOffset)
	fmt.Printf("  Volume: %s\n", *audioVolume)
	fmt.Printf("  Output: %s\n", *output)

	if err := runMixAudio(*input, *audio, *audioOffset, *audioVolume, *output); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Done!")
}

func mergeInputs(dir string) ([]string, error) {
	patterns := []string{
		filepath.Join(dir, "*.TS"),
		filepath.Join(dir, "*.ts"),
	}

	seen := make(map[string]struct{})
	var inputs []string
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			if _, ok := seen[match]; ok {
				continue
			}
			seen[match] = struct{}{}
			inputs = append(inputs, match)
		}
	}

	return sortInputs(inputs)
}

func runTS(input, output string) error {
	args := []string{
		"-i", input,
		"-c", "copy",
		"-bsf:v", "h264_mp4toannexb",
		"-y",
		output,
	}
	cmd := exec.Command("ffmpeg", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runMixAudio(video, audio, offset, volume, output string) error {
	args := []string{
		"-i", video,
		"-stream_loop", "-1",
		"-ss", offset,
		"-i", audio,
		"-filter_complex", fmt.Sprintf("[1:a]volume=%s[music];[0:a][music]amix=inputs=2:duration=first", volume),
		"-c:v", "copy",
		"-c:a", "aac",
		"-y",
		output,
	}

	cmd := exec.Command("ffmpeg", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func sortInputs(inputs []string) ([]string, error) {
	ordered := append([]string(nil), inputs...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left, lok := parseCutTSName(filepath.Base(ordered[i]))
		right, rok := parseCutTSName(filepath.Base(ordered[j]))

		switch {
		case lok && rok:
			if left.input != right.input {
				return left.input < right.input
			}
			if left.start != right.start {
				return left.start < right.start
			}
			if left.duration != right.duration {
				return left.duration < right.duration
			}
			return ordered[i] < ordered[j]
		case lok != rok:
			return lok
		default:
			return ordered[i] < ordered[j]
		}
	})

	return ordered, nil
}

type cutTSName struct {
	input    string
	start    float64
	duration string
}

func parseCutTSName(name string) (cutTSName, bool) {
	if !strings.HasSuffix(strings.ToLower(name), ".ts") {
		return cutTSName{}, false
	}

	base := name[:len(name)-3]
	lastDot := strings.LastIndexByte(base, '.')
	if lastDot < 0 {
		return cutTSName{}, false
	}
	prevDot := strings.LastIndexByte(base[:lastDot], '.')
	if prevDot < 0 {
		return cutTSName{}, false
	}

	start, err := parseTimeValue(base[prevDot+1 : lastDot])
	if err != nil {
		return cutTSName{}, false
	}

	return cutTSName{
		input:    base[:prevDot],
		start:    start,
		duration: base[lastDot+1:],
	}, true
}

func parseTimeValue(v string) (float64, error) {
	if strings.ContainsAny(v, "hms:") {
		seconds, err := parseDurationSeconds(v)
		if err != nil {
			return 0, err
		}
		return seconds, nil
	}
	return strconv.ParseFloat(v, 64)
}

func parseDurationSeconds(v string) (float64, error) {
	parts := strings.Split(v, ":")
	if len(parts) == 1 {
		return parseDurationToken(v)
	}

	var total float64
	multiplier := 1.0
	for i := len(parts) - 1; i >= 0; i-- {
		n, err := parseDurationToken(parts[i])
		if err != nil {
			return 0, err
		}
		total += n * multiplier
		multiplier *= 60
	}
	return total, nil
}

func parseDurationToken(v string) (float64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, fmt.Errorf("empty time token")
	}
	if strings.HasSuffix(v, "h") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(v, "h"), 64)
		return n * 3600, err
	}
	if strings.HasSuffix(v, "m") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(v, "m"), 64)
		return n * 60, err
	}
	if strings.HasSuffix(v, "s") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(v, "s"), 64)
		return n, err
	}
	return strconv.ParseFloat(v, 64)
}

// sanitizeTime makes the time string safe for filenames
func sanitizeTime(t string) string {
	// Replace :, ., space with -
	replacer := strings.NewReplacer(":", "-", ".", "-", " ", "-")
	return replacer.Replace(t)
}
