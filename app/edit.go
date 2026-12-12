package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Edição automática v1 (v0.14.0): pós-produção com o FFmpeg já
// instalado pelo setup, sobre cada clip individual já gerado (não
// sobre o vídeo único: os textos de kill sincronizam pela janela de
// ticks de cada clip e o formato vertical é por clip, pronto para
// postar). Gera um arquivo ADICIONAL ao lado do clip —
// "<clip>-vertical.mp4" (9:16) ou "<clip>-editado.mp4" (sem
// vertical) — e nunca toca no clip original nem no concat. Falha na
// edição só vira aviso no job.log; o clip original é entregue igual.
//
// Tudo desligado por padrão: editEnabled=false => editArgs=nil e
// applyEdit é no-op, pipeline idêntico ao de antes (teste trava).
//
// Textos (título e kills) vão para arquivos temporários e entram via
// drawtext=textfile=...:expansion=none — texto do usuário (nick,
// canal, vítima) nunca é interpretado como sintaxe de filtro, então
// %, :, ', vírgula etc. são seguros sem escaping manual do conteúdo.
// Só os CAMINHOS (fonte/textfile) precisam de escaping de filtro
// (filterPathEscape), principalmente o "C:" do Windows.

const (
	editVerticalW = 1080
	editVerticalH = 1920
	// Tempo que cada texto de kill fica na tela.
	editKillTextSec = 2.2
)

// editEnabled diz se alguma edição automática por clip está ligada.
// A música NÃO entra aqui (correção v0.40.0): EditMusicPath é o
// campo compartilhado com a aba Compilação, e contá-lo fazia todo
// render da Biblioteca gerar um segundo MP4 "-editado.mp4" com a
// música da compilação, sem o usuário pedir. Música só entra no
// vídeo quando ele gera a compilação na aba Compilação. Os demais
// campos são legados limpos na normalização (v0.27.0), então na
// prática a edição automática nunca roda.
func editEnabled(s Settings) bool {
	return s.EditVertical != "" || s.EditIntro || s.EditOutro ||
		s.EditKillTexts || s.EditProgressBar
}

// editNeedsFont: intro/outro/textos de kill usam drawtext.
func editNeedsFont(s Settings) bool {
	return s.EditIntro || s.EditOutro || s.EditKillTexts
}

// editOutputPath é o arquivo adicional gerado ao lado do clip.
func editOutputPath(clipPath string, s Settings) string {
	suffix := "-editado"
	if s.EditVertical != "" {
		suffix = "-vertical"
	}
	ext := filepath.Ext(clipPath)
	return strings.TrimSuffix(clipPath, ext) + suffix + ext
}

// editSummary lista o que está ligado, para o job.log ("" = nada).
func editSummary(s Settings, killTexts int) string {
	var parts []string
	switch s.EditVertical {
	case "crop":
		parts = append(parts, "vertical 9:16 (crop central, 1080x1920)")
	case "blur":
		parts = append(parts, "vertical 9:16 (fundo desfocado, 1080x1920)")
	}
	if s.EditIntro {
		parts = append(parts, fmt.Sprintf("intro %.1fs", s.EditCardSec))
	}
	if s.EditOutro {
		parts = append(parts, fmt.Sprintf("outro %.1fs", s.EditCardSec))
	}
	if s.EditMusicPath != "" {
		duck := "volume fixo"
		if s.EditMusicDucking {
			duck = "ducking sob o áudio do jogo"
		}
		parts = append(parts, fmt.Sprintf("música %s a %d%% (%s)",
			filepath.Base(s.EditMusicPath), s.EditMusicVolume, duck))
	}
	if s.EditKillTexts {
		parts = append(parts, fmt.Sprintf("textos de kill (%d neste clip)", killTexts))
	}
	if s.EditProgressBar {
		parts = append(parts, "barra de progresso")
	}
	return strings.Join(parts, ", ")
}

// editKillText é um texto de kill já sincronizado com o clip.
type editKillText struct {
	At   float64 // segundos desde o início do clip
	Text string
}

// killTextsForClip monta os textos das kills DO JOGADOR escolhido
// dentro da janela [StartTick, EndTick] do clip, convertendo tick ->
// tempo no clip pela tickrate da demo. Kills de outros jogadores e
// fora da janela ficam de fora.
func killTextsForClip(entry LibraryEntry, seq sequences.Sequence, playerSteamID, playerName string) []editKillText {
	if entry.Summary.TickRate <= 0 {
		return nil
	}
	nameOf := map[string]string{}
	for _, p := range entry.Summary.Players {
		nameOf[p.SteamID] = p.Name
	}
	if playerName == "" {
		playerName = nameOf[playerSteamID]
	}
	var out []editKillText
	for _, k := range entry.Summary.Kills {
		if k.AttackerSteamID != playerSteamID {
			continue
		}
		if k.Tick < seq.StartTick || k.Tick > seq.EndTick {
			continue
		}
		victim := nameOf[k.VictimSteamID]
		if victim == "" {
			victim = "adversário"
		}
		text := fmt.Sprintf("%s eliminou %s", playerName, victim)
		if k.Weapon != "" {
			text += " com " + k.Weapon
		}
		if k.Headshot {
			text += " — headshot"
		}
		out = append(out, editKillText{
			At:   float64(k.Tick-seq.StartTick) / entry.Summary.TickRate,
			Text: text,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// filterPathEscape escapa um caminho para uso dentro de um filtro
// FFmpeg (fontfile=/textfile=): barras viram "/", ":" e "'" e "\"
// ganham escape. Sem isso "C:\Windows\Fonts\arial.ttf" quebra o
// parser do filtro no Windows.
func filterPathEscape(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	r := strings.NewReplacer(
		`\`, `\\`,
		`:`, `\:`,
		`'`, `\'`,
		`,`, `\,`,
		`;`, `\;`,
		`[`, `\[`,
		`]`, `\]`,
	)
	return r.Replace(p)
}

// findEditFont procura uma fonte bold do sistema para o drawtext.
// CS2CLIPEI_FONT força um caminho existente (uso avançado
// documentado no LEIA-ME; auditoria 2026-12-11). "" = nenhuma
// encontrada; quem chama decide (erro claro, clip original intacto).
func findEditFont() string {
	if v := os.Getenv("CS2CLIPEI_FONT"); v != "" {
		if fileExists(v) {
			return v
		}
		return ""
	}
	candidates := []string{
		`C:\Windows\Fonts\arialbd.ttf`,
		`C:\Windows\Fonts\segoeuib.ttf`,
		`C:\Windows\Fonts\arial.ttf`,
		`C:\Windows\Fonts\segoeui.ttf`,
		"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
		"/usr/share/fonts/truetype/noto/NotoSans-Bold.ttf",
		"/System/Library/Fonts/Supplemental/Arial Bold.ttf",
	}
	if windir := os.Getenv("WINDIR"); windir != "" {
		candidates = append([]string{
			filepath.Join(windir, "Fonts", "arialbd.ttf"),
			filepath.Join(windir, "Fonts", "arial.ttf"),
		}, candidates...)
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// editPlan é tudo que editArgs precisa além das settings: dimensões e
// duração reais do clip e os arquivos de texto já escritos.
type editPlan struct {
	Duration  float64 // duração do clip (s), sem intro/outro
	Width     int     // dimensões do clip (saída sem vertical)
	Height    int
	FontPath  string
	TitleFile string   // textfile do título (intro/outro)
	KillFiles []string // textfile por texto de kill, na ordem de KillTexts
	KillTexts []editKillText
	MusicPath string // "" = sem música (mesmo se settings tiver caminho inválido)
}

// editOutputSize: vertical é sempre 1080x1920; senão o tamanho do clip.
func editOutputSize(s Settings, plan editPlan) (int, int) {
	if s.EditVertical != "" {
		return editVerticalW, editVerticalH
	}
	w, h := plan.Width, plan.Height
	ow, oh := outputSize(s)
	if w <= 0 {
		w = ow
	}
	if h <= 0 {
		h = oh
	}
	return w - w%2, h - h%2
}

func fnum(v float64) string {
	return strconv.FormatFloat(v, 'f', 3, 64)
}

// drawTextFilter monta um drawtext com textfile (conteúdo nunca vira
// sintaxe de filtro) no estilo do app: caixa escura, texto branco.
func drawTextFilter(fontPath, textFile string, fontSize int, x, y, enable string) string {
	f := "drawtext=fontfile='" + filterPathEscape(fontPath) +
		"':textfile='" + filterPathEscape(textFile) +
		"':expansion=none:fontsize=" + strconv.Itoa(fontSize) +
		":fontcolor=white:borderw=2:bordercolor=0x12141a" +
		":box=1:boxcolor=0x12141a@0.78:boxborderw=14" +
		":x=" + x + ":y=" + y
	if enable != "" {
		f += ":enable='" + enable + "'"
	}
	return f
}

// editFilterComplex monta o grafo completo. Segmentos: [intro] +
// clip editado + [outro] via concat; sem cartões, direto. A música
// toca só sob o clip (intro/outro em silêncio), em loop se for mais
// curta que o clip e cortada/fade-out no fim. Ducking usa
// sidechaincompress com o áudio do jogo como sidechain; sem ducking,
// volume fixo configurado (amix normalize=0 nos dois casos para não
// abaixar o jogo).
func editFilterComplex(s Settings, plan editPlan) string {
	outW, outH := editOutputSize(s, plan)
	fps := s.FPS
	if fps <= 0 {
		fps = 60
	}
	dur := plan.Duration
	if dur <= 0 {
		dur = 1
	}
	cards := s.EditIntro || s.EditOutro
	vMain, aMain := "[v]", "[a]"
	if cards {
		vMain, aMain = "[vmain]", "[amain]"
	}

	var g []string

	// ---- vídeo principal ----
	var vchain []string
	switch s.EditVertical {
	case "crop":
		vchain = append(vchain, fmt.Sprintf(
			"[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1",
			outW, outH, outW, outH))
	case "blur":
		// Fundo: mesmo frame ampliado p/ cobrir 9:16 + blur forte;
		// frente: frame inteiro encaixado na largura, centralizado.
		g = append(g, "[0:v]split=2[veditbg][veditfg]")
		g = append(g, fmt.Sprintf(
			"[veditbg]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,gblur=sigma=40,eq=brightness=-0.08,setsar=1[veditbgb]",
			outW, outH, outW, outH))
		g = append(g, fmt.Sprintf(
			"[veditfg]scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,setsar=1[veditfgs]",
			outW, outH))
		vchain = append(vchain, "[veditbgb][veditfgs]overlay=(W-w)/2:(H-h)/2")
	default:
		vchain = append(vchain, fmt.Sprintf("[0:v]scale=%d:%d,setsar=1", outW, outH))
	}
	// Textos de kill no terço inferior, sincronizados pelos ticks.
	fontSize := outW * 32 / 1000
	if fontSize < 24 {
		fontSize = 24
	}
	if fontSize > 54 {
		fontSize = 54
	}
	if s.EditKillTexts {
		for i, kt := range plan.KillTexts {
			if i >= len(plan.KillFiles) {
				break
			}
			enable := fmt.Sprintf("between(t,%s,%s)", fnum(kt.At), fnum(kt.At+editKillTextSec))
			vchain = append(vchain, drawTextFilter(plan.FontPath, plan.KillFiles[i],
				fontSize, "(w-text_w)/2", "h*0.78", enable))
		}
	}
	if s.EditProgressBar {
		// Largura proporcional ao tempo do clip (t/duração).
		vchain = append(vchain, fmt.Sprintf(
			"drawbox=x=0:y=h-8:w='iw*min(t/%s\\,1)':h=8:color=0xff7a1a@0.95:t=fill",
			fnum(dur)))
	}
	vchain = append(vchain, fmt.Sprintf("fps=%d,format=yuv420p%s", fps, vMain))
	g = append(g, strings.Join(vchain, ","))

	// ---- áudio principal (+ música) ----
	audioFmt := "aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo"
	if plan.MusicPath == "" {
		g = append(g, "[0:a]"+audioFmt+aMain)
	} else {
		vol := float64(s.EditMusicVolume) / 100
		fadeOut := dur - 0.5
		if fadeOut < 0 {
			fadeOut = 0
		}
		g = append(g, fmt.Sprintf(
			"[1:a]atrim=0:%s,asetpts=PTS-STARTPTS,%s,volume=%s,afade=t=in:st=0:d=0.3,afade=t=out:st=%s:d=0.5[veditmus]",
			fnum(dur), audioFmt, fnum(vol), fnum(fadeOut)))
		if s.EditMusicDucking {
			g = append(g, "[0:a]"+audioFmt+",asplit=2[veditgame][veditside]")
			g = append(g, "[veditmus][veditside]sidechaincompress=threshold=0.03:ratio=8:attack=20:release=300[veditduck]")
			g = append(g, "[veditgame][veditduck]amix=inputs=2:duration=first:dropout_transition=0:normalize=0"+aMain)
		} else {
			g = append(g, "[0:a]"+audioFmt+"[veditgame]")
			g = append(g, "[veditgame][veditmus]amix=inputs=2:duration=first:dropout_transition=0:normalize=0"+aMain)
		}
	}

	// ---- intro/outro + concat ----
	if cards {
		titleSize := outW * 56 / 1000
		if titleSize < 36 {
			titleSize = 36
		}
		if titleSize > 96 {
			titleSize = 96
		}
		card := func(vLabel, aLabel string) {
			g = append(g, fmt.Sprintf(
				"color=c=0x12141a:s=%dx%d:r=%d:d=%s,drawbox=x=0:y=h*0.62:w=iw:h=6:color=0xff7a1a:t=fill,%s,format=yuv420p%s",
				outW, outH, fps, fnum(s.EditCardSec),
				drawTextFilter(plan.FontPath, plan.TitleFile, titleSize,
					"(w-text_w)/2", "(h-text_h)/2", ""),
				vLabel))
			g = append(g, fmt.Sprintf(
				"anullsrc=channel_layout=stereo:sample_rate=48000,atrim=0:%s,asetpts=PTS-STARTPTS,%s%s",
				fnum(s.EditCardSec), audioFmt, aLabel))
		}
		var segs []string
		if s.EditIntro {
			card("[vintro]", "[aintro]")
			segs = append(segs, "[vintro][aintro]")
		}
		segs = append(segs, "[vmain][amain]")
		if s.EditOutro {
			card("[voutro]", "[aoutro]")
			segs = append(segs, "[voutro][aoutro]")
		}
		g = append(g, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[v][a]",
			strings.Join(segs, ""), len(segs)))
	}
	return strings.Join(g, ";")
}

// editArgs é o comando FFmpeg completo da edição de um clip.
// Desligado (nada ligado) retorna nil: nenhum FFmpeg extra roda e o
// pipeline fica idêntico ao de antes.
func editArgs(input, output string, s Settings, plan editPlan) []string {
	if !editEnabled(s) {
		return nil
	}
	args := []string{"-y", "-i", input}
	if plan.MusicPath != "" {
		// Loop: música curta cobre o clip inteiro; atrim corta no fim.
		args = append(args, "-stream_loop", "-1", "-i", plan.MusicPath)
	}
	args = append(args, "-filter_complex", editFilterComplex(s, plan),
		"-map", "[v]", "-map", "[a]")
	args = append(args, strings.Fields(encoderCodecArgs(s))...)
	fps := s.FPS
	if fps <= 0 {
		fps = 60
	}
	args = append(args, "-r", strconv.Itoa(fps),
		"-c:a", "aac", "-b:a", "160k", "-ar", "48000", "-ac", "2",
		"-movflags", "+faststart", output)
	return args
}

// ChooseMusicFile abre o seletor do arquivo de música da edição
// automática e persiste o caminho nas settings.
func (a *App) ChooseMusicFile() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Música de fundo da edição automática",
		Filters: []runtime.FileFilter{
			{DisplayName: "Áudio (*.mp3;*.wav;*.m4a;*.aac;*.ogg;*.flac)",
				Pattern: "*.mp3;*.wav;*.m4a;*.aac;*.ogg;*.flac"},
		},
	})
	if err != nil || path == "" {
		return a.store.settings.EditMusicPath, err
	}
	a.store.settings.EditMusicPath = path
	return path, a.store.saveSettings()
}

// applyEdit roda a edição automática sobre um clip já finalizado.
// Nunca retorna erro para o job: qualquer falha vira aviso no
// job.log e o clip original segue como entrega.
func (a *App) applyEdit(ctx context.Context, job *Job, clipPath string, seq sequences.Sequence, entry LibraryEntry, playerSteamID, playerName string, s Settings) {
	if !editEnabled(s) {
		return
	}
	fail := func(err error) {
		a.jobLog(job, "Edição automática FALHOU ("+err.Error()+"); o clip original foi mantido: "+clipPath)
	}

	ow, oh := outputSize(s)
	plan := editPlan{Width: ow, Height: oh}
	if entry.Summary.TickRate > 0 {
		plan.Duration = float64(seq.EndTick-seq.StartTick) / entry.Summary.TickRate
	}
	if info, err := probeMedia(ctx, clipPath); err == nil {
		if info.duration > 0 {
			plan.Duration = info.duration
		}
		if info.width > 0 && info.height > 0 {
			plan.Width, plan.Height = info.width, info.height
		}
	}
	if plan.Duration <= 0 {
		fail(fmt.Errorf("não consegui medir a duração do clip"))
		return
	}

	if s.EditMusicPath != "" {
		if fileExists(s.EditMusicPath) {
			plan.MusicPath = s.EditMusicPath
		} else {
			a.jobLog(job, "Edição automática: música não encontrada ("+s.EditMusicPath+"); editando SEM música. Confira o arquivo em Configurações → Edição automática.")
		}
	}
	if editNeedsFont(s) {
		plan.FontPath = findEditFont()
		if plan.FontPath == "" {
			fail(fmt.Errorf("nenhuma fonte do sistema encontrada para os textos (procuradas Arial/Segoe UI em C:\\Windows\\Fonts)"))
			return
		}
	}

	// Arquivos de texto (título + kills) na pasta do job.
	dir := filepath.Join(dataDir(), "jobs", job.ID, "edit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(err)
		return
	}
	title := strings.TrimSpace(s.EditTitle)
	if title == "" {
		title = playerName
	}
	if s.EditIntro || s.EditOutro {
		plan.TitleFile = filepath.Join(dir, "title.txt")
		if err := os.WriteFile(plan.TitleFile, []byte(title), 0o644); err != nil {
			fail(err)
			return
		}
	}
	if s.EditKillTexts {
		plan.KillTexts = killTextsForClip(entry, seq, playerSteamID, playerName)
		for i, kt := range plan.KillTexts {
			f := filepath.Join(dir, fmt.Sprintf("kill-%02d.txt", i+1))
			if err := os.WriteFile(f, []byte(kt.Text), 0o644); err != nil {
				fail(err)
				return
			}
			plan.KillFiles = append(plan.KillFiles, f)
		}
	}

	out := editOutputPath(clipPath, s)
	tmp := out + ".tmp.mp4"
	a.setJobStatus(job, "encoding", 90)
	a.jobLog(job, "Edição automática: "+editSummary(s, len(plan.KillTexts))+
		" → arquivo adicional "+out+" (clip original intacto; vídeo único usa os clips originais).")

	expected := plan.Duration
	if s.EditIntro {
		expected += s.EditCardSec
	}
	if s.EditOutro {
		expected += s.EditCardSec
	}
	attempts := []Settings{s}
	if s.Encoder != "x264" {
		sx := s
		sx.Encoder = "x264"
		attempts = append(attempts, sx)
	}
	var lastErr error
	for _, att := range attempts {
		if err := a.runFFmpeg(ctx, job, "Edição automática ("+att.Encoder+")",
			editArgs(clipPath, tmp, att, plan)); err != nil {
			lastErr = err
			continue
		}
		if err := a.validateOutput(ctx, job, tmp, expected); err != nil {
			lastErr = err
			continue
		}
		if err := os.Rename(tmp, out); err != nil {
			lastErr = err
			continue
		}
		a.jobLog(job, "Edição automática pronta: "+out)
		return
	}
	_ = os.Remove(tmp)
	fail(lastErr)
}
