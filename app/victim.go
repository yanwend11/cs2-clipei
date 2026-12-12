package main

// POV do inimigo após a kill (v0.38.0), ideia do Yan: ao gravar
// um clip dele matando um adversário, registrar logo depois o
// POV de quem morreu — replay curto do ponto de vista da vítima
// em volta da morte, emendado no fim do clip com transição whip
// curta. Botão em Configurações → Vídeo e HUD, desligado por
// padrão, porque nem todo vídeo ele quer assim.
//
// Como grava: o replay da vítima acontece nos MESMOS ticks do
// clip principal (a morte está dentro da janela), só muda a
// câmera — impossível na mesma passagem para frente da demo.
// Voltar no tempo dentro da sessão (demo_gototick para trás)
// re-dispararia os mirv_cmd já agendados nos ticks revisitados
// (record start/end do clip principal) e não há prova no PC real
// de que exec de cfg no meio da demo + mirv_cmd clear sobreviva
// ao seek. Então o app faz uma SEGUNDA passagem automática do
// CS2, só com as janelas das vítimas (3,5 s por clip), reusando
// exatamente o pipeline provado da sessão principal — o usuário
// não clica nada, só vê o jogo abrir de novo por instantes.
// Custo: uma abertura extra do CS2 por renderização (~30–60 s)
// + ~3,5 s de demo gravados por clip (frame a frame, na
// velocidade do encoder) + um re-encode curto da junção.
//
// Qual vítima: a da ÚLTIMA kill do clip (a que fecha a jogada).
// Multi-kill não vira um replay por vítima — o clip continua
// sendo a jogada, o POV do inimigo é o fecho. Suicídio/world
// (atacante não é o jogador, ou vítima é o próprio jogador),
// vítima fora da lista de jogadores da demo e clip sem kill do
// jogador: sem replay, com o motivo no log — o clip principal
// sai normal. Falha em qualquer etapa do POV do inimigo também
// nunca perde o clip principal: ele fica como estava e o log
// explica.

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Janela do replay da vítima em volta da morte.
const (
	victimPreSeconds  = 2.5
	victimPostSeconds = 1.0
	// Transição whip (xfade smoothleft) entre os dois POVs.
	victimTransitionSeconds = 0.3
)

// victimPlan é o replay planejado de um clip: quem morreu, em
// que tick, e a janela a gravar com a câmera nela.
type victimPlan struct {
	SeqID     string // clip principal ao qual o replay pertence
	Victim    Player
	KillTick  int
	Weapon    string
	Headshot  bool
	StartTick int
	EndTick   int
}

// sequence devolve a janela como Sequence gravável (ID próprio,
// para a pasta de take e o arquivo temporário não colidirem com
// o clip principal).
func (v victimPlan) sequence(round int) sequences.Sequence {
	return sequences.Sequence{
		ID:        v.SeqID + "-vitima",
		Type:      "victim-pov",
		Round:     round,
		StartTick: v.StartTick,
		EndTick:   v.EndTick,
		Events:    []int{v.KillTick},
		Enabled:   true,
	}
}

// planVictim escolhe a vítima e a janela do replay de um clip.
// ok=false com o motivo quando não há replay possível.
func planVictim(entry LibraryEntry, seq sequences.Sequence, playerSteamID string) (victimPlan, string) {
	tr := entry.Summary.TickRate
	if tr <= 0 {
		return victimPlan{}, "demo sem tickrate; reimporte a demo"
	}
	// Última kill DO jogador dentro da janela do clip. Os Events
	// da sequência são os ticks das kills incluídas; conferir
	// atacante/vítima na lista de kills descarta suicídio/world
	// e kill de outro jogador que tenha caído na janela.
	eventTicks := map[int]bool{}
	for _, t := range seq.Events {
		eventTicks[t] = true
	}
	var kill *Kill
	for i := range entry.Summary.Kills {
		k := &entry.Summary.Kills[i]
		if k.AttackerSteamID != playerSteamID || k.VictimSteamID == "" || k.VictimSteamID == playerSteamID {
			continue
		}
		if k.Tick < seq.StartTick || k.Tick > seq.EndTick {
			continue
		}
		if len(eventTicks) > 0 && !eventTicks[k.Tick] {
			continue
		}
		if kill == nil || k.Tick > kill.Tick {
			kill = k
		}
	}
	if kill == nil {
		return victimPlan{}, "clip sem kill do jogador (suicídio/world ou janela sem kill); sem POV do inimigo"
	}
	var victim *Player
	for i := range entry.Summary.Players {
		if entry.Summary.Players[i].SteamID == kill.VictimSteamID {
			victim = &entry.Summary.Players[i]
			break
		}
	}
	if victim == nil {
		return victimPlan{}, "vítima não está na lista de jogadores da demo; sem POV do inimigo"
	}
	if victim.EntityID <= 0 {
		return victimPlan{}, fmt.Sprintf("vítima %s sem entityId na demo; reimporte a demo para travar a câmera nela", victim.Name)
	}
	start := kill.Tick - int(math.Round(victimPreSeconds*tr))
	end := kill.Tick + int(math.Round(victimPostSeconds*tr))
	// Bordas do round: antes do round começar a vítima pode nem
	// estar viva/posicionada (freeze do round anterior), e
	// depois do fim do round a câmera de espectador pode pular
	// para outro jogador. Recorta nas bordas, mas garante um
	// mínimo de morte visível mesmo se a kill fecha o round.
	for _, r := range entry.Summary.Rounds {
		if r.Number != kill.Round {
			continue
		}
		if start < r.StartTick {
			start = r.StartTick
		}
		if r.EndTick > kill.Tick && end > r.EndTick {
			end = r.EndTick
		}
		break
	}
	if end < kill.Tick+int(math.Round(0.4*tr)) {
		end = kill.Tick + int(math.Round(0.4*tr))
	}
	if start > kill.Tick-int(math.Round(0.5*tr)) {
		start = kill.Tick - int(math.Round(0.5*tr))
	}
	if start < 0 {
		start = 0
	}
	if end <= start {
		return victimPlan{}, "janela do replay inválida nos ticks da demo; sem POV do inimigo"
	}
	return victimPlan{
		SeqID: seq.ID, Victim: *victim, KillTick: kill.Tick,
		Weapon: kill.Weapon, Headshot: kill.Headshot,
		StartTick: start, EndTick: end,
	}, ""
}

// victimJoinArgs emenda o replay da vítima no fim do clip
// principal com whip curto (xfade smoothleft + acrossfade do
// mesmo tamanho): sem tela preta, sem corte seco. Os dois
// arquivos nasceram com o mesmo encode (resolução/fps/áudio),
// então o xfade é direto; re-encoda com o preset comum (sem
// escala — já estão no tamanho final, e sem reaplicar a
// correção de cor, que já foi aplicada na gravação).
func victimJoinArgs(mainPath, victimPath, output string, mainDuration float64, s Settings) []string {
	d := victimTransitionSeconds
	offset := mainDuration - d
	if offset < 0 {
		offset = 0
	}
	s.ColorGrade = ""
	fc := fmt.Sprintf("[0:v][1:v]xfade=transition=smoothleft:duration=%.3f:offset=%.3f,format=yuv420p,%s[v];[0:a][1:a]acrossfade=d=%.3f[a]",
		d, offset, colorParamsFilter, d)
	args := []string{"-y", "-i", mainPath, "-i", victimPath,
		"-filter_complex", fc, "-map", "[v]", "-map", "[a]"}
	args = append(args, strings.Fields(encoderCodecArgs(s))...)
	args = append(args, "-r", fmt.Sprint(s.FPS), "-c:a", "aac", "-b:a", "160k", "-ar", "48000", "-ac", "2",
		"-movflags", "+faststart", output)
	return args
}

// joinVictimPov junta principal+replay e só substitui o clip
// depois de validar duração (principal + replay − transição).
// Qualquer falha mantém o clip principal intacto.
func (a *App) joinVictimPov(ctx context.Context, job *Job, mainPath, victimPath string, s Settings) error {
	mainInfo, err := probeMedia(ctx, mainPath)
	if err != nil || mainInfo.duration <= victimTransitionSeconds {
		return fmt.Errorf("não consegui medir o clip principal para a transição")
	}
	victimInfo, err := probeMedia(ctx, victimPath)
	if err != nil || victimInfo.duration <= 0 {
		return fmt.Errorf("replay do inimigo inválido")
	}
	tmp := mainPath + ".vitima.tmp.mp4"
	if err := a.runFFmpeg(ctx, job, "Emendando POV do inimigo no clip (whip)", victimJoinArgs(mainPath, victimPath, tmp, mainInfo.duration, s)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	expected := mainInfo.duration + victimInfo.duration - victimTransitionSeconds
	if err := a.validateOutput(ctx, job, tmp, expected); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, mainPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// victimTempPath é onde o replay gravado espera a junção: pasta
// do job, nunca a pasta de saída (não é entrega, é ingrediente).
func victimTempPath(jobID, seqID string) string {
	return filepath.Join(dataDir(), "jobs", jobID, "vitima-"+sanitizeFilename(seqID)+".mp4")
}

// runVictimPass grava os replays das vítimas numa segunda
// passagem automática do CS2 e emenda cada um no seu clip.
// Nunca falha o batch: clip sem replay possível ou replay que
// não gravou/juntou fica como estava, com o motivo no log.
func (a *App) runVictimPass(ctx context.Context, jobs []*Job, req BatchRenderRequest, entry LibraryEntry, plan renderPlan, s Settings) {
	type target struct {
		job    *Job
		seq    sequences.Sequence
		output string
		plan   victimPlan
	}
	var targets []target
	seqByID := map[string]sequences.Sequence{}
	for _, seq := range plan.Sequences {
		seqByID[seq.ID] = seq
	}
	for i, job := range jobs {
		if job.Status != "done" || job.Output == "" {
			continue
		}
		seq := seqByID[req.Sequences[i].ID]
		vp, why := planVictim(entry, seq, req.PlayerSteamID)
		if why != "" {
			a.jobLog(job, "POV do inimigo: "+why+".")
			continue
		}
		targets = append(targets, target{job: job, seq: seq, output: job.Output, plan: vp})
	}
	if len(targets) == 0 {
		return
	}
	// A sessão principal acabou de fechar o CS2; espera o
	// processo sumir de verdade antes de abrir de novo (a
	// passagem recusa lançar com CS2 já aberto).
	for waited := 0; len(cs2PIDs()) > 0 && waited < 20; waited++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	secs := 0.0
	if entry.Summary.TickRate > 0 {
		secs = float64(targets[0].plan.EndTick-targets[0].plan.StartTick) / entry.Summary.TickRate
	}
	a.jobLog(jobs[0], fmt.Sprintf("POV do inimigo LIGADO: abrindo o CS2 de novo só para gravar o replay de quem morreu (%d clip(s), ~%.1fs cada: %.1fs antes da morte + %.1fs depois, câmera na vítima). É uma abertura extra do jogo por renderização; os clips principais já estão prontos e não se perdem se esta passagem falhar.", len(targets), secs, victimPreSeconds, victimPostSeconds))

	segments := make([]recordSegment, len(targets))
	outputPaths := make([]string, len(targets))
	dummyJobs := make([]*Job, len(targets))
	victimSeqs := make([]sequences.Sequence, len(targets))
	for i, t := range targets {
		vseq := t.plan.sequence(t.seq.Round)
		victimSeqs[i] = vseq
		segments[i] = recordSegment{Seq: vseq, Spec: specCommand(t.plan.Victim.Name, t.plan.Victim.SteamID, t.plan.Victim.EntityID)}
		outputPaths[i] = victimTempPath(t.job.ID, t.seq.ID)
		dummyJobs[i] = &Job{
			ID: t.job.ID + "-vitima", BatchID: t.job.BatchID,
			Title:  fmt.Sprintf("POV do inimigo · %s", t.plan.Victim.Name),
			Status: "recording", Logs: []string{},
			Index: i + 1, Total: len(targets),
		}
		a.jobLog(t.job, fmt.Sprintf("POV do inimigo: replay de %s (última kill do clip, %s%s, tick %d), janela %d–%d.", t.plan.Victim.Name, t.plan.Weapon, map[bool]string{true: " headshot", false: ""}[t.plan.Headshot], t.plan.KillTick, t.plan.StartTick, t.plan.EndTick))
	}
	victimReq := req
	victimReq.Sequences = victimSeqs
	recordDir, victimFailed := a.runSession(ctx, dummyJobs, victimReq, entry, sessionOpts{
		victimPass: true, segments: segments, outputPaths: outputPaths, batchSuffix: "-vitima",
	})
	joined := 0
	for i, t := range targets {
		dj := dummyJobs[i]
		if dj.Status != "done" || dj.Output == "" {
			a.jobLog(t.job, "POV do inimigo: replay não gravou ("+dj.Error+"); clip principal mantido sem o replay.")
			continue
		}
		if err := a.joinVictimPov(ctx, t.job, t.output, dj.Output, s); err != nil {
			a.jobLog(t.job, "POV do inimigo: não consegui emendar o replay ("+err.Error()+"); clip principal mantido, replay guardado em "+dj.Output)
			continue
		}
		_ = os.Remove(dj.Output)
		joined++
		// Metadado com a duração nova (âncoras de kill não mudam:
		// o replay entra depois do fim do clip principal).
		meta := buildClipMeta(entry, t.seq, req.PlayerSteamID, req.PlayerName)
		if info, err := probeMedia(ctx, t.output); err == nil && info.duration > 0 {
			meta.Duration = info.duration
		}
		_ = writeClipMeta(t.output, meta)
		a.jobLog(t.job, fmt.Sprintf("POV do inimigo emendado no clip: replay de %s com transição whip de %.1fs, sem tela preta.", t.plan.Victim.Name, victimTransitionSeconds))
		a.writeJobLog(t.job)
	}
	if recordDir != "" && !victimFailed && joined == len(targets) {
		_ = os.RemoveAll(recordDir)
	} else if recordDir != "" {
		a.jobLog(jobs[0], "POV do inimigo: takes do replay mantidos para diagnóstico: "+recordDir)
	}
}
