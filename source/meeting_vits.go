package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed meeting_voice.py
var meetingVoiceProgram string

type vitsProcess struct {
	python, model string
	cmd           *exec.Cmd
	input         io.WriteCloser
	output        *json.Decoder
	idle          *time.Timer
}

var voiceProcess struct {
	sync.Mutex
	worker *vitsProcess
}

func wordTiming(marks []int, text string) string {
	if len(marks) == 0 || len(marks) > 600 || len(marks) != len(strings.Fields(text)) {
		return ""
	}
	tokens := make([]string, len(marks))
	for i, x := range marks {
		if x < 0 || x > 360000 || i > 0 && x < marks[i-1] {
			return ""
		}
		tokens[i] = strconv.Itoa(x)
	}
	return strings.Join(tokens, ",")
}

func vitsPaths(locale, role string) (string, string) {
	if locale != "fa" {
		return "", ""
	}
	bin := os.Getenv("PAA_VITS_PYTHON")
	model := os.Getenv("PAA_VITS_FA")
	if _, ok := meetingNames[role]; ok {
		if path := os.Getenv("PAA_VITS_FA_" + strings.ToUpper(role)); path != "" {
			model = path
		}
	}
	if !filepath.IsAbs(bin) || !filepath.IsAbs(model) {
		return "", ""
	}
	return bin, model
}

// The shared voice slot serializes playback. Reuse weights across short turns,
// retaining no session credential, host profile or meeting history.
func stopVitsLocked() {
	p := voiceProcess.worker
	if p == nil {
		return
	}
	voiceProcess.worker = nil
	if p.idle != nil {
		p.idle.Stop()
	}
	p.cmd.Process.Kill()
	p.input.Close()
	p.cmd.Wait()
}

type voiceTiming struct{ Words, Mouth string }

func renderVits(ctx context.Context, python, model, text, path string) (voiceTiming, error) {
	voiceProcess.Lock()
	defer voiceProcess.Unlock()
	if err := ctx.Err(); err != nil {
		return voiceTiming{}, err
	}
	p := voiceProcess.worker
	if p == nil || p.python != python || p.model != model {
		stopVitsLocked()
		cmd := exec.Command(python, "-I", "-B", "-u", "-c", meetingVoiceProgram, model)
		cmd.Dir = filepath.Dir(python)
		cmd.Env = []string{"HF_HUB_OFFLINE=1", "TRANSFORMERS_OFFLINE=1", "HF_HUB_DISABLE_TELEMETRY=1", "OMP_NUM_THREADS=2"}
		for _, k := range []string{"PATH", "SystemRoot", "WINDIR", "TEMP", "TMP", "HOME", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "LANG", "LC_ALL"} {
			if v, ok := os.LookupEnv(k); ok {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
		}
		input, e := cmd.StdinPipe()
		if e != nil {
			return voiceTiming{}, e
		}
		output, e := cmd.StdoutPipe()
		if e != nil {
			input.Close()
			return voiceTiming{}, e
		}
		if e = cmd.Start(); e != nil {
			input.Close()
			output.Close()
			return voiceTiming{}, e
		}
		p = &vitsProcess{python: python, model: model, cmd: cmd, input: input, output: json.NewDecoder(output)}
		voiceProcess.worker = p
	}
	if p.idle != nil {
		p.idle.Stop()
	}
	var response struct {
		OK    bool
		Marks []int
		Mouth string
	}
	done := make(chan error, 1)
	go func() {
		if err := json.NewEncoder(p.input).Encode(map[string]string{"text": text, "path": path}); err != nil {
			done <- err
			return
		}
		done <- p.output.Decode(&response)
	}()
	select {
	case <-ctx.Done():
		stopVitsLocked()
		<-done
		return voiceTiming{}, ctx.Err()
	case err := <-done:
		if err != nil {
			stopVitsLocked()
			return voiceTiming{}, err
		}
	}
	var timer *time.Timer
	timer = time.AfterFunc(90*time.Second, func() {
		voiceProcess.Lock()
		defer voiceProcess.Unlock()
		if voiceProcess.worker == p && p.idle == timer {
			stopVitsLocked()
		}
	})
	p.idle = timer
	if !response.OK {
		return voiceTiming{}, errors.New("speech unavailable")
	}
	if len(response.Mouth) > 3000 || strings.Trim(response.Mouth, "012345") != "" {
		response.Mouth = ""
	}
	return voiceTiming{wordTiming(response.Marks, text), response.Mouth}, nil
}
