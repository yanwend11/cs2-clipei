package main

// POV do inimigo após a kill (v0.38.0, refeito na v0.39.0 a
// pedido do Yan), ideia dele: ao gravar um clip dele matando
// adversários, registrar logo depois o POV de quem morreu —
// replay curto do ponto de vista de CADA vítima, emendado no
// fim do clip com transição whip curta. Botão em Configurações
// → Vídeo e HUD, desligado por padrão, porque nem todo vídeo
// ele quer assim.
//
// Como grava (v0.39.0): UMA sessão só do CS2. O plano da sessão
// já nasce com os segmentos na ordem certa — clip do jogador,
// depois o POV de cada vítima na ordem das kills, depois o
// próximo clip — passando os ticks de cada momento e trocando a
// câmera para a vítima logo depois do clip, sem fechar/reabrir
// o jogo e sem job separado na fila. Como o replay da vítima
// acontece em ticks que o clip principal já passou (a morte
// está dentro da janela), a sessão volta no tempo entre
// segmentos (demo_gototick para trás). Para nenhum comando
// agendado antigo redisparar nos ticks revisitados, cada
// segmento tem a própria cfg encadeada: no fim de um segmento o
// cfg faz record end, demo_pause, demo_gototick para o próximo
// momento e exec da cfg do próximo segmento, que começa com
// mirv_cmd clear (apaga qualquer agendamento anterior) e só
// então agenda os comandos daquele segmento. Ver
// buildChainedSegmentCfgs em render.go.
//
// Multi-kill: POV de TODAS as vítimas, na ordem das kills —
// não só a última (correção do Yan à v0.38.0). Suicídio/world
// (atacante não é o jogador, ou vítima é o próprio jogador),
// vítima fora da lista de jogadores da demo e vítima sem
// entityId: aquela kill fica sem replay, com o motivo no log,
// e as outras seguem. Falha em qualquer etapa do POV do
// inimigo também nunca perde o clip principal: ele fica como
// estava e o log explica.

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Janela do replay da vítima em volta da morte.
const (
	victimPreSeconds  = 2.5
	victimPostSeconds = 1.0
	// Transição whip (xfade smoothleft) entre os dois POVs.
	victimTransitionSeconds = 0.3
)

// victimPlan é o replay planejado de uma kill: quem morreu, em
// que tick, e a janela a gravar com a câmera nela.
type victimPlan struct {
	SeqID     string // clip principal ao qual o replay pertence
	Index     int    // 1-based, na ordem das kills do clip
	Victim    Player
	KillTick  int
	Weapon    string
	Headshot  bool
	StartTick int
	EndTick   int
}

// sequence devolve a janela como Sequence gravável (ID próprio
// por vítima, para a pasta de take e o arquivo temporário não
// colidirem com o clip principal nem entre vítimas).
func (v victimPlan) sequence(round int) sequences.Sequence {
	return sequences.Sequence{
		ID:        fmt.Sprintf("%s-vitima%d", v.SeqID, v.Index),
		Type:      "victim-pov",
		Round:     round,
		StartTick: v.StartTick,
		EndTick:   v.EndTick,
		Events:    []int{v.KillTick},
		Enabled:   true,
	}
}

// planVictims planeja o replay de TODAS as kills do jogador
// dentro da janela do clip, na ordem das kills. Kills sem
// replay possível voltam em reasons (uma linha por kill
// pulada); as outras seguem normalmente.
func planVictims(entry LibraryEntry, seq sequences.Sequence, playerSteamID string) (plans []victimPlan, reasons []string) {
	tr := entry.Summary.TickRate
	if tr <= 0 {
		return nil, []string{"demo sem tickrate; reimporte a demo"}
	}
	// Kills DO jogador dentro da janela do clip. Os Events da
	// sequência são os ticks das kills incluídas; conferir
	// atacante/vítima na lista de kills descarta suicídio/world
	// e kill de outro jogador que tenha caído na janela.
	eventTicks := map[int]bool{}
	for _, t := range seq.Events {
		eventTicks[t] = true
	}
	var kills []*Kill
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
		kills = append(kills, k)
	}
	sort.Slice(kills, func(i, j int) bool { return kills[i].Tick < kills[j].Tick })
	if len(kills) == 0 {
		return nil, []string{"clip sem kill do jogador (suicídio/world ou janela sem kill); sem POV do inimigo"}
	}
	for _, kill := range kills {
		var victim *Player
		for i := range entry.Summary.Players {
			if entry.Summary.Players[i].SteamID == kill.VictimSteamID {
				victim = &entry.Summary.Players[i]
				break
			}
		}
		if victim == nil {
			reasons = append(reasons, fmt.Sprintf("vítima do tick %d não está na lista de jogadores da demo; kill sem replay", kill.Tick))
			continue
		}
		if victim.EntityID <= 0 {
			reasons = append(reasons, fmt.Sprintf("vítima %s sem entityId na demo; reimporte a demo para travar a câmera nela (kill do tick %d sem replay)", victim.Name, kill.Tick))
			continue
		}
		start := kill.Tick - int(math.Round(victimPreSeconds*tr))
		end := kill.Tick + int(math.Round(victimPostSeconds*tr))
		// Bordas do round: antes do round começar a vítima pode
		// nem estar viva/posicionada (freeze do round anterior),
		// e depois do fim do round a câmera de espectador pode
		// pular para outro jogador. Recorta nas bordas, mas
		// garante um mínimo de morte visível mesmo se a kill
		// fecha o round.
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
			reasons = append(reasons, fmt.Sprintf("janela do replay inválida nos ticks da demo (kill do tick %d); sem replay dessa kill", kill.Tick))
			continue
		}
		plans = append(plans, victimPlan{
			SeqID: seq.ID, Index: len(plans) + 1, Victim: *victim, KillTick: kill.Tick,
			Weapon: kill.Weapon, Headshot: kill.Headshot,
			StartTick: start, EndTick: end,
		})
	}
	return plans, reasons
}

// buildSessionSegments monta o plano de UMA sessão com o POV
// do inimigo ligado: clips principais em ordem cronológica e,
// logo depois de cada clip, um segmento de POV por vítima na
// ordem das kills. Devolve nil quando nenhum clip tem vítima
// gravável (a sessão segue pelo caminho normal, sem encadear).
// outputPaths casa com segments: "" no clip principal (nome
// padrão na pasta de saída), temporário no replay da vítima.
func (a *App) buildSessionSegments(jobs []*Job, req BatchRenderRequest, entry LibraryEntry, victimPov bool) ([]recordSegment, []string) {
	clips := req.clips()
	jobBySeq := map[string]*Job{}
	for i, job := range jobs {
		jobBySeq[clips[i].Sequence.ID] = job
	}
	// Clips principais em ordem cronológica da demo (a gravação
	// anda para frente; a ordem da seleção manda no vídeo final,
	// não na sessão). Seleção multi-jogador pode ter janelas
	// sobrepostas — a cfg encadeada volta no tempo entre
	// segmentos, então sobreposição não é problema.
	mains := append([]ClipSelection{}, clips...)
	sort.Slice(mains, func(i, j int) bool {
		return mains[i].Sequence.StartTick < mains[j].Sequence.StartTick
	})
	var segments []recordSegment
	var outputPaths []string
	victims := 0
	for _, clip := range mains {
		seq := clip.Sequence
		job := jobBySeq[seq.ID]
		segments = append(segments, recordSegment{Seq: seq,
			Spec:          specCommand(clip.PlayerName, clip.PlayerSteamID, clip.PlayerEntityID),
			ParentID:      seq.ID,
			PlayerName:    clip.PlayerName,
			PlayerSteamID: clip.PlayerSteamID})
		outputPaths = append(outputPaths, "")
		var plans []victimPlan
		var reasons []string
		if victimPov {
			plans, reasons = planVictims(entry, seq, clip.PlayerSteamID)
		}
		for _, why := range reasons {
			a.jobLog(job, "POV do inimigo: "+why+".")
		}
		for _, vp := range plans {
			vseq := vp.sequence(seq.Round)
			segments = append(segments, recordSegment{
				Seq: vseq, Spec: specCommand(vp.Victim.Name, vp.Victim.SteamID, vp.Victim.EntityID),
				Victim: true, ParentID: seq.ID, VictimName: vp.Victim.Name, KillTick: vp.KillTick,
			})
			outputPaths = append(outputPaths, victimTempPath(job.ID, vseq.ID))
			victims++
			a.jobLog(job, fmt.Sprintf("POV do inimigo %d/%d deste clip: replay de %s (%s%s, kill no tick %d), janela %d–%d, gravado logo depois do clip na mesma sessão.", vp.Index, len(plans), vp.Victim.Name, vp.Weapon, map[bool]string{true: " headshot", false: ""}[vp.Headshot], vp.KillTick, vp.StartTick, vp.EndTick))
		}
		if len(plans) > 0 {
			a.jobLog(job, fmt.Sprintf("POV do inimigo LIGADO: %d replay(s) de vítima neste clip (todas as kills, na ordem), cada um ~%.1fs (%.1fs antes da morte + %.1fs depois, câmera na vítima), emendados no fim do clip com whip de %.1fs.", len(plans), victimPreSeconds+victimPostSeconds, victimPreSeconds, victimPostSeconds, victimTransitionSeconds))
		}
	}
	if victims == 0 && !req.multiPlayer() {
		return nil, nil
	}
	if victims > 0 {
		a.jobLog(jobs[0], fmt.Sprintf("POV do inimigo LIGADO: sessão ÚNICA do CS2 com %d segmento(s) — cada clip seguido do POV de cada vítima na ordem das kills, trocando a câmera logo depois do clip e voltando no tempo da demo entre segmentos. Sem fechar/reabrir o jogo e sem job separado.", len(segments)))
	} else {
		a.jobLog(jobs[0], fmt.Sprintf("Seleção multi-jogador (%s): sessão ÚNICA do CS2 com %d clip(s), câmera travada no dono de cada clip, voltando no tempo da demo entre segmentos quando preciso. Sem fechar/reabrir o jogo.", req.playerNames(), len(segments)))
	}
	return segments, outputPaths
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
