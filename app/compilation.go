package main

// Compilação 16:9 estilo fragmovie (v0.20.0): o usuário escolhe
// clips já renderizados de DIFERENTES partidas/demos (pasta de saída
// ou arquivos avulsos), ordena, e o app monta UM vídeo longo 16:9
// com o FFmpeg do setup — normalização de resolução/fps, cortes
// secos ou transições curtas (fade/hblur via xfade + acrossfade),
// música contínua do usuário com ducking sob o áudio do jogo e
// fade in/out, intro desenhada sobreposta (preset limpo/
// fragmovie; texto/cartões básicos removidos na v0.27.0) e
// loudness consistente (loudnorm -14 LUFS, alvo
// do YouTube). Referência de formato: fragmovies POV tipo
// "XANTARES - VIRTUAL INSANITY" — entra direto no gameplay, música
// contínua sobre os clips, cortes entre jogadas/mapas.
//
// A compilação é um arquivo NOVO na pasta de saída; os clips
// originais nunca são tocados, e falha vira erro no job sem apagar
// nada. O vertical 9:16 por clip foi removido na v0.27.0.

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
	Transition    string   `json:"transition"` // corte|fade|blur|whip|zoom
	TransitionSec float64  `json:"transitionSec"`
	MusicPath     string   `json:"musicPath"` // "" = sem música
	MusicVolume   int      `json:"musicVolume"`
	MusicDucking  bool     `json:"musicDucking"`
	TextPosition  string   `json:"textPosition"` // legado, ignorado (v0.27.0)
	Intro         bool     `json:"intro"`        // legado, ignorado
	Outro         bool     `json:"outro"`        // legado, ignorado
	// Preset de edição (v0.26.0): "desligado" = só juntar os
	// clips; "limpo" = intro sobreposta + cortes; "fragmovie"
	// (padrão) = intro + kill/corte sincronizados com a batida +
	// flash na kill. A única intro é a desenhada sobreposta.
	Preset       string  `json:"preset"`
	BeatBPM      float64 `json:"beatBpm"`      // 0 = detectar; >0 = manual
	BeatOffsetMs int     `json:"beatOffsetMs"` // ajuste fino da grade
	// Etapa 2 (v0.29.0): estilo da intro desenhada, speed ramp
	// pré-kill (só fragmovie) e cartão mapa/round por clip
	// (limpo/fragmovie). Tri-estado em texto: "" = ligado (padrão
	// novo), "desligado" explícito é respeitado.
	IntroStyle string `json:"introStyle"` // classica|minimalista|impacto|neon|cinematografico|tipografia
	SpeedRamp  string `json:"speedRamp"`  // legado: removido na v0.33.0, sempre desligado
	ClipCards  string `json:"clipCards"`  // ligado|desligado
	// Ordem pela música (v0.33.0): "minha" (padrão) ou "musica"
	// (reorganiza pela energia/drop; mesma função da prévia).
	OrderMode string `json:"orderMode"`
	// Flash na kill (v0.33.0): "desligado"|"suave"|"padrao"|"forte".
	KillFlash string `json:"killFlash"`
}

func normalizeCompilation(req CompilationRequest, s Settings) CompilationRequest {
	switch req.Transition {
	case "corte", "fade", "blur", "whip", "zoom":
	default:
		req.Transition = "fade"
	}
	req.IntroStyle = normalizeIntroStyle(req.IntroStyle)
	// Speed ramp removido na v0.33.0 (testado e rejeitado):
	// qualquer pedido antigo é neutralizado.
	req.SpeedRamp = "desligado"
	switch req.OrderMode {
	case "minha", "musica":
	default:
		req.OrderMode = "minha"
	}
	switch req.KillFlash {
	case "desligado", "suave", "padrao", "forte":
	default:
		req.KillFlash = "padrao"
	}
	switch req.ClipCards {
	case "ligado", "desligado":
	default:
		req.ClipCards = "ligado"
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
	// Texto/cartões básicos removidos na v0.27.0: pedidos antigos
	// (settings/cliente velho) são neutralizados aqui — nunca
	// desenhar drawtext básico nem cartão, em nenhum preset.
	req.TextPosition = "nenhum"
	req.Intro = false
	req.Outro = false
	switch req.Preset {
	case "desligado", "limpo", "fragmovie":
	default:
		// "" (padrão antigo) e valores inválidos viram fragmovie:
		// era o caminho que saía sem intro desenhada e com o
		// texto básico duplicado que o usuário rejeitou.
		req.Preset = "fragmovie"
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
// 1920x1080 compila em 1080p); senão 1920x1080. Para o
// YouTube o preset recomendado é saída 2560x1440: upload
// 1440p costuma ganhar VP9 com bitrate bem maior que o avc1
// de 1080p, então a qualidade percebida sobe mesmo com fonte
// 1280x960 (upscale não inventa detalhe; quem melhora é o
// re-encode do YouTube).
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
	TotalSec   float64
	OutputPath string
	// Fragmovie (v0.26.0): trims por clip, deslocamento da
	// música, âncoras p/ flash e sequência PNG da intro.
	Sync         []clipSync // nil = sem trims (comportamento atual)
	MusicStart   float64
	Anchors      []float64
	IntroPattern string // "" = sem intro sobreposta
	IntroStyle   string // estilo da intro (camada FFmpeg dos novos)
	// Cartões por clip (v0.29.0), paralelos a Clips: padrão PNG
	// ("" = clip sem cartão) e o instante no vídeo final em que o
	// cartão entra (início do clip; no primeiro clip, depois da
	// intro quando ela está ligada).
	CardPatterns []string
	CardStarts   []float64
}

// effectiveTransitionSec é a sobreposição real de cada junção.
// Whip é um chicote: acima de ~0,35 s ele vira um slide comum,
// então a duração é limitada (o corte continua caindo na batida —
// o plano de sincronia usa este mesmo valor). As demais usam o
// TransitionSec como sempre.
func effectiveTransitionSec(req CompilationRequest) float64 {
	if req.Transition == "corte" {
		return 0
	}
	if req.Transition == "whip" && req.TransitionSec > 0.35 {
		return 0.35
	}
	return req.TransitionSec
}

// compilationTotal: soma dos trechos menos o que as transições
// sobrepõem (xfade/acrossfade consomem a duração efetiva por
// junção). Cartões de intro/outro não existem mais (v0.27.0).
func compilationTotal(durations []float64, req CompilationRequest, cardSec float64) float64 {
	total := 0.0
	for _, d := range durations {
		total += d
	}
	if len(durations) > 1 {
		total -= effectiveTransitionSec(req) * float64(len(durations)-1)
	}
	if total < 0 {
		total = 0
	}
	return total
}

// Índices das entradas do FFmpeg, na ordem de compilationArgs:
// clips, música (se houver), intro (se houver), cartões por clip.
func (plan compilationPlan) musicIndex() int { return len(plan.Clips) }

func (plan compilationPlan) introIndex() int {
	idx := len(plan.Clips)
	if plan.MusicPath != "" {
		idx++
	}
	return idx
}

func (plan compilationPlan) cardIndex(clip int) int {
	idx := plan.introIndex()
	if plan.IntroPattern != "" {
		idx++
	}
	for i := 0; i < clip && i < len(plan.CardPatterns); i++ {
		if plan.CardPatterns[i] != "" {
			idx++
		}
	}
	return idx
}

// rampPieces devolve os três trechos fonte do speed ramp de um
// clip planejado, ou ok=false se o clip não tem ramp válido.
func rampPieces(cs clipSync) (pre, mid, post [2]float64, ok bool) {
	if cs.RampSpeed <= 0 || cs.RampSpeed >= 1 {
		return pre, mid, post, false
	}
	pre = [2]float64{cs.TrimStart, cs.RampStart}
	mid = [2]float64{cs.RampStart, cs.RampEnd}
	post = [2]float64{cs.RampEnd, cs.TrimEnd}
	if pre[1]-pre[0] < 0.05 || mid[1]-mid[0] < 0.05 || post[1]-post[0] < 0.05 {
		return pre, mid, post, false
	}
	return pre, mid, post, true
}

// introFxFilter é o tratamento do gameplay sob os estilos novos
// de intro (v0.42.0); "" = sem camada (estilos clássicos).
func introFxFilter(style string, outH int) string {
	switch normalizeIntroStyle(style) {
	case "neon":
		sigma := outH * 18 / 1080
		if sigma < 8 {
			sigma = 8
		}
		return fmt.Sprintf("gblur=sigma=%d:steps=2,eq=brightness=-0.10:saturation=0.72", sigma)
	case "cinematografico":
		return "noise=alls=13:allf=t+u,eq=contrast=1.05:saturation=0.85:brightness=-0.03"
	case "tipografia":
		// Duotone: luminância mapeada para rampa esmeralda
		// (R≈0,08·luma, G≈0,75·luma, B≈0,48·luma).
		return "colorchannelmixer=rr=0.024:rg=0.047:rb=0.009:gr=0.225:gg=0.443:gb=0.083:br=0.144:bg=0.283:bb=0.053,eq=contrast=1.08:brightness=0.02"
	default:
		return ""
	}
}

// compilationFilterComplex monta o grafo: cada clip normalizado
// (scale+crop 16:9, fps, SAR 1; áudio 48kHz estéreo, silêncio se o
// clip não tiver áudio; speed ramp pré-kill quando planejado),
// junções por concat (corte seco) ou xfade/acrossfade (fade/blur/
// whip/zoom), blur de movimento nas junções whip, intro desenhada
// sobreposta, flash nas kills, cartões mapa/round por clip,
// música contínua com ducking e loudnorm final.
func compilationFilterComplex(req CompilationRequest, s Settings, plan compilationPlan) string {
	outW, outH := compilationSize(s)
	fps := s.FPS
	if fps <= 0 {
		fps = 60
	}
	transSec := effectiveTransitionSec(req)
	audioFmt := "aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo"
	var g []string
	var segs []compSegment

	for i := range plan.Clips {
		segDur := plan.Durations[i]
		var cs clipSync
		hasSync := i < len(plan.Sync)
		if hasSync {
			cs = plan.Sync[i]
			segDur = cs.Duration
		}
		pre, mid, post, hasRamp := rampPieces(cs)
		if hasSync && hasRamp {
			// Speed ramp: três trechos concatenados — 1x, janela
			// pré-kill a RampSpeed, 1x a partir do tiro. Vídeo com
			// setpts (frames duplicados pelo fps depois; a 0,6x o
			// passo é leve) e áudio do jogo com atempo (pitch
			// preservado, sem voz de robô). A música é outra
			// trilha e não desacelera: a batida fica no lugar.
			g = append(g, fmt.Sprintf("[%d:v]split=3[vr%da][vr%db][vr%dc]", i, i, i, i))
			g = append(g, fmt.Sprintf(
				"[vr%da]trim=start=%s:end=%s,setpts=PTS-STARTPTS[vr%d1]",
				i, fnum(pre[0]), fnum(pre[1]), i))
			g = append(g, fmt.Sprintf(
				"[vr%db]trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s[vr%d2]",
				i, fnum(mid[0]), fnum(mid[1]), fnum(cs.RampSpeed), i))
			g = append(g, fmt.Sprintf(
				"[vr%dc]trim=start=%s:end=%s,setpts=PTS-STARTPTS[vr%d3]",
				i, fnum(post[0]), fnum(post[1]), i))
			g = append(g, fmt.Sprintf(
				"[vr%d1][vr%d2][vr%d3]concat=n=3:v=1:a=0,scale=%d:%d:force_original_aspect_ratio=increase:flags=lanczos,crop=%d:%d,setsar=1,fps=%d,format=yuv420p,setparams=range=tv:color_primaries=bt709:color_trc=bt709:colorspace=bt709[v%d]",
				i, i, i, outW, outH, outW, outH, fps, i))
		} else {
			vTrim := ""
			if hasSync && (cs.TrimStart > 0.001 || cs.TrimEnd < plan.Durations[i]-0.001) {
				vTrim = fmt.Sprintf("trim=start=%s:end=%s,setpts=PTS-STARTPTS,",
					fnum(cs.TrimStart), fnum(cs.TrimEnd))
			}
			g = append(g, fmt.Sprintf(
				"[%d:v]%sscale=%d:%d:force_original_aspect_ratio=increase:flags=lanczos,crop=%d:%d,setsar=1,fps=%d,format=yuv420p,setparams=range=tv:color_primaries=bt709:color_trc=bt709:colorspace=bt709[v%d]",
				i, vTrim, outW, outH, outW, outH, fps, i))
		}
		switch {
		case plan.HasAudio[i] && hasSync && hasRamp:
			g = append(g, fmt.Sprintf("[%d:a]asplit=3[ar%da][ar%db][ar%dc]", i, i, i, i))
			g = append(g, fmt.Sprintf(
				"[ar%da]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS[ar%d1]",
				i, fnum(pre[0]), fnum(pre[1]), i))
			g = append(g, fmt.Sprintf(
				"[ar%db]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,atempo=%s[ar%d2]",
				i, fnum(mid[0]), fnum(mid[1]), fnum(cs.RampSpeed), i))
			g = append(g, fmt.Sprintf(
				"[ar%dc]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS[ar%d3]",
				i, fnum(post[0]), fnum(post[1]), i))
			g = append(g, fmt.Sprintf(
				"[ar%d1][ar%d2][ar%d3]concat=n=3:v=0:a=1,%s[a%d]", i, i, i, audioFmt, i))
		case plan.HasAudio[i]:
			aTrim := ""
			if hasSync && (cs.TrimStart > 0.001 || cs.TrimEnd < plan.Durations[i]-0.001) {
				aTrim = fmt.Sprintf("atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,",
					fnum(cs.TrimStart), fnum(cs.TrimEnd))
			}
			g = append(g, fmt.Sprintf("[%d:a]%s%s[a%d]", i, aTrim, audioFmt, i))
		default:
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

	// Junções.
	vCur, aCur := segs[0].vLabel, segs[0].aLabel
	elapsed := segs[0].duration
	var whipWindows [][2]float64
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
		for i := 1; i < len(segs); i++ {
			// Nome da transição xfade por junção. Whip alterna a
			// direção do chicote (esquerda/direita) para não virar
			// padrão mecânico; o blur de movimento entra depois,
			// só durante as janelas de junção.
			trans := "fade"
			switch req.Transition {
			case "blur":
				trans = "hblur"
			case "zoom":
				trans = "zoomin"
			case "whip":
				if i%2 == 1 {
					trans = "smoothleft"
				} else {
					trans = "smoothright"
				}
			}
			offset := elapsed - transSec
			if offset < 0 {
				offset = 0
			}
			if req.Transition == "whip" {
				whipWindows = append(whipWindows, [2]float64{offset, offset + transSec})
			}
			vNext := fmt.Sprintf("[vx%d]", i)
			aNext := fmt.Sprintf("[ax%d]", i)
			if i == len(segs)-1 {
				vNext, aNext = "[vjoin]", "[ajoin]"
			}
			g = append(g, fmt.Sprintf("%s%sxfade=transition=%s:duration=%s:offset=%s%s",
				vCur, segs[i].vLabel, trans, fnum(transSec), fnum(offset), vNext))
			g = append(g, fmt.Sprintf("%s%sacrossfade=d=%s%s",
				aCur, segs[i].aLabel, fnum(transSec), aNext))
			elapsed += segs[i].duration - transSec
			vCur, aCur = vNext, aNext
		}
	}
	if len(segs) == 1 {
		// Renomeia para os rótulos finais do restante do grafo.
		g = append(g, vCur+"null[vjoin]")
		g = append(g, aCur+"anull[ajoin]")
		vCur, aCur = "[vjoin]", "[ajoin]"
	}

	// Cadeia final de vídeo: blur do whip (só nas junções) ->
	// intro sobreposta -> flash nas kills -> cartões por clip.
	cur := "[vjoin]"
	if len(whipWindows) > 0 {
		var conds []string
		for _, w := range whipWindows {
			conds = append(conds, fmt.Sprintf("between(t,%s,%s)", fnum(w[0]), fnum(w[1])))
		}
		sigma := outH * 16 / 1080
		if sigma < 6 {
			sigma = 6
		}
		g = append(g, fmt.Sprintf("%sgblur=sigma=%d:steps=1:enable='%s'[vwhip]",
			cur, sigma, strings.Join(conds, "+")))
		cur = "[vwhip]"
	}
	if plan.IntroPattern != "" {
		// Estilos novos (v0.42.0) tratam o gameplay sob a intro:
		// neon desfoca/escurece, cinematográfico põe grão,
		// tipografia vira duotone esmeralda. É uma cópia dos
		// primeiros segundos com fade de alpha nas pontas sobre o
		// vídeo normal — entra e sai sem corte seco de cor/blur.
		if fx := introFxFilter(plan.IntroStyle, outH); fx != "" {
			g = append(g, cur+"split=2[vintmain][vintsrc]")
			g = append(g, fmt.Sprintf(
				"[vintsrc]trim=start=0:end=%s,setpts=PTS-STARTPTS,%s,format=yuva420p,fade=t=in:st=0:d=0.4:alpha=1,fade=t=out:st=%s:d=0.6:alpha=1[vintfx]",
				fnum(introDurSec), fx, fnum(introDurSec-0.6)))
			g = append(g, fmt.Sprintf(
				"[vintmain][vintfx]overlay=x=0:y=0:format=auto:eof_action=pass:enable='between(t,0,%s)'[vintbase]",
				fnum(introDurSec)))
			cur = "[vintbase]"
		}
		g = append(g, fmt.Sprintf(
			"%s[%d:v]overlay=x=0:y=0:format=auto:eof_action=pass:enable='between(t,0,%s)'[vintro]",
			cur, plan.introIndex(), fnum(introDurSec)))
		cur = "[vintro]"
	}
	if len(plan.Anchors) > 0 && req.KillFlash != "desligado" {
		// Flash na kill (v0.33.0): brilho com envelope triangular
		// de ~220 ms centrado um fio depois do tiro + saturação
		// acompanhando — perceptível e bonito, sem estourar o
		// gameplay como um corte de brilho seco faria.
		peak, ok := map[string]float64{"suave": 0.08, "padrao": 0.16, "forte": 0.28}[req.KillFlash]
		if !ok {
			peak = 0.16 // pedido sem normalizar: padrão perceptível
		}
		var terms []string
		for _, at := range plan.Anchors {
			terms = append(terms, fmt.Sprintf("max(0,1-abs(t-%s)/0.11)", fnum(at+0.03)))
		}
		env := strings.Join(terms, "+")
		g = append(g, fmt.Sprintf(
			"%seq=brightness='%s*(%s)':saturation='1+%s*(%s)':eval=frame[vflash]",
			cur, fnum(peak), env, fnum(peak*1.6), env))
		cur = "[vflash]"
	}
	for i, pattern := range plan.CardPatterns {
		if pattern == "" {
			continue
		}
		start := 0.0
		if i < len(plan.CardStarts) {
			start = plan.CardStarts[i]
		}
		// A sequência do cartão nasce em t=0; setpts desloca para
		// o início do clip no vídeo final.
		g = append(g, fmt.Sprintf("[%d:v]setpts=PTS+%s/TB[cardin%d]",
			plan.cardIndex(i), fnum(start), i))
		g = append(g, fmt.Sprintf(
			"%s[cardin%d]overlay=x=0:y=0:format=auto:eof_action=pass:enable='between(t,%s,%s)'[vcard%d]",
			cur, i, fnum(start), fnum(start+cardDurSec), i))
		cur = fmt.Sprintf("[vcard%d]", i)
	}
	// Saída sempre yuv420p BT.709: o xfade (transição blur)
	// promove o grafo para yuv444p e o encode saía em High 4:4:4
	// (compatibilidade pior no YouTube/player) sem ninguém pedir.
	g = append(g, cur+"format=yuv420p,"+colorParamsFilter+"[v]")

	// Música contínua + loudnorm.
	if plan.MusicPath == "" {
		g = append(g, "[ajoin]loudnorm=I=-14:TP=-1.5:LRA=11,aresample=48000[a]")
	} else {
		vol := float64(req.MusicVolume) / 100
		fadeOut := plan.TotalSec - 1.5
		if fadeOut < 0 {
			fadeOut = 0
		}
		g = append(g, fmt.Sprintf(
			"[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,%s,volume=%s,afade=t=in:st=0:d=0.8,afade=t=out:st=%s:d=1.5[cmus]",
			plan.musicIndex(), fnum(plan.MusicStart), fnum(plan.MusicStart+plan.TotalSec), audioFmt, fnum(vol), fnum(fadeOut)))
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
	for _, pattern := range plan.CardPatterns {
		if pattern != "" {
			args = append(args, "-framerate", fmt.Sprint(cardFPS), "-i", pattern)
		}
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

	// Ordem pela música (v0.33.0): reorganiza clips/durações/
	// áudios pela energia da faixa com a MESMA função da prévia,
	// antes de qualquer planejamento de sincronia. A ordem
	// manual do usuário não é tocada fora deste job.
	if req.OrderMode == "musica" && req.MusicPath != "" && len(req.Clips) >= 3 {
		if info, err := analyzeMusicFile(ctx, req.MusicPath); err == nil && len(info.Peaks) > 0 {
			weights := make([]float64, len(req.Clips))
			for i, c := range req.Clips {
				weights[i] = clipWeight(c)
			}
			perm, reasons, _ := orderByMusic(plan.Durations, weights, info)
			clips := make([]string, len(req.Clips))
			durs := make([]float64, len(req.Clips))
			auds := make([]bool, len(req.Clips))
			for slot, idx := range perm {
				clips[slot] = req.Clips[idx]
				durs[slot] = plan.Durations[idx]
				auds[slot] = plan.HasAudio[idx]
				a.jobLog(job, fmt.Sprintf("Ordem pela música: %d. %s (%s)", slot+1, filepath.Base(clips[slot]), reasons[slot]))
			}
			req.Clips, plan.Clips = clips, clips
			plan.Durations, plan.HasAudio = durs, auds
			plan.TotalSec = compilationTotal(plan.Durations, req, s.EditCardSec)
		} else {
			a.jobLog(job, "Ordem pela música: não consegui analisar a energia da faixa; mantendo a sua ordem.")
		}
	}

	// Preset de edição (v0.26.0): intro sobreposta e, no
	// fragmovie, sincronização kill/corte com a batida.
	presetOn := req.Preset == "limpo" || req.Preset == "fragmovie"
	if presetOn {
		anchors := make([]float64, len(req.Clips))
		weights := make([]float64, len(req.Clips))
		anchorExact := make([]bool, len(req.Clips))
		metas := make([]ClipMeta, len(req.Clips))
		hasMeta := make([]bool, len(req.Clips))
		for i, c := range req.Clips {
			anchors[i] = -1
			if meta, ok := readClipMeta(c); ok {
				metas[i], hasMeta[i] = meta, true
				if off, w, has := anchorKill(meta); has {
					anchors[i], weights[i] = off, w
					anchorExact[i] = true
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
		transSec := effectiveTransitionSec(req)
		frag := planFragmovie(plan.Durations, anchors, weights, info, fragOptions{
			TransitionSec: transSec,
			// Speed ramp removido na v0.33.0: sempre 1x.
			SpeedRamp:   false,
			AnchorExact: anchorExact,
		})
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
			a.jobLog(job, fmt.Sprintf("Fragmovie: %d/%d kills âncora alinhadas à batida, música começa em %s, flash nas kills (%s).",
				aligned, len(req.Clips), fmtClock(frag.MusicStart), req.KillFlash))
		}
		// Intro sobreposta desenhada em Go (PNGs com alpha).
		title := req.Title
		if title == "" {
			title = "FRAGMOVIE"
		}
		outW, outH := compilationSize(s)
		// Batidas dentro da intro, em tempo de vídeo (a música
		// começa em MusicStart): o neon pulsa nelas.
		var introBeats []float64
		for _, b := range info.Beats {
			if vt := b - frag.MusicStart; vt >= 0 && vt <= introDurSec {
				introBeats = append(introBeats, vt)
			}
		}
		introDir := filepath.Join(dataDir(), "jobs", job.ID, "intro")
		pattern, err := generateIntroFrames(introSpec{
			Title:    title,
			Subtitle: fmt.Sprintf("Fragmovie • %d clips", len(req.Clips)),
			Width:    outW, Height: outH,
			Style: req.IntroStyle,
			Beats: introBeats,
		}, introDir)
		if err != nil {
			a.jobLog(job, "Intro sobreposta falhou ("+err.Error()+"); compilando sem intro.")
		} else {
			plan.IntroPattern = pattern
			plan.IntroStyle = req.IntroStyle
			styleLabel := map[string]string{
				"classica": "clássica", "minimalista": "minimalista", "impacto": "impacto",
				"neon": "neon", "cinematografico": "cinematográfico", "tipografia": "tipografia",
			}[req.IntroStyle]
			a.jobLog(job, fmt.Sprintf("Intro sobreposta gerada (estilo %s, desenhada em PNGs) sobre os primeiros segundos.", styleLabel))
		}
		// Cartões mapa/round por clip (desenhados, lower-third).
		if req.ClipCards == "ligado" {
			plan.CardPatterns = make([]string, len(req.Clips))
			plan.CardStarts = make([]float64, len(req.Clips))
			cursor := 0.0
			cards := 0
			for i, c := range req.Clips {
				segDur := frag.Clips[i].Duration
				start := cursor
				if i > 0 {
					start += transSec // entra quando a transição assenta
				} else if plan.IntroPattern != "" {
					start = introDurSec + 0.15 // não briga com a intro
				}
				cursor += segDur - transSec
				mapLabel, detail, ok := clipCardText(metas[i], hasMeta[i], c)
				if !ok {
					continue // sem metadado nem nome padrão: sem cartão
				}
				if start+cardDurSec > cursor+transSec-0.3 {
					continue // clip curto demais para o cartão caber
				}
				cardDir := filepath.Join(dataDir(), "jobs", job.ID, fmt.Sprintf("card-%d", i))
				cardPattern, err := generateClipCardFrames(clipCardSpec{
					MapLabel: mapLabel, Detail: detail, Width: outW, Height: outH,
				}, cardDir)
				if err != nil {
					a.jobLog(job, fmt.Sprintf("Cartão do clip %d falhou (%s); seguindo sem ele.", i+1, err))
					continue
				}
				plan.CardPatterns[i] = cardPattern
				plan.CardStarts[i] = start
				cards++
			}
			a.jobLog(job, fmt.Sprintf("Cartões de mapa/round desenhados: %d/%d clips (clip sem metadado usa só o que o nome do arquivo entrega).",
				cards, len(req.Clips)))
		}
		req.Intro, req.Outro = false, false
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

	transLabel := map[string]string{
		"corte": "cortes secos", "fade": "transição fade", "blur": "transição blur",
		"whip": "transição whip (chicote com blur)", "zoom": "transição zoom",
	}[req.Transition]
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
		// Miniatura automática da melhor kill + sidecar com os
		// dados da partida (v0.30.0): PNG 1280x720 ao lado do MP4
		// e título/descrição do YouTube pré-preenchidos a partir
		// dele. Falha aqui nunca derruba a compilação pronta.
		thumbPath, pick, thumbErr := generateCompilationThumbnail(ctx, out, req.Title, req.Clips, plan.Durations)
		if thumbErr != nil {
			a.jobLog(job, "Miniatura automática falhou ("+thumbErr.Error()+"); o vídeo está pronto sem ela.")
			thumbPath = ""
		} else {
			a.jobLog(job, fmt.Sprintf("Miniatura automática (melhor jogada: %s, clip %d) salva ao lado do vídeo: %s",
				pick.Label, pick.ClipIndex+1, thumbPath))
		}
		if err := writeCompilationMeta(out, req.Title, req.Clips, thumbPath, pick,
			time.Now().Format(time.RFC3339)); err != nil {
			a.jobLog(job, "Não consegui gravar os dados da compilação para o título automático ("+err.Error()+").")
		}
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
