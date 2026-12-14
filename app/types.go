package main

import (
	"strconv"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

type Player struct {
	SteamID  string `json:"steamId"`
	EntityID int    `json:"entityId"` // controller entity id; spec_lock userId = EntityID+1
	Name     string `json:"name"`
	Team     string `json:"team"`
	Kills    int    `json:"kills"`
	Deaths   int    `json:"deaths"`
	Assists  int    `json:"assists"`
}

type Round struct {
	Number    int `json:"number"`
	StartTick int `json:"startTick"`
	EndTick   int `json:"endTick"`
	// Winner é o LADO vencedor do round ("CT"|"T").
	Winner string `json:"winner"`
	// WinnerTeam é o TIME vencedor ("team1"|"team2"), seguindo a
	// identidade do time através da troca de lados: team1 é o time
	// que terminou a partida de CT, team2 o que terminou de T. O
	// placar da partida soma WinnerTeam — somar Winner (lado)
	// mistura os times depois do halftime. Vazio em summaries
	// antigos (reimportar a demo corrige).
	WinnerTeam string `json:"winnerTeam"`
}

type Kill struct {
	Tick            int    `json:"tick"`
	AttackerSteamID string `json:"attackerSteamId"`
	VictimSteamID   string `json:"victimSteamId"`
	Weapon          string `json:"weapon"`
	AssisterSteamID string `json:"assisterSteamId"`
	AssistedFlash   bool   `json:"assistedFlash"`
	Headshot        bool   `json:"headshot"`
	// Selos do kill feed (v0.46.0), do evento Kill da demo:
	// PenetratedObjects > 0 = varado; NoScope, ThroughSmoke e
	// AttackerBlind são flags oficiais do evento. Airborne é
	// inferido do estado do atacante no tick (sem flag oficial
	// no evento) — a UI marca "no ar*" como inferido. Summaries
	// antigos têm tudo false (reimportar a demo preenche).
	PenetratedObjects int  `json:"penetratedObjects"`
	NoScope           bool `json:"noScope"`
	ThroughSmoke      bool `json:"throughSmoke"`
	AttackerBlind     bool `json:"attackerBlind"`
	Airborne          bool `json:"airborne"`
	Round             int  `json:"round"`
	// Posições no mundo (unidades do jogo) no tick da kill, para o
	// mapa de kills da Biblioteca. HasPos=false em summaries antigos
	// (importados antes da v0.9.0) ou quando o pawn não existia —
	// a UI mostra o fallback esquemático/sem pontos nesses casos.
	HasPos       bool    `json:"hasPos"`
	AttackerTeam string  `json:"attackerTeam"` // "T" | "CT" | ""
	VictimTeam   string  `json:"victimTeam"`
	AttackerX    float64 `json:"attackerX"`
	AttackerY    float64 `json:"attackerY"`
	AttackerZ    float64 `json:"attackerZ"`
	VictimX      float64 `json:"victimX"`
	VictimY      float64 `json:"victimY"`
	VictimZ      float64 `json:"victimZ"`
}

type DemoSummary struct {
	SchemaVersion int      `json:"schemaVersion"`
	DemoPath      string   `json:"demoPath"`
	Map           string   `json:"map"`
	TickRate      float64  `json:"tickRate"`
	DurationTicks int      `json:"durationTicks"`
	Players       []Player `json:"players"`
	Rounds        []Round  `json:"rounds"`
	Kills         []Kill   `json:"kills"`
}

type LibraryEntry struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	ImportedAt string      `json:"importedAt"`
	Summary    DemoSummary `json:"summary"`
}

type Settings struct {
	OutputDir string  `json:"outputDir"`
	CS2Path   string  `json:"cs2Path"`
	Pre       float64 `json:"pre"`
	Post      float64 `json:"post"`
	MultiGap  float64 `json:"multiGap"`
	MergeGap  float64 `json:"mergeGap"`
	// HUD: "pov" (igual ao jogo), "clean" (só killfeed+crosshair), "none".
	HudPreset string `json:"hudPreset"`
	Killfeed  bool   `json:"killfeed"`
	Xray      bool   `json:"xray"`
	// Vídeo. Width/Height são a resolução de GRAVAÇÃO (como o CS2
	// abre para gravar — pode ser a que o jogador usa, ex.
	// 1280x960). A resolução do vídeo FINAL é OutputResolution
	// (v0.25.0): "mesma" | "1920x1080" | "2560x1440" |
	// "3840x2160", com upscale lanczos no encode da gravação.
	// OutputFit enquadra quando os aspectos diferem (4:3 -> 16:9):
	// "barras" (padrão) | "esticar" | "crop". Ver resolution.go.
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	OutputResolution string `json:"outputResolution"`
	OutputFit        string `json:"outputFit"`
	FPS              int    `json:"fps"`
	Quality          string `json:"quality"` // leve|equilibrada|alta|maxima
	Encoder          string `json:"encoder"` // x264|nvenc|amf|qsv
	// DisplayMode: "fullscreen" | "windowed" | "borderless".
	DisplayMode string `json:"displayMode"`
	// GraphicsQuality (v0.27.0): "alta" (padrão) semeia um
	// cs2_video.txt de qualidade alta só na pasta isolada da
	// sessão de gravação; "como-esta" não mexe. Nunca toca nas
	// configurações pessoais do jogo. Ver graphics.go.
	GraphicsQuality string `json:"graphicsQuality"`
	Concat          bool   `json:"concat"` // gerar também vídeo único no batch
	// MirvPov: HUD POV de verdade via mirv_pov do fork aberto
	// WangChuDi/advancedfx (AGPL-3.0-only, DLL baixada no setup com
	// hash pinado, pasta separada tools/hlae-pov). Experimental,
	// desligado por padrão; só demo com -insecure. Ligado, substitui
	// o preset POV.
	MirvPov bool `json:"mirvPov"`
	// MirvPovVoiceOff: desliga o roteamento de voz do time do
	// mirv_pov (padrão do fork é "team": só a voz do time do
	// jogador no áudio gravado). Invertido para o padrão (campo
	// ausente em settings antigos) ser voz do time ligada.
	MirvPovVoiceOff bool `json:"mirvPovVoiceOff"`
	// VictimPov (v0.38.0, refeito na v0.39.0): depois de cada
	// clip, emenda um replay curto do POV de CADA vítima do
	// clip, na ordem das kills (2,5 s antes da morte + 1 s
	// depois), gravado na MESMA sessão do CS2 — o plano já
	// inclui os segmentos das vítimas logo depois do clip,
	// sem reabrir o jogo. Desligado por padrão; falha no POV
	// do inimigo nunca perde o clip principal. Ver victim.go.
	VictimPov bool `json:"victimPov"`
	// Efeitos visuais (v0.4.0), tudo desligado/padrão por default:
	// campo vazio/zero = comando nenhum, cfg e encode idênticos.
	Fov             int    `json:"fov"`             // 0 = padrão do jogo; senão graus (mirv_fov)
	Viewmodel       string `json:"viewmodel"`       // ""|compacto|classico|oculto
	KillfeedColorT  string `json:"killfeedColorT"`  // "" ou cor nomeada (mirv_deathmsg colors)
	KillfeedColorCT string `json:"killfeedColorCT"` // idem
	ElementColors   string `json:"elementColors"`   // preset smoke/trails/glow/teamid
	Dof             string `json:"dof"`             // ""|suave|forte
	Fog             string `json:"fog"`             // preset de fog/tint
	// SkyColor (v0.31.0): preset de cor de céu/nuvens via
	// mirv_sky do HLAE oficial ("" = céu do mapa, sem comando).
	SkyColor      string `json:"skyColor"`
	CameraCleanup bool   `json:"cameraCleanup"` // view_punch_decay + sem bob novo
	ColorGrade    string `json:"colorGrade"`    // preset FFmpeg eq no encode
	// MotionBlur (v0.11.0): fps de amostragem do sampler do
	// mirv_streams (0=desligado, 300/600/900). O clip sai no FPS
	// configurado; o custo de render multiplica ~amostragem/FPS.
	MotionBlur int `json:"motionBlur"`
	// Input overlay (v0.5.0): WASD+mouse do jogador queimados no
	// vídeo na pós-produção, a partir dos usercmds da demo.
	// Desligado por padrão; ligado, cada clip é re-encodado no mux
	// (sem stream-copy) e o concat continua stream-copy.
	InputOverlay         bool   `json:"inputOverlay"`
	InputOverlayPos      string `json:"inputOverlayPos"`      // ""|esquerda|sup-direita|sup-esquerda|personalizada
	InputOverlayX        int    `json:"inputOverlayX"`        // personalizada: 0..100 (% do espaço livre, 0=esq, 100=dir)
	InputOverlayY        int    `json:"inputOverlayY"`        // personalizada: 0..100 (0=topo, 100=base)
	InputOverlaySize     string `json:"inputOverlaySize"`     // ""|p|m|g
	InputOverlayOffsetMs int    `json:"inputOverlayOffsetMs"` // ajuste fino de sincronia (-500..500)
	// Skins (v0.6.0): troca o finish de arma/faca que já tem skin,
	// reescrevendo uma cópia temporária da demo. Desligado padrão.
	SkinSwap bool `json:"skinSwap"`
	// SkinSlots (v0.7.0): slots visuais arma/faca/luva, várias
	// trocas no mesmo render. Campos Skin* abaixo são o formato
	// antigo (uma skin só), migrados para SkinSlots ao carregar.
	SkinSlots    []SkinSlot `json:"skinSlots"`
	SkinName     string     `json:"skinName"`     // legado v0.6.0
	SkinDefIndex int        `json:"skinDefIndex"` // legado v0.6.0
	SkinPaint    int        `json:"skinPaint"`    // legado v0.6.0
	SkinSeed     int        `json:"skinSeed"`     // legado v0.6.0
	SkinWear     float64    `json:"skinWear"`     // legado v0.6.0
	// FACEIT (Fase A): nickname e API key client-side do próprio
	// usuário, guardados só nas settings locais. A chave nunca vai
	// para repo/log; sem chave embutida nossa.
	FaceitNickname    string `json:"faceitNickname"`
	FaceitAPIKey      string `json:"faceitApiKey"`
	FaceitDownloadDir string `json:"faceitDownloadDir"` // pasta monitorada ("" = ~/Downloads)
	// Edição automática por clip (v0.14.0) foi REMOVIDA da UI na
	// v0.27.0 a pedido do usuário (vídeo curto/vertical fora).
	// Campos legados ficam só para settings antigos carregarem;
	// normalizeSettings os limpa e o pipeline nunca roda. Os
	// campos de música continuam vivos: a Compilação os reusa.
	EditVertical     string  `json:"editVertical"`     // ""|crop|blur (9:16 1080x1920)
	EditIntro        bool    `json:"editIntro"`        // cartão inicial com o título
	EditOutro        bool    `json:"editOutro"`        // cartão final com o título
	EditTitle        string  `json:"editTitle"`        // nome do jogador/canal ("" = nome do jogador)
	EditCardSec      float64 `json:"editCardSec"`      // duração de cada cartão (s)
	EditMusicPath    string  `json:"editMusicPath"`    // arquivo de áudio do usuário ("" = sem música)
	EditMusicVolume  int     `json:"editMusicVolume"`  // volume da música em % (1..100)
	EditMusicDucking bool    `json:"editMusicDucking"` // abaixa a música sob o áudio do jogo
	EditKillTexts    bool    `json:"editKillTexts"`    // textos de kill sincronizados pelos ticks
	EditProgressBar  bool    `json:"editProgressBar"`  // barra de progresso esmeralda na base
	// Compilação 16:9 (v0.20.0): preferências da aba Compilação
	// (fragmovie longo de clips de várias partidas). A música e o
	// volume reusam EditMusicPath/EditMusicVolume/EditMusicDucking.
	CompTransition    string  `json:"compTransition"`    // corte|fade|blur|whip|zoom
	CompTransitionSec float64 `json:"compTransitionSec"` // duração da transição (s)
	CompTitle         string  `json:"compTitle"`         // texto estilizado (título/canal)
	CompTextPosition  string  `json:"compTextPosition"`  // legado (texto básico removido na v0.27.0)
	CompIntro         bool    `json:"compIntro"`         // legado (cartões removidos na v0.27.0)
	CompOutro         bool    `json:"compOutro"`         // legado
	// Preset de edição da compilação (v0.26.0): "desligado" = só
	// juntar; "limpo" = intro sobreposta + cortes; "fragmovie"
	// (padrão desde a v0.27.0) = intro + kill/corte na batida +
	// flash. "" em settings antigos migra para "fragmovie".
	// BeatBPM 0 = detectar.
	CompPreset       string  `json:"compPreset"`
	CompBeatBPM      float64 `json:"compBeatBpm"`
	CompBeatOffsetMs int     `json:"compBeatOffsetMs"`
	// Etapa 2 do fragmovie (v0.29.0): estilo da intro desenhada
	// ("classica" = a da v0.26.0, padrão; "minimalista";
	// "impacto"), speed ramp pré-kill no preset fragmovie e
	// cartão desenhado por clip (mapa/round). SpeedRamp/ClipCards
	// são tri-estado em texto ("ligado"|"desligado") para settings
	// antigos (campo ausente = "") migrarem para ligado sem
	// confundir com um desligado explícito do usuário.
	CompIntroStyle string `json:"compIntroStyle"`
	// SpeedRamp removido na v0.33.0 (o Yan testou e não gostou):
	// campo mantido só para settings antigos carregarem; a
	// normalização força "desligado" sempre.
	CompSpeedRamp string `json:"compSpeedRamp"`
	CompClipCards string `json:"compClipCards"`
	// Ordem dos clips (v0.33.0): "minha" (manual, padrão) ou
	// "musica" (reorganiza pela energia/drop, com prévia; a
	// ordem manual nunca é destruída).
	CompOrderMode string `json:"compOrderMode"`
	// Flash na kill (v0.33.0): intensidade do brilho sincronizado
	// à kill âncora — "desligado"|"suave"|"padrao"|"forte".
	CompKillFlash string `json:"compKillFlash"`
	// YouTube (v0.20.0): credenciais OAuth do PRÓPRIO usuário
	// (projeto dele no Google Cloud), só nas settings locais; o
	// refresh token fica em arquivo próprio 0600. Sem credencial
	// nossa embutida.
	YoutubeClientID     string `json:"youtubeClientId"`
	YoutubeClientSecret string `json:"youtubeClientSecret"`
	// RecordScreenCapture (v0.23.0): grava a tela durante a sessão
	// de render para o vídeo de apresentação (CS2 abrindo e
	// gravando sozinho) e gera timelapse + cópia do clip final numa
	// pasta de capturas local. Desligado por padrão; nada sai do PC
	// sozinho e falha na captura nunca derruba o render.
	RecordScreenCapture bool `json:"recordScreenCapture"`
}

// SkinSlot é uma troca de skin escolhida num slot visual
// ("arma" | "faca" | "luva"). Paint 0 = slot vazio.
type SkinSlot struct {
	Slot       string  `json:"slot"`
	Name       string  `json:"name"`       // rótulo do catálogo (exibição/log)
	WeaponName string  `json:"weaponName"` // ex.: "AK-47", "Butterfly Knife"
	Image      string  `json:"image"`      // URL da imagem no catálogo (runtime)
	DefIndex   int     `json:"defIndex"`
	Paint      int     `json:"paint"`
	Seed       int     `json:"seed"` // 0..1000
	Wear       float64 `json:"wear"` // 0..1
	// Stickers/Charm (v0.41.0, só slot "arma"): até 5 stickers
	// (posição = índice) e 1 charm, aplicados na mesma cópia da
	// demo. Vazios = comportamento de antes; settings antigos
	// sem os campos carregam com os dois vazios.
	Stickers []StickerChoice `json:"stickers"`
	Charm    CharmChoice     `json:"charm"`
}

// StickerChoice é um sticker escolhido p/ um slot da arma.
// ID 0 = slot vazio (mantém o da demo).
type StickerChoice struct {
	ID    int     `json:"id"`    // def_index do catálogo de stickers
	Name  string  `json:"name"`  // rótulo do catálogo (exibição/log)
	Image string  `json:"image"` // URL da imagem no catálogo (runtime)
	Wear  float64 `json:"wear"`  // 0..1 (0 = novo)
}

// CharmChoice é o charm escolhido p/ a arma. ID 0 = sem troca.
type CharmChoice struct {
	ID      int    `json:"id"`      // def_index do catálogo de keychains
	Name    string `json:"name"`    // rótulo do catálogo (exibição/log)
	Image   string `json:"image"`   // URL da imagem no catálogo (runtime)
	Pattern int    `json:"pattern"` // seed do charm
}

type ToolStatus struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
	Version   string `json:"version"`
	Detail    string `json:"detail"`
}

type SetupStatus struct {
	CS2      ToolStatus `json:"cs2"`
	HLAE     ToolStatus `json:"hlae"`
	FFmpeg   ToolStatus `json:"ffmpeg"`
	MirvPov  ToolStatus `json:"mirvPov"`
	DataDir  string     `json:"dataDir"`
	ToolsDir string     `json:"toolsDir"`
}

type AppState struct {
	Version  string         `json:"version"` // versão atual do app (aba Sobre)
	Library  []LibraryEntry `json:"library"`
	Settings Settings       `json:"settings"`
	Setup    SetupStatus    `json:"setup"`
	Jobs     []Job          `json:"jobs"`
}

type SequenceResult struct {
	Sequences     []sequences.Sequence `json:"sequences"`
	TotalSeconds  float64              `json:"totalSeconds"`
	PlayerName    string               `json:"playerName"`
	PlayerSteamID string               `json:"playerSteamId"`
}

type RenderRequest struct {
	DemoID         string             `json:"demoId"`
	PlayerSteamID  string             `json:"playerSteamId"`
	PlayerName     string             `json:"playerName"`
	PlayerEntityID int                `json:"playerEntityId"`
	Sequence       sequences.Sequence `json:"sequence"`
}

// ClipSelection é um clip escolhido com o jogador dono dele
// (v0.45.0): a seleção pode misturar vários jogadores da mesma
// demo, cada clip com a câmera travada no seu jogador.
type ClipSelection struct {
	PlayerSteamID  string             `json:"playerSteamId"`
	PlayerName     string             `json:"playerName"`
	PlayerEntityID int                `json:"playerEntityId"`
	Sequence       sequences.Sequence `json:"sequence"`
}

type BatchRenderRequest struct {
	DemoID string `json:"demoId"`
	// Campos de um jogador só (legado): Sequences sem Clips.
	PlayerSteamID  string               `json:"playerSteamId"`
	PlayerName     string               `json:"playerName"`
	PlayerEntityID int                  `json:"playerEntityId"`
	Sequences      []sequences.Sequence `json:"sequences"`
	// Clips (v0.45.0): seleção multi-jogador, na ordem escolhida.
	// Quando vem preenchido, manda sobre os campos legados.
	Clips  []ClipSelection `json:"clips"`
	Concat bool            `json:"concat"`
}

// clips normaliza o pedido: Clips quando presente, senão os
// campos legados de um jogador só. IDs de sequência repetidos
// entre jogadores (cada jogador gera seq-001, seq-002…) ganham
// sufixo para job/segmento/arquivo nunca colidirem.
func (req BatchRenderRequest) clips() []ClipSelection {
	clips := req.Clips
	if len(clips) == 0 {
		clips = make([]ClipSelection, len(req.Sequences))
		for i, seq := range req.Sequences {
			clips[i] = ClipSelection{
				PlayerSteamID: req.PlayerSteamID, PlayerName: req.PlayerName,
				PlayerEntityID: req.PlayerEntityID, Sequence: seq,
			}
		}
	}
	out := append([]ClipSelection{}, clips...)
	seen := map[string]int{}
	for i := range out {
		id := out[i].Sequence.ID
		seen[id]++
		if seen[id] > 1 {
			out[i].Sequence.ID = id + "-j" + strconv.Itoa(seen[id])
		}
	}
	return out
}

// playerNames junta os nicks distintos da seleção, na ordem.
func (req BatchRenderRequest) playerNames() string {
	seen := map[string]bool{}
	var names []string
	for _, c := range req.clips() {
		if c.PlayerName != "" && !seen[c.PlayerName] {
			seen[c.PlayerName] = true
			names = append(names, c.PlayerName)
		}
	}
	if len(names) == 0 {
		return req.PlayerName
	}
	out := names[0]
	for _, n := range names[1:] {
		out += " + " + n
	}
	return out
}

// multiPlayer diz se a seleção mistura jogadores.
func (req BatchRenderRequest) multiPlayer() bool {
	seen := map[string]bool{}
	for _, c := range req.clips() {
		seen[c.PlayerSteamID] = true
	}
	return len(seen) > 1
}

// SequenceFilter selects rounds / minimum kills when generating clips.
// Empty Rounds means all rounds.
type SequenceFilter struct {
	Rounds           []int `json:"rounds"`
	MinKillsPerRound int   `json:"minKillsPerRound"`
	MinKillsPerClip  int   `json:"minKillsPerClip"`
}

type Job struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Status    string   `json:"status"` // queued|preparing|recording|encoding|done|error|cancelled
	Progress  int      `json:"progress"`
	Output    string   `json:"output"`
	Error     string   `json:"error"`
	Logs      []string `json:"logs"`
	CreatedAt string   `json:"createdAt"`
	BatchID   string   `json:"batchId"`
	Index     int      `json:"index"` // 1-based position inside the batch
	Total     int      `json:"total"` // clips in the batch
}

// DownloadProgress is emitted as "setup:progress" during tool downloads.
type DownloadProgress struct {
	Tool           string  `json:"tool"`
	Downloaded     int64   `json:"downloaded"`
	Total          int64   `json:"total"` // -1/0 when the server does not report it
	Percent        float64 `json:"percent"`
	BytesPerSecond float64 `json:"bytesPerSecond"`
	Attempt        int     `json:"attempt"`
	MaxAttempts    int     `json:"maxAttempts"`
}
