package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/yanwend11/cs2-clipei/core/sequences"
)

type App struct {
	ctx    context.Context
	store  *store
	mu     sync.Mutex
	jobs   []*Job
	cancel map[string]context.CancelFunc
	// renderSem serializes CS2 renders: one game instance at a time,
	// even when several jobs/batches are queued.
	renderSem chan struct{}
	// ytPending é o fluxo OAuth do YouTube em andamento (loopback).
	ytPending *ytAuthPending
	// captureDir é a pasta da sessão de captura para vídeo em
	// andamento (modo captura, v0.21.0).
	captureDir string
}

func NewApp() *App {
	return &App{store: loadStore(), cancel: map[string]context.CancelFunc{}, renderSem: make(chan struct{}, 1)}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) emit(event string, data any) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, event, data)
	}
}

func (a *App) GetState() AppState {
	a.mu.Lock()
	defer a.mu.Unlock()
	jobs := make([]Job, 0, len(a.jobs))
	for _, j := range a.jobs {
		jobs = append(jobs, *j)
	}
	return AppState{
		Version:  appVersion,
		Library:  a.store.library,
		Settings: a.store.settings,
		Setup:    a.setupStatus(),
		Jobs:     jobs,
	}
}

func (a *App) GetSetupStatus() SetupStatus { return a.setupStatus() }

// OpenExternal abre um link conhecido do projeto no navegador
// padrão (aba Sobre). Lista fechada: nunca URL vinda de fora.
func (a *App) OpenExternal(which string) {
	urls := map[string]string{
		"github":  "https://github.com/yanwend11/cs2-clipei",
		"youtube": "https://youtu.be/acaumsLfRvU",
	}
	if u, ok := urls[which]; ok && a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, u)
	}
}

// ImportDemoDialog opens a file picker for a .dem and imports it.
func (a *App) ImportDemoDialog() (LibraryEntry, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Importar demo do CS2",
		Filters: []runtime.FileFilter{
			{DisplayName: "Demo do CS2 (*.dem)", Pattern: "*.dem"},
		},
	})
	if err != nil {
		return LibraryEntry{}, err
	}
	if path == "" {
		return LibraryEntry{}, fmt.Errorf("cancelado")
	}
	return a.ImportDemoPath(path)
}

func (a *App) ImportDemoPath(path string) (LibraryEntry, error) {
	if !strings.EqualFold(filepath.Ext(path), ".dem") {
		return LibraryEntry{}, fmt.Errorf("arquivo não é uma demo (.dem)")
	}
	if _, err := os.Stat(path); err != nil {
		return LibraryEntry{}, err
	}
	a.emit("parse:progress", "Lendo a demo…")
	summary, err := parseDemo(path)
	if err != nil {
		return LibraryEntry{}, err
	}
	entry := LibraryEntry{
		ID:         fmt.Sprintf("demo-%d", time.Now().UnixNano()),
		Name:       filepath.Base(path),
		ImportedAt: time.Now().Format(time.RFC3339),
		Summary:    summary,
	}
	a.mu.Lock()
	// Replace an existing entry for the same file.
	found := false
	for i, e := range a.store.library {
		if e.Summary.DemoPath == path {
			entry.ID = e.ID
			a.store.library[i] = entry
			found = true
			break
		}
	}
	if !found {
		a.store.library = append([]LibraryEntry{entry}, a.store.library...)
	}
	a.mu.Unlock()
	if err := a.store.saveLibrary(); err != nil {
		return entry, err
	}
	a.emit("library:changed", entry)
	return entry, nil
}

func (a *App) RemoveDemo(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.store.library[:0]
	for _, e := range a.store.library {
		if e.ID != id {
			out = append(out, e)
		}
	}
	a.store.library = out
	return a.store.saveLibrary()
}

func (a *App) GenerateSequences(demoID, playerSteamID string) (SequenceResult, error) {
	return a.GenerateSequencesFiltered(demoID, playerSteamID, SequenceFilter{})
}

// GenerateSequencesFiltered generates clips honoring round/kill filters.
func (a *App) GenerateSequencesFiltered(demoID, playerSteamID string, filter SequenceFilter) (SequenceResult, error) {
	entry, err := a.findDemo(demoID)
	if err != nil {
		return SequenceResult{}, err
	}
	s := a.store.settings
	opts := sequences.Options{
		PreSeconds: s.Pre, PostSeconds: s.Post,
		MultiKillGapSeconds: s.MultiGap, MergeGapSeconds: s.MergeGap,
	}
	var kills []sequences.Kill
	for _, k := range entry.Summary.Kills {
		kills = append(kills, sequences.Kill{Tick: k.Tick, AttackerSteamID: k.AttackerSteamID, Round: k.Round})
	}
	seqs := sequences.Generate(kills, playerSteamID, entry.Summary.TickRate, entry.Summary.DurationTicks, opts)
	seqs = filterSequences(seqs, entry.Summary.Kills, playerSteamID, filter)
	name := ""
	for _, p := range entry.Summary.Players {
		if p.SteamID == playerSteamID {
			name = p.Name
		}
	}
	total := 0.0
	for _, sq := range seqs {
		if entry.Summary.TickRate > 0 {
			total += float64(sq.EndTick-sq.StartTick) / entry.Summary.TickRate
		}
	}
	return SequenceResult{Sequences: seqs, TotalSeconds: total, PlayerName: name, PlayerSteamID: playerSteamID}, nil
}

func (a *App) findDemo(id string) (LibraryEntry, error) {
	for _, e := range a.store.library {
		if e.ID == id {
			return e, nil
		}
	}
	return LibraryEntry{}, fmt.Errorf("demo não encontrada na biblioteca")
}

// InstallTools downloads HLAE + FFmpeg (pinned, hash-checked) and,
// when their options are on, the mirv_pov fork DLL and/or the
// ReShade experimental into their separate folders (also pinned
// and hash-checked).
// Only ever called from an explicit button in the UI.
func (a *App) InstallTools() (SetupStatus, error) {
	s := normalizeSettings(a.store.settings)
	err := installTools(
		func(line string) { a.emit("setup:log", line) },
		func(p DownloadProgress) { a.emit("setup:progress", p) },
		s.MirvPov, s.Reshade,
	)
	st := a.setupStatus()
	a.emit("setup:changed", st)
	return st, err
}

func (a *App) SaveSettings(s Settings) (Settings, error) {
	s = normalizeSettings(s)
	a.store.settings = s
	return s, a.store.saveSettings()
}

func (a *App) ChooseOutputDir() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Pasta de saída dos clips"})
	if err != nil || dir == "" {
		return a.store.settings.OutputDir, err
	}
	a.store.settings.OutputDir = dir
	return dir, a.store.saveSettings()
}

func (a *App) ChooseCS2Path() (SetupStatus, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Selecione o cs2.exe",
		Filters: []runtime.FileFilter{{DisplayName: "cs2.exe", Pattern: "cs2.exe"}},
	})
	if err != nil || path == "" {
		return a.setupStatus(), err
	}
	a.store.settings.CS2Path = path
	_ = a.store.saveSettings()
	return a.setupStatus(), nil
}

// ChooseReshadePreset abre o seletor do preset .ini do ReShade
// experimental e persiste o caminho nas settings. Os shaders do
// preset são procurados na pasta dele (ver reshadeSearchPaths).
func (a *App) ChooseReshadePreset() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Preset do ReShade (.ini)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Preset do ReShade (*.ini)", Pattern: "*.ini"},
		},
	})
	if err != nil || path == "" {
		return a.store.settings.ReshadePresetPath, err
	}
	a.store.settings.ReshadePresetPath = path
	return path, a.store.saveSettings()
}

// StartRender queues one sequence render and returns the job.
func (a *App) StartRender(req RenderRequest) (Job, error) {
	jobs, err := a.startBatch(BatchRenderRequest{
		DemoID: req.DemoID, PlayerSteamID: req.PlayerSteamID,
		PlayerName: req.PlayerName, PlayerEntityID: req.PlayerEntityID,
		Sequences: []sequences.Sequence{req.Sequence},
	})
	if err != nil {
		return Job{}, err
	}
	return jobs[0], nil
}

// StartRenderBatch queues every selected clip and records them all
// in a single CS2/HLAE session, optionally concatenating the finished
// MP4s into a single video at the end.
func (a *App) StartRenderBatch(req BatchRenderRequest) ([]Job, error) {
	if len(req.Sequences) == 0 {
		return nil, fmt.Errorf("nenhum clip selecionado")
	}
	return a.startBatch(req)
}

func (a *App) startBatch(req BatchRenderRequest) ([]Job, error) {
	entry, err := a.findDemo(req.DemoID)
	if err != nil {
		return nil, err
	}
	batchID := fmt.Sprintf("batch-%d", time.Now().UnixNano())
	ctx, cancel := context.WithCancel(context.Background())
	jobs := make([]*Job, 0, len(req.Sequences))
	for i, seq := range req.Sequences {
		job := &Job{
			ID:        fmt.Sprintf("job-%d-%d", time.Now().UnixNano(), i),
			Title:     fmt.Sprintf("%s · %s · round %d · %s (%d/%d)", entry.Summary.Map, req.PlayerName, seq.Round, seq.ID, i+1, len(req.Sequences)),
			Status:    "queued",
			CreatedAt: time.Now().Format(time.RFC3339),
			Logs:      []string{},
			BatchID:   batchID, Index: i + 1, Total: len(req.Sequences),
		}
		jobs = append(jobs, job)
	}
	a.mu.Lock()
	// Newest batch first in the list, clips in order inside it.
	a.jobs = append(append([]*Job{}, jobs...), a.jobs...)
	for _, j := range jobs {
		a.cancel[j.ID] = cancel
	}
	a.mu.Unlock()
	for _, j := range jobs {
		a.emit("job:changed", *j)
	}
	go a.runBatch(ctx, cancel, entry, req, jobs)
	out := make([]Job, len(jobs))
	for i, j := range jobs {
		out[i] = *j
	}
	return out, nil
}

// runBatch records every selected clip in ONE CS2/HLAE session
// (user requirement), muxes each take into an MP4 with audio, then
// joins all clips into ONE video with audio (the main delivery;
// individual clips stay in the output folder too). Raw takes are
// deleted only after that final video validates.
func (a *App) runBatch(ctx context.Context, cancel context.CancelFunc, entry LibraryEntry, req BatchRenderRequest, jobs []*Job) {
	defer cancel()
	// One CS2 session at a time across all batches.
	select {
	case a.renderSem <- struct{}{}:
		defer func() { <-a.renderSem }()
	case <-ctx.Done():
		for _, job := range jobs {
			job.Error = "Cancelado pelo usuário."
			a.setJobStatus(job, "cancelled", job.Progress)
			a.writeJobLog(job)
		}
		return
	}
	for _, job := range jobs {
		a.setJobStatus(job, "preparing", 5)
	}
	recordDir, anyFailed := a.runBatchSession(ctx, jobs, req, entry)
	if ctx.Err() != nil {
		return
	}
	// Finished clips in demo order (start tick), not selection order.
	type doneClip struct {
		start  int
		output string
	}
	var done []doneClip
	for i, job := range jobs {
		if job.Status == "done" && job.Output != "" {
			done = append(done, doneClip{req.Sequences[i].StartTick, job.Output})
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].start < done[j].start })
	outputs := make([]string, len(done))
	for i, d := range done {
		outputs[i] = d.output
	}

	concatOK := true
	if req.Concat && len(outputs) > 1 {
		job := &Job{
			ID:        fmt.Sprintf("job-%d-concat", time.Now().UnixNano()),
			Title:     fmt.Sprintf("%s · %s · vídeo único com todos os clips (%d, com áudio)", entry.Summary.Map, req.PlayerName, len(outputs)),
			Status:    "encoding",
			CreatedAt: time.Now().Format(time.RFC3339),
			Logs:      []string{},
			BatchID:   jobs[0].BatchID, Index: len(jobs) + 1, Total: len(jobs) + 1,
		}
		a.mu.Lock()
		a.jobs = append([]*Job{job}, a.jobs...)
		a.mu.Unlock()
		a.emit("job:changed", *job)
		a.setJobStatus(job, "encoding", 10)
		out, err := a.concatOutputs(ctx, job, outputs, entry.Summary.Map, req.PlayerName)
		if err != nil {
			concatOK = false
			job.Error = err.Error() + " Os clips individuais com áudio estão na pasta de saída."
			a.jobLog(job, "Erro: "+job.Error)
			a.setJobStatus(job, "error", job.Progress)
		} else {
			job.Output = out
			a.setJobStatus(job, "done", 100)
		}
		a.writeJobLog(job)
	}
	// Raw takes (video.mp4 + audio.wav per clip) only go away once
	// the final delivery is validated; on any failure they stay as
	// evidence / manual-recovery material.
	if recordDir != "" {
		if concatOK && !anyFailed {
			_ = os.RemoveAll(recordDir)
		} else {
			a.jobLog(jobs[0], "Takes brutos mantidos para diagnóstico: "+recordDir)
			a.writeJobLog(jobs[0])
		}
	}
}

func (a *App) CancelRender(jobID string) {
	a.mu.Lock()
	cancel := a.cancel[jobID]
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) setJobStatus(job *Job, status string, progress int) {
	job.Status = status
	job.Progress = progress
	a.emit("job:changed", *job)
}

func (a *App) jobLog(job *Job, line string) {
	job.Logs = append(job.Logs, time.Now().Format("15:04:05")+" "+line)
	a.emit("job:changed", *job)
}

func (a *App) writeJobLog(job *Job) {
	dir := filepath.Join(dataDir(), "jobs", job.ID)
	_ = os.MkdirAll(dir, 0o755)
	content := strings.Join(job.Logs, "\n") + "\nStatus: " + job.Status + "\nSaída: " + job.Output + "\nErro: " + job.Error + "\n"
	_ = os.WriteFile(filepath.Join(dir, "job.log"), []byte(content), 0o644)
}
