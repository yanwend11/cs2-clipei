package main

// Compilação 16:9 estilo fragmovie (v0.20.0): o usuário escolhe
// clips já renderizados de DIFERENTES partidas/demos (pasta de saída
// ou arquivos avulsos), ordena, e o app monta UM vídeo longo 16:9
// com o FFmpeg do setup — normalização de resolução/fps, cortes
// secos ou transições curtas (fade/hblur via xfade + acrossfade),
// música contínua do usuário com ducking sob o áudio do jogo e
// fade in/out, texto estilizado pontual (título/canal), intro/outro
// curtos opcionais e loudness consistente (loudnorm -14 LUFS, alvo
// do YouTube). Referência de formato: fragmovies POV tipo
// "XANTARES - VIRTUAL INSANITY" — entra direto no gameplay, música
// contínua sobre os clips, cortes entre jogadas/mapas.
//
// A compilação é um arquivo NOVO na pasta de saída; os clips
// originais nunca são tocados, e falha vira erro no job sem apagar
// nada. O vertical 9:16 da edição automática continua existindo
// como opção secundária por clip (Configurações → Edição).

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// RenderedClip é um MP4 já gerado (ou escolhido pelo usuário) que
// pode entrar numa compilação.
type RenderedClip struct {
	Path      string  `json:"path"`
	Name      string  `json:"name"`
	Map       string  `json:"map"`
	Player    string  `json:"player"`
	Duration  float64 `json:"duration"` // segundos (ffprobe; 0 = não medido)
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	SizeMB    float64 `json:"sizeMb"`
	Modified  string  `json:"modified"`  // RFC3339
	Thumbnail string  `json:"thumbnail"` // data URL jpeg ou "" (fallback visual)
	HasMeta   bool    `json:"hasMeta"`   // metadado de kills p/ sincronizar
	Kills     int     `json:"kills"`     // kills do jogador no clip (metadado)
}

// parseClipName extrai mapa/jogador dos nomes que o próprio app
// gera: "<mapa>_<jogador>_roundNN_<seq>.mp4" (clip) e
// "cs2-clipei-<mapa>-<jogador>-<data>.mp4" (vídeo único). Nome fora
// do padrão devolve vazio — a UI mostra só o nome do arquivo.
func parseClipName(name string) (mapName, player string) {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if strings.HasPrefix(base, "cs2-clipei-") {
		parts := strings.Split(strings.TrimPrefix(base, "cs2-clipei-"), "-")
		if len(parts) >= 2 {
			return parts[0], parts[1]
		}
		return "", ""
	}
	parts := strings.Split(base, "_")
	for i, p := range parts {
		if i >= 2 && strings.HasPrefix(p, "round") {
			// Mapa pode ter "_" (de_dust2); jogador é o segmento
			// imediatamente antes do round.
			return strings.Join(parts[:i-1], "_"), parts[i-1]
		}
	}
	return "", ""
}

var clipExts = map[string]bool{".mp4": true, ".mov": true, ".mkv": true, ".webm": true}

// describeClip mede um arquivo de vídeo e gera a miniatura
// (cacheada em dataDir/thumbs por caminho+mtime).
func describeClip(ctx context.Context, path string) (RenderedClip, error) {
	st, err := os.Stat(path)
	if err != nil {
		return RenderedClip{}, err
	}
	if st.IsDir() || !clipExts[strings.ToLower(filepath.Ext(path))] {
		return RenderedClip{}, fmt.Errorf("%s não é um vídeo suportado (mp4/mov/mkv/webm)", filepath.Base(path))
	}
	mapName, player := parseClipName(st.Name())
	c := RenderedClip{
		Path: path, Name: st.Name(), Map: mapName, Player: player,
		SizeMB:   float64(st.Size()) / 1048576,
		Modified: st.ModTime().Format(time.RFC3339),
	}
	if info, err := probeMedia(ctx, path); err == nil {
		c.Duration, c.Width, c.Height = info.duration, info.width, info.height
	}
	c.Thumbnail = clipThumbnail(ctx, path, st)
	c.HasMeta, c.Kills = clipMetaSummary(path)
	return c, nil
}

// clipThumbnail extrai um frame (1s, ou 10% se o clip for curto)
// como JPEG pequeno em data URL. Falha = "" e a UI usa o fallback
// (gradiente + nome do mapa), nunca quebra a listagem.
func clipThumbnail(ctx context.Context, path string, st os.FileInfo) string {
	sum := sha256.Sum256([]byte(path + "|" + strconv.FormatInt(st.ModTime().Unix(), 10) +
		"|" + strconv.FormatInt(st.Size(), 10)))
	cache := filepath.Join(dataDir(), "thumbs", hex.EncodeToString(sum[:16])+".jpg")
	if b, err := os.ReadFile(cache); err == nil && len(b) > 0 {
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
	}
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		return ""
	}
	tmp := cache + ".tmp.jpg"
	cmd := exec.CommandContext(ctx, ffmpegExe(), "-y", "-ss", "1", "-i", path,
		"-frames:v", "1", "-vf", "scale=384:-2", "-q:v", "5", tmp)
	hideWindow(cmd)
	if err := cmd.Run(); err != nil {
		// Clip muito curto: tenta o primeiro frame.
		cmd = exec.CommandContext(ctx, ffmpegExe(), "-y", "-i", path,
			"-frames:v", "1", "-vf", "scale=384:-2", "-q:v", "5", tmp)
		hideWindow(cmd)
		if err := cmd.Run(); err != nil {
			_ = os.Remove(tmp)
			return ""
		}
	}
	b, err := os.ReadFile(tmp)
	if err != nil || len(b) == 0 {
		_ = os.Remove(tmp)
		return ""
	}
	_ = os.Rename(tmp, cache)
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
}

// ListRenderedClips lista os vídeos da pasta de saída (mais novos
// primeiro, teto de 200) para montar a compilação. Arquivos
// temporários e compilações anteriores ficam de fora da lista
// principal? Não: vídeo único de uma partida pode entrar; só os
// .tmp e os derivados verticais/editados são escondidos para não
// poluir (o usuário pode adicioná-los pelo seletor de arquivos).
func (a *App) ListRenderedClips() ([]RenderedClip, error) {
	s := normalizeSettings(a.store.settings)
	entries, err := os.ReadDir(s.OutputDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []RenderedClip{}, nil
		}
		return nil, err
	}
	type cand struct {
		path string
		mod  time.Time
	}
	var cands []cand
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !clipExts[strings.ToLower(filepath.Ext(name))] {
			continue
		}
		lower := strings.ToLower(name)
		if strings.Contains(lower, ".tmp.") || strings.HasSuffix(lower, "-vertical.mp4") ||
			strings.HasSuffix(lower, "-editado.mp4") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		cands = append(cands, cand{filepath.Join(s.OutputDir, name), info.ModTime()})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	if len(cands) > 200 {
		cands = cands[:200]
	}
	out := make([]RenderedClip, 0, len(cands))
	for _, c := range cands {
		if clip, err := describeClip(context.Background(), c.path); err == nil {
			out = append(out, clip)
		}
	}
	return out, nil
}

// ChooseClipFiles deixa adicionar vídeos de qualquer pasta (clips de
// outras partidas/máquinas) à compilação.
func (a *App) ChooseClipFiles() ([]RenderedClip, error) {
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Adicionar clips à compilação",
		Filters: []runtime.FileFilter{
			{DisplayName: "Vídeo (*.mp4;*.mov;*.mkv;*.webm)", Pattern: "*.mp4;*.mov;*.mkv;*.webm"},
		},
	})
	if err != nil {
		return nil, err
	}
	out := []RenderedClip{}
	for _, p := range paths {
		if clip, err := describeClip(context.Background(), p); err == nil {
			out = append(out, clip)
		}
	}
	return out, nil
}

// CompilationRequest é o pedido de montagem vindo da aba Compilação.
type CompilationRequest struct {
	Clips         []string `json:"clips"`      // caminhos, NA ORDEM escolhida
	Title         string   `json:"title"`      // texto estilizado / nome do arquivo
	Transition    string   `json:"transition"` // corte|fade|blur
	TransitionSec float64  `json:"transitionSec"`
	MusicPath     string   `json:"musicPath"` // "" = sem música
	MusicVolume   int      `json:"musicVolume"`
	MusicDucking  bool     `json:"musicDucking"`
	TextPosition  string   `json:"textPosition"` // inicio|meio|nenhum
	Intro         bool     `json:"intro"`
	Outro         bool     `json:"outro"`
	// Preset de edição (v0.26.0): ""|desligado = comportamento
	// atual; "limpo" = intro sobreposta + cortes; "fragmovie" =
	// intro + kill/corte sincronizados com a batida + flash na
	// kill. Com preset ligado, texto/cartões antigos são
	// substituídos pela intro sobreposta.
	Preset       string  `json:"preset"`
	BeatBPM      float64 `json:"beatBpm"`      // 0 = detectar; >0 = manual
	BeatOffsetMs int     `json:"beatOffsetMs"` // ajuste fino da grade
}

func normalizeCompilation(req CompilationRequest, s Settings) CompilationRequest {
	switch req.Transition {
	case "corte", "fade", "blur":
	default:
		req.Transition = "fade"
	}
	if req.TransitionSec <= 0 {
		req.TransitionSec = 0.4
	}
	if req.TransitionSec < 0.1 {
		req.TransitionSec = 0.1
	}
	if req.TransitionSec > 2 {
		req.TransitionSec = 2
	}
	switch req.TextPosition {
	case "inicio", "meio", "nenhum":
	default:
		req.TextPosition = "inicio"
	}
	switch req.Preset {
	case "", "desligado", "limpo", "fragmovie":
	default:
		req.Preset = ""
	}
	if req.BeatBPM < 0 || req.BeatBPM > 300 {
		req.BeatBPM = 0
	}
	if req.BeatOffsetMs < -2000 {
		req.BeatOffsetMs = -2000
	}
	if req.BeatOffsetMs > 2000 {
		req.BeatOffsetMs = 2000
	}
	if len(req.Title) > 80 {
		req.Title = req.Title[:80]
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.MusicVolume <= 0 {
		req.MusicVolume = s.EditMusicVolume
	}
	if req.MusicVolume > 100 {
		req.MusicVolume = 100
	}
	return req
}

// compilationSize: 16:9 sempre. Usa a resolução de SAÍDA do vídeo
// quando ela já é 16:9 (ex.: gravação 1280x960 com saída
// 1920x1080 compila em 1080p); senão 1920x1080 (alvo YouTube).
func compilationSize(s Settings) (int, int) {
	ow, oh := outputSize(s)
	if ow > 0 && oh > 0 && ow*9 == oh*16 {
		return ow, oh
	}
	return 1920, 1080
}

// compSegment é um trecho já normalizado no grafo (clip ou cartão).
type compSegment struct {
	duration float64
	vLabel   string
	aLabel   string
}

// compilationPlan reúne o que o construtor de args precisa.
type compilationPlan struct {
	Clips      []string
	Durations  []float64
	HasAudio   []bool
	MusicPath  string
	FontPath   string
	TitleFile  string // "" = sem texto/cartões
	TotalSec   float64
	OutputPath string
	// Fragmovie (v0.26.0): trims por clip, deslocamento da
	// música, âncoras p/ flash e sequência PNG da intro.
	Sync         []clipSync // nil = sem trims (comportamento atual)
	MusicStart   float64
	Anchors      []float64
	IntroPattern string // "" = sem intro sobreposta
}

// compilationTotal: soma dos trechos menos o que as transições
// sobrepõem (xfade/acrossfade consomem TransitionSec por junção).
func compilationTotal(durations []float64, req CompilationRequest, cardSec float64) float64 {
	total := 0.0
	n := len(durations)
	for _, d := range durations {
		total += d
	}
	if req.Intro {
		total += cardSec
		n++
	}
	if req.Outro {
		total += cardSec
		n++
	}
	if req.Transition != "corte" && n > 1 {
		total -= req.TransitionSec * float64(n-1)
	}
	if total < 0 {
		total = 0
	}
	return total
}

// compilationFilterComplex monta o grafo: cada clip normalizado
// (scale+crop 16:9, fps, SAR 1; áudio 48kHz estéreo, silêncio se o
// clip não tiver áudio), junções por concat (corte seco) ou
// xfade/acrossfade (fade/hblur), texto estilizado pontual, música
// contínua com ducking e loudnorm final.
func compilationFilterComplex(req CompilationRequest, s Settings, plan compilationPlan) string {
	outW, outH := compilationSize(s)
	fps := s.FPS
	if fps <= 0 {
		fps = 60
	}
	cardSec := s.EditCardSec
	if cardSec <= 0 {
		cardSec = 1.2
	}
	audioFmt := "aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo"
	var g []string
	var segs []compSegment

	card := func(label string) compSegment {
		titleSize := outW * 56 / 1000
		if titleSize < 36 {
			titleSize = 36
		}
		if titleSize > 96 {
			titleSize = 96
		}
		g = append(g, fmt.Sprintf(
			"color=c=0x0a0a0b:s=%dx%d:r=%d:d=%s,drawbox=x=0:y=h*0.62:w=iw:h=6:color=0xff7a1a:t=fill,%s,format=yuv420p[v%s]",
			outW, outH, fps, fnum(cardSec),
			drawTextFilter(plan.FontPath, plan.TitleFile, titleSize, "(w-text_w)/2", "(h-text_h)/2", ""),
			label))
		g = append(g, fmt.Sprintf(
			"anullsrc=channel_layout=stereo:sample_rate=48000,atrim=0:%s,asetpts=PTS-STARTPTS,%s[a%s]",
			fnum(cardSec), audioFmt, label))
		return compSegment{duration: cardSec, vLabel: "[v" + label + "]", aLabel: "[a" + label + "]"}
	}

	if req.Intro && plan.TitleFile != "" && plan.IntroPattern == "" {
		segs = append(segs, card("intro"))
	}
	for i := range plan.Clips {
		segDur := plan.Durations[i]
		vTrim, aTrim := "", ""
		if i < len(plan.Sync) {
			cs := plan.Sync[i]
			segDur = cs.Duration
			if cs.TrimStart > 0.001 || cs.TrimEnd < plan.Durations[i]-0.001 {
				vTrim = fmt.Sprintf("trim=start=%s:end=%s,setpts=PTS-STARTPTS,",
					fnum(cs.TrimStart), fnum(cs.TrimEnd))
				aTrim = fmt.Sprintf("atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,",
					fnum(cs.TrimStart), fnum(cs.TrimEnd))
			}
		}
		g = append(g, fmt.Sprintf(
			"[%d:v]%sscale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=%d,format=yuv420p[v%d]",
			i, vTrim, outW, outH, outW, outH, fps, i))
		if plan.HasAudio[i] {
			g = append(g, fmt.Sprintf("[%d:a]%s%s[a%d]", i, aTrim, audioFmt, i))
		} else {
			g = append(g, fmt.Sprintf(
				"anullsrc=channel_layout=stereo:sample_rate=48000,atrim=0:%s,asetpts=PTS-STARTPTS,%s[a%d]",
				fnum(segDur), audioFmt, i))
		}
		segs = append(segs, compSegment{
			duration: segDur,
			vLabel:   fmt.Sprintf("[v%d]", i),
			aLabel:   fmt.Sprintf("[a%d]", i),
		})
	}
	if req.Outro && plan.TitleFile != "" && plan.IntroPattern == "" {
		segs = append(segs, card("outro"))
	}

	// Junções.
	vCur, aCur := segs[0].vLabel, segs[0].aLabel
	elapsed := segs[0].duration
	if req.Transition == "corte" || len(segs) == 1 {
		if len(segs) > 1 {
			var parts []string
			for _, sg := range segs {
				parts = append(parts, sg.vLabel+sg.aLabel)
			}
			g = append(g, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[vjoin][ajoin]",
				strings.Join(parts, ""), len(segs)))
			vCur, aCur = "[vjoin]", "[ajoin]"
		}
	} else {
		trans := "fade"
		if req.Transition == "blur" {
			trans = "hblur"
		}
		for i := 1; i < len(segs); i++ {
			offset := elapsed - req.TransitionSec
			if offset < 0 {
				offset = 0
			}
			vNext := fmt.Sprintf("[vx%d]", i)
			aNext := fmt.Sprintf("[ax%d]", i)
			if i == len(segs)-1 {
				vNext, aNext = "[vjoin]", "[ajoin]"
			}
			g = append(g, fmt.Sprintf("%s%sxfade=transition=%s:duration=%s:offset=%s%s",
				vCur, segs[i].vLabel, trans, fnum(req.TransitionSec), fnum(offset), vNext))
			g = append(g, fmt.Sprintf("%s%sacrossfade=d=%s%s",
				aCur, segs[i].aLabel, fnum(req.TransitionSec), aNext))
			elapsed += segs[i].duration - req.TransitionSec
			vCur, aCur = vNext, aNext
		}
	}
	if len(segs) == 1 {
		// Renomeia para os rótulos finais do restante do grafo.
		g = append(g, vCur+"null[vjoin]")
		g = append(g, aCur+"anull[ajoin]")
		vCur, aCur = "[vjoin]", "[ajoin]"
	}

	// Intro sobreposta (preset limpo/fragmovie): sequência PNG
	// com alpha sobre os primeiros segundos, depois flash curto
	// nas kills âncora sincronizadas. Substitui o texto/cartões.
	vFinal := "[v]"
	if plan.IntroPattern != "" || len(plan.Anchors) > 0 {
		cur := "[vjoin]"
		if plan.IntroPattern != "" {
			introIdx := len(plan.Clips)
			if plan.MusicPath != "" {
				introIdx++
			}
			g = append(g, fmt.Sprintf(
				"%s[%d:v]overlay=x=0:y=0:format=auto:eof_action=pass:enable='between(t,0,%s)'[vintro]",
				cur, introIdx, fnum(introDurSec)))
			cur = "[vintro]"
		}
		if len(plan.Anchors) > 0 {
			// Flash de ~70 ms na kill: brilho sobe e volta, vende
			// a batida sem distorcer o gameplay.
			var conds []string
			for _, at := range plan.Anchors {
				conds = append(conds, fmt.Sprintf("between(t,%s,%s)", fnum(at), fnum(at+0.07)))
			}
			g = append(g, fmt.Sprintf(
				"%seq=brightness='if(%s,0.10,0)':eval=frame%s",
				cur, strings.Join(conds, "+"), vFinal))
		} else {
			g = append(g, cur+"null"+vFinal)
		}
	} else if plan.TitleFile != "" && req.TextPosition != "nenhum" {
		start := 0.5
		if req.TextPosition == "meio" {
			start = plan.TotalSec / 2
		}
		size := outW * 44 / 1000
		if size < 32 {
			size = 32
		}
		if size > 84 {
			size = 84
		}
		enable := fmt.Sprintf("between(t,%s,%s)", fnum(start), fnum(start+3))
		g = append(g, "[vjoin]"+drawTextFilter(plan.FontPath, plan.TitleFile, size,
			"(w-text_w)/2", "h*0.82", enable)+vFinal)
	} else {
		g = append(g, "[vjoin]null"+vFinal)
	}

	// Música contínua + loudnorm.
	if plan.MusicPath == "" {
		g = append(g, "[ajoin]loudnorm=I=-14:TP=-1.5:LRA=11,aresample=48000[a]")
	} else {
		musicIdx := len(plan.Clips)
		vol := float64(req.MusicVolume) / 100
		fadeOut := plan.TotalSec - 1.5
		if fadeOut < 0 {
			fadeOut = 0
		}
		g = append(g, fmt.Sprintf(
			"[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,%s,volume=%s,afade=t=in:st=0:d=0.8,afade=t=out:st=%s:d=1.5[cmus]",
			musicIdx, fnum(plan.MusicStart), fnum(plan.MusicStart+plan.TotalSec), audioFmt, fnum(vol), fnum(fadeOut)))
		if req.MusicDucking {
			g = append(g, "[ajoin]asplit=2[cgame][cside]")
			g = append(g, "[cmus][cside]sidechaincompress=threshold=0.03:ratio=8:attack=20:release=300[cduck]")
			g = append(g, "[cgame][cduck]amix=inputs=2:duration=first:dropout_transition=0:normalize=0,loudnorm=I=-14:TP=-1.5:LRA=11,aresample=48000[a]")
		} else {
			g = append(g, "[ajoin][cmus]amix=inputs=2:duration=first:dropout_transition=0:normalize=0,loudnorm=I=-14:TP=-1.5:LRA=11,aresample=48000[a]")
		}
	}
	return strings.Join(g, ";")
}

// compilationArgs é o comando FFmpeg completo da montagem.
func compilationArgs(req CompilationRequest, s Settings, plan compilationPlan, output string) []string {
	args := []string{"-y"}
	for _, c := range plan.Clips {
		args = append(args, "-i", c)
	}
	if plan.MusicPath != "" {
		args = append(args, "-stream_loop", "-1", "-i", plan.MusicPath)
	}
	if plan.IntroPattern != "" {
		args = append(args, "-framerate", fmt.Sprint(introFPS), "-i", plan.IntroPattern)
	}
	args = append(args, "-filter_complex", compilationFilterComplex(req, s, plan),
		"-map", "[v]", "-map", "[a]")
	args = append(args, strings.Fields(encoderCodecArgs(s))...)
	fps := s.FPS
	if fps <= 0 {
		fps = 60
	}
	args = append(args, "-r", strconv.Itoa(fps),
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
		"-movflags", "+faststart", "-progress", "pipe:2", "-nostats", output)
	return args
}

// StartCompilation valida o pedido e enfileira a montagem como job
// (aparece na Fila, cancelável). Devolve o job criado.
func (a *App) StartCompilation(req CompilationRequest) (Job, error) {
	s := normalizeSettings(a.store.settings)
	req = normalizeCompilation(req, s)
	if len(req.Clips) == 0 {
		return Job{}, fmt.Errorf("selecione pelo menos um clip para a compilação")
	}
	if len(req.Clips) > 100 {
		return Job{}, fmt.Errorf("máximo de 100 clips por compilação")
	}
	for _, c := range req.Clips {
		if !fileExists(c) {
			return Job{}, fmt.Errorf("clip não encontrado: %s", c)
		}
	}
	if req.MusicPath != "" && !fileExists(req.MusicPath) {
		return Job{}, fmt.Errorf("música não encontrada: %s", req.MusicPath)
	}
	title := req.Title
	if title == "" {
		title = "compilacao"
	}
	job := &Job{
		ID:        fmt.Sprintf("job-%d-compilacao", time.Now().UnixNano()),
		Title:     fmt.Sprintf("Compilação 16:9 · %s · %d clips", title, len(req.Clips)),
		Status:    "queued",
		CreatedAt: time.Now().Format(time.RFC3339),
		Logs:      []string{},
		BatchID:   fmt.Sprintf("compilacao-%d", time.Now().UnixNano()),
		Index:     1, Total: 1,
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.jobs = append([]*Job{job}, a.jobs...)
	a.cancel[job.ID] = cancel
	a.mu.Unlock()
	a.emit("job:changed", *job)
	go a.runCompilation(ctx, cancel, job, req, s)
	return *job, nil
}

func (a *App) runCompilation(ctx context.Context, cancel context.CancelFunc, job *Job, req CompilationRequest, s Settings) {
	defer cancel()
	fail := func(err error) {
		if ctx.Err() != nil {
			job.Error = "Cancelado pelo usuário."
			a.setJobStatus(job, "cancelled", job.Progress)
		} else {
			job.Error = err.Error() + " Os clips originais não foram tocados."
			a.jobLog(job, "Erro: "+job.Error)
			a.setJobStatus(job, "error", job.Progress)
		}
		a.writeJobLog(job)
	}
	a.setJobStatus(job, "preparing", 3)

	plan := compilationPlan{Clips: req.Clips, MusicPath: req.MusicPath}
	for _, c := range req.Clips {
		info, err := probeMedia(ctx, c)
		if err != nil || !info.hasVideo || info.duration <= 0 {
			fail(fmt.Errorf("não consegui ler o clip %s (ffprobe)", filepath.Base(c)))
			return
		}
		plan.Durations = append(plan.Durations, info.duration)
		plan.HasAudio = append(plan.HasAudio, info.hasAudio)
	}
	plan.TotalSec = compilationTotal(plan.Durations, req, s.EditCardSec)

	// Preset de edição (v0.26.0): intro sobreposta e, no
	// fragmovie, sincronização kill/corte com a batida.
	presetOn := req.Preset == "limpo" || req.Preset == "fragmovie"
	if presetOn {
		anchors := make([]float64, len(req.Clips))
		weights := make([]float64, len(req.Clips))
		for i, c := range req.Clips {
			anchors[i] = -1
			if meta, ok := readClipMeta(c); ok {
				if off, w, has := anchorKill(meta); has {
					anchors[i], weights[i] = off, w
				}
			} else if req.Preset == "fragmovie" {
				// Clip antigo sem metadado: âncora aproximada pelo
				// pico de áudio (tiro mais alto).
				if off, has := clipAudioPeak(ctx, c); has {
					anchors[i], weights[i] = off, 1
					a.jobLog(job, fmt.Sprintf("Clip %d sem metadado de kills: âncora aproximada pelo pico de áudio em %.1fs (renderize de novo para sincronia exata).", i+1, off))
				}
			}
		}
		var info BeatInfo
		if req.Preset == "fragmovie" && req.MusicPath != "" {
			detected, err := analyzeMusicFile(ctx, req.MusicPath)
			if err != nil {
				a.jobLog(job, "Detecção de batida falhou ("+err.Error()+"); compilando com intro e cortes, sem sincronização.")
			} else {
				info = detected
			}
			if req.BeatBPM > 0 {
				// BPM manual do usuário manda; mantém o drop
				// detectado se houver.
				drop := info.DropAt
				info = manualBeats(req.BeatBPM, float64(req.BeatOffsetMs)/1000, info.Duration)
				info.DropAt = drop
				a.jobLog(job, fmt.Sprintf("Batida manual: %.0f BPM, offset %d ms.", req.BeatBPM, req.BeatOffsetMs))
			} else if info.BPM > 0 {
				if req.BeatOffsetMs != 0 {
					shift := float64(req.BeatOffsetMs) / 1000
					for i := range info.Beats {
						info.Beats[i] += shift
					}
					if info.DropAt >= 0 {
						info.DropAt += shift
					}
				}
				dropLabel := "sem drop claro"
				if info.DropAt >= 0 {
					dropLabel = "drop em " + fmtClock(info.DropAt)
				}
				a.jobLog(job, fmt.Sprintf("Batida detectada: %.0f BPM, %d batidas, %s (confiança %.0f%%).",
					info.BPM, len(info.Beats), dropLabel, info.Confidence*100))
			} else {
				a.jobLog(job, "Nenhuma batida confiável na música; compilando com intro e cortes, sem sincronização de kill. Ajuste BPM/offset manualmente se souber o tempo.")
			}
		}
		transSec := 0.0
		if req.Transition != "corte" {
			transSec = req.TransitionSec
		}
		frag := planFragmovie(plan.Durations, anchors, weights, info, transSec)
		plan.Sync = frag.Clips
		plan.MusicStart = frag.MusicStart
		plan.TotalSec = frag.TotalSec
		if req.Preset == "fragmovie" {
			plan.Anchors = frag.Anchors
			aligned := 0
			for _, cs := range frag.Clips {
				if cs.Aligned {
					aligned++
				}
			}
			a.jobLog(job, fmt.Sprintf("Fragmovie: %d/%d kills âncora alinhadas à batida, música começa em %s, flash nas kills.",
				aligned, len(req.Clips), fmtClock(frag.MusicStart)))
		}
		// Intro sobreposta desenhada em Go (PNGs com alpha).
		title := req.Title
		if title == "" {
			title = "FRAGMOVIE"
		}
		outW, outH := compilationSize(s)
		introDir := filepath.Join(dataDir(), "jobs", job.ID, "intro")
		pattern, err := generateIntroFrames(introSpec{
			Title:    title,
			Subtitle: fmt.Sprintf("Fragmovie • %d clips", len(req.Clips)),
			Width:    outW, Height: outH,
		}, introDir)
		if err != nil {
			a.jobLog(job, "Intro sobreposta falhou ("+err.Error()+"); compilando sem intro.")
		} else {
			plan.IntroPattern = pattern
			a.jobLog(job, "Intro sobreposta gerada (logo, título animado com blur de entrada) sobre os primeiros segundos.")
		}
		req.Intro, req.Outro = false, false
	}

	needText := !presetOn && req.Title != "" && (req.TextPosition != "nenhum" || req.Intro || req.Outro)
	if needText {
		plan.FontPath = findEditFont()
		if plan.FontPath == "" {
			fail(fmt.Errorf("nenhuma fonte do sistema encontrada para o texto (procuradas Arial/Segoe UI em C:\\Windows\\Fonts)"))
			return
		}
		dir := filepath.Join(dataDir(), "jobs", job.ID, "compilacao")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fail(err)
			return
		}
		plan.TitleFile = filepath.Join(dir, "title.txt")
		if err := os.WriteFile(plan.TitleFile, []byte(req.Title), 0o644); err != nil {
			fail(err)
			return
		}
	} else if !presetOn {
		req.Intro, req.Outro = false, false
		plan.TotalSec = compilationTotal(plan.Durations, req, s.EditCardSec)
	}

	if err := os.MkdirAll(s.OutputDir, 0o755); err != nil {
		fail(err)
		return
	}
	name := "compilacao-" + sanitizeFilename(req.Title)
	if req.Title == "" {
		name = "compilacao"
	}
	out := filepath.Join(s.OutputDir, fmt.Sprintf("%s-%s.mp4", name, time.Now().Format("2006-01-02_1504")))
	tmp := out + ".tmp.mp4"
	plan.OutputPath = out

	transLabel := map[string]string{"corte": "cortes secos", "fade": "transição fade", "blur": "transição blur"}[req.Transition]
	a.jobLog(job, fmt.Sprintf("Compilação 16:9: %d clips, ~%.0fs, %s", len(req.Clips), plan.TotalSec, transLabel))
	for i, c := range req.Clips {
		a.jobLog(job, fmt.Sprintf("  %d. %s (%.1fs)", i+1, filepath.Base(c), plan.Durations[i]))
	}
	if req.MusicPath != "" {
		duck := "volume fixo"
		if req.MusicDucking {
			duck = "ducking sob o jogo"
		}
		a.jobLog(job, fmt.Sprintf("Música contínua: %s a %d%% (%s), fade in/out, loudnorm -14 LUFS",
			filepath.Base(req.MusicPath), req.MusicVolume, duck))
	}

	attempts := []Settings{s}
	if s.Encoder != "x264" {
		sx := s
		sx.Encoder = "x264"
		attempts = append(attempts, sx)
	}
	var lastErr error
	for _, att := range attempts {
		a.setJobStatus(job, "encoding", 5)
		if err := a.runFFmpegProgress(ctx, job, "Compilação ("+att.Encoder+")",
			compilationArgs(req, att, plan, tmp), plan.TotalSec); err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		if err := a.validateOutput(ctx, job, tmp, plan.TotalSec); err != nil {
			lastErr = err
			continue
		}
		if err := os.Rename(tmp, out); err != nil {
			lastErr = err
			continue
		}
		job.Output = out
		a.jobLog(job, "Compilação pronta (16:9, pronta para o YouTube): "+out)
		a.setJobStatus(job, "done", 100)
		a.writeJobLog(job)
		return
	}
	_ = os.Remove(tmp)
	fail(lastErr)
}

// runFFmpegProgress roda o FFmpeg lendo o -progress pipe:2 para
// atualizar a % do job pela duração esperada.
func (a *App) runFFmpegProgress(ctx context.Context, job *Job, what string, args []string, totalSec float64) error {
	a.jobLog(job, what+": ffmpeg "+strings.Join(args, " "))
	cmd := exec.CommandContext(ctx, ffmpegExe(), args...)
	hideWindow(cmd)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var tail []string
	sc := bufio.NewScanner(stderr)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "out_time_ms=") && totalSec > 0 {
			if ms, err := strconv.ParseFloat(strings.TrimPrefix(line, "out_time_ms="), 64); err == nil {
				pct := int(ms / 1e6 / totalSec * 100)
				if pct < 5 {
					pct = 5
				}
				if pct > 98 {
					pct = 98
				}
				if pct != job.Progress {
					a.setJobStatus(job, "encoding", pct)
				}
			}
			continue
		}
		if strings.Contains(line, "=") && !strings.Contains(line, " ") {
			continue // demais linhas do -progress
		}
		tail = append(tail, line)
		if len(tail) > 20 {
			tail = tail[len(tail)-20:]
		}
	}
	if err := cmd.Wait(); err != nil {
		a.jobLog(job, "FFmpeg: "+strings.Join(tail, "\n"))
		return fmt.Errorf("%s falhou: %w", what, err)
	}
	return nil
}
