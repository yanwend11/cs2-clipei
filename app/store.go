package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type store struct {
	dir      string
	library  []LibraryEntry
	settings Settings
}

func dataDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "cs2-clipei")
}

func toolsDir() string {
	// Large downloaded tools go to the local (non-roaming) app data on
	// Windows when available.
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "cs2-clipei", "tools")
	}
	return filepath.Join(dataDir(), "tools")
}

func defaultOutputDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Videos", "cs2-clipei")
}

func loadStore() *store {
	s := &store{dir: dataDir(), library: []LibraryEntry{}}
	s.settings = defaultSettings()
	_ = os.MkdirAll(s.dir, 0o755)
	if b, err := os.ReadFile(filepath.Join(s.dir, "library.json")); err == nil {
		_ = json.Unmarshal(b, &s.library)
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, "settings.json")); err == nil {
		_ = json.Unmarshal(b, &s.settings)
	}
	s.settings = normalizeSettings(s.settings)
	if s.library == nil {
		s.library = []LibraryEntry{}
	}
	return s
}

func (s *store) saveLibrary() error {
	return writeJSON(filepath.Join(s.dir, "library.json"), s.library)
}

func (s *store) saveSettings() error {
	return writeJSON(filepath.Join(s.dir, "settings.json"), s.settings)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func defaultSettings() Settings {
	return Settings{
		OutputDir: defaultOutputDir(), Pre: 5, Post: 3, MultiGap: 8, MergeGap: 2,
		HudPreset: "pov", Killfeed: true, Xray: false,
		Width: 1920, Height: 1080, FPS: 60, Quality: "equilibrada", Encoder: "x264", DisplayMode: "fullscreen",
		Concat: true, InputOverlayX: 85, InputOverlayY: 85, GraphicsQuality: "alta",
		EditCardSec: 1.2, EditMusicVolume: 18,
		CompTransition: "fade", CompTransitionSec: 0.4, CompTextPosition: "nenhum", CompPreset: "fragmovie",
		CompIntroStyle: "classica", CompSpeedRamp: "desligado", CompClipCards: "ligado",
		CompOrderMode: "minha", CompKillFlash: "padrao",
	}
}

// normalizeSettings fills defaults for zero/invalid values (old
// settings.json files predate the video/HUD fields).
func normalizeSettings(s Settings) Settings {
	d := defaultSettings()
	if s.Pre <= 0 {
		s.Pre = d.Pre
	}
	if s.Post <= 0 {
		s.Post = d.Post
	}
	if s.MultiGap <= 0 {
		s.MultiGap = d.MultiGap
	}
	if s.MergeGap < 0 {
		s.MergeGap = d.MergeGap
	}
	if s.OutputDir == "" {
		s.OutputDir = d.OutputDir
	}
	switch s.HudPreset {
	case "pov", "clean", "none":
	default:
		s.HudPreset = d.HudPreset
	}
	if s.Width < 320 || s.Width > 7680 {
		s.Width = d.Width
	}
	if s.Height < 240 || s.Height > 4320 {
		s.Height = d.Height
	}
	// H.264/yuv420p needs even dimensions (custom resolutions too).
	s.Width -= s.Width % 2
	s.Height -= s.Height % 2
	// Resolução de saída (v0.25.0). Settings antigos não têm o
	// campo: quem gravava abaixo de 1080 de altura (ex. 1280x960,
	// a resolução de jogo 4:3) migra para saída 1920x1080 — era
	// exatamente a confusão que fazia o YouTube entregar só 720p
	// (ele classifica pela altura: 960 -> 720p). Quem já gravava
	// em 1080+ fica com "mesma", sem mudança nenhuma. A escolha
	// fica visível e editável em Configurações → Vídeo e HUD.
	switch s.OutputResolution {
	case "mesma", "1920x1080", "2560x1440", "3840x2160":
	case "":
		if s.Height < 1080 {
			s.OutputResolution = "1920x1080"
		} else {
			s.OutputResolution = "mesma"
		}
	default:
		s.OutputResolution = "mesma"
	}
	switch s.OutputFit {
	case "barras", "esticar", "crop":
	default:
		s.OutputFit = "barras"
	}
	switch s.DisplayMode {
	case "fullscreen", "windowed", "borderless":
	default:
		s.DisplayMode = d.DisplayMode
	}
	switch s.GraphicsQuality {
	case "alta", "como-esta":
	default:
		// Settings antigos: o pedido é gravar em alta sem mexer
		// nas configs de jogar — padrão "alta", desligável na UI.
		s.GraphicsQuality = "alta"
	}
	switch s.FPS {
	case 30, 60, 120, 240:
	default:
		s.FPS = d.FPS
	}
	switch s.Quality {
	case "leve", "equilibrada", "alta", "maxima":
	default:
		s.Quality = d.Quality
	}
	switch s.Encoder {
	case "x264", "nvenc", "amf", "qsv":
	default:
		s.Encoder = d.Encoder
	}
	// Efeitos visuais: valor fora da lista vira desligado (nunca
	// extrapolar comando a partir de settings editado à mão).
	if s.Fov < 60 || s.Fov > 130 {
		s.Fov = 0
	}
	switch s.Viewmodel {
	case "", "compacto", "classico", "oculto":
	default:
		s.Viewmodel = ""
	}
	if !namedColors[s.KillfeedColorT] {
		s.KillfeedColorT = ""
	}
	if !namedColors[s.KillfeedColorCT] {
		s.KillfeedColorCT = ""
	}
	if _, ok := elementColorPresets[s.ElementColors]; !ok {
		s.ElementColors = ""
	}
	switch s.Dof {
	case "", "suave", "forte":
	default:
		s.Dof = ""
	}
	if _, ok := fogPresets[s.Fog]; !ok {
		s.Fog = ""
	}
	if _, ok := skyPresets[s.SkyColor]; !ok {
		s.SkyColor = ""
	}
	switch s.MotionBlur {
	case 0, 300, 600, 900:
	default:
		s.MotionBlur = 0
	}
	switch s.ColorGrade {
	case "", "vivido", "cinema", "frio", "quente", "pb":
	default:
		s.ColorGrade = ""
	}
	switch s.InputOverlayPos {
	case "", "direita", "esquerda", "sup-direita", "sup-esquerda", "personalizada":
	default:
		s.InputOverlayPos = ""
	}
	if s.InputOverlayX < 0 {
		s.InputOverlayX = 0
	}
	if s.InputOverlayX > 100 {
		s.InputOverlayX = 100
	}
	if s.InputOverlayY < 0 {
		s.InputOverlayY = 0
	}
	if s.InputOverlayY > 100 {
		s.InputOverlayY = 100
	}
	switch s.InputOverlaySize {
	case "", "p", "m", "g":
	default:
		s.InputOverlaySize = ""
	}
	if s.InputOverlayOffsetMs < -500 {
		s.InputOverlayOffsetMs = -500
	}
	if s.InputOverlayOffsetMs > 500 {
		s.InputOverlayOffsetMs = 500
	}
	if s.SkinDefIndex < 0 || s.SkinDefIndex > 10000 {
		s.SkinDefIndex = 0
	}
	if s.SkinPaint < 0 || s.SkinPaint > 100000 {
		s.SkinPaint = 0
	}
	if s.SkinSeed < 0 {
		s.SkinSeed = 0
	}
	if s.SkinSeed > 1000 {
		s.SkinSeed = 1000
	}
	if s.SkinWear < 0 {
		s.SkinWear = 0
	}
	if s.SkinWear > 1 {
		s.SkinWear = 1
	}
	if len(s.SkinName) > 120 {
		s.SkinName = s.SkinName[:120]
	}
	// Slots de skin (v0.7.0): migra o formato antigo (uma skin)
	// para o slot correspondente e valida cada slot.
	if len(s.SkinSlots) == 0 && s.SkinDefIndex > 0 && s.SkinPaint > 0 {
		s.SkinSlots = []SkinSlot{{
			Slot: skinSlotOf(s.SkinDefIndex), Name: s.SkinName,
			DefIndex: s.SkinDefIndex, Paint: s.SkinPaint,
			Seed: s.SkinSeed, Wear: s.SkinWear,
		}}
	}
	seenSlot := map[string]bool{}
	slots := s.SkinSlots[:0]
	for _, sl := range s.SkinSlots {
		switch sl.Slot {
		case "arma", "faca", "luva":
		default:
			sl.Slot = skinSlotOf(sl.DefIndex)
		}
		if seenSlot[skinSlotKey(sl)] {
			continue
		}
		seenSlot[skinSlotKey(sl)] = true
		if sl.DefIndex < 0 || sl.DefIndex > 10000 {
			sl.DefIndex = 0
		}
		if sl.Paint < 0 || sl.Paint > 100000 {
			sl.Paint = 0
		}
		if sl.Seed < 0 {
			sl.Seed = 0
		}
		if sl.Seed > 1000 {
			sl.Seed = 1000
		}
		if sl.Wear < 0 {
			sl.Wear = 0
		}
		if sl.Wear > 1 {
			sl.Wear = 1
		}
		if len(sl.Name) > 120 {
			sl.Name = sl.Name[:120]
		}
		if len(sl.WeaponName) > 60 {
			sl.WeaponName = sl.WeaponName[:60]
		}
		if len(sl.Image) > 500 {
			sl.Image = ""
		}
		// Stickers/charm (v0.41.0): só arma tem; valida e corta
		// em 5 slots. Settings antigos vêm sem os campos (vazios).
		if sl.Slot != "arma" {
			sl.Stickers = nil
			sl.Charm = CharmChoice{}
		} else {
			if len(sl.Stickers) > 5 {
				sl.Stickers = sl.Stickers[:5]
			}
			for i := range sl.Stickers {
				st := &sl.Stickers[i]
				if st.ID < 0 || st.ID > 1000000 {
					*st = StickerChoice{}
					continue
				}
				if st.Wear < 0 {
					st.Wear = 0
				}
				if st.Wear > 1 {
					st.Wear = 1
				}
				if len(st.Name) > 120 {
					st.Name = st.Name[:120]
				}
				if len(st.Image) > 500 {
					st.Image = ""
				}
			}
			if sl.Charm.ID < 0 || sl.Charm.ID > 1000000 {
				sl.Charm = CharmChoice{}
			}
			if sl.Charm.Pattern < 0 {
				sl.Charm.Pattern = 0
			}
			if sl.Charm.Pattern > 10000000 {
				sl.Charm.Pattern = 10000000
			}
			if len(sl.Charm.Name) > 120 {
				sl.Charm.Name = sl.Charm.Name[:120]
			}
			if len(sl.Charm.Image) > 500 {
				sl.Charm.Image = ""
			}
		}
		slots = append(slots, sl)
	}
	s.SkinSlots = slots
	// Edição automática por clip removida na v0.27.0: settings
	// antigos com vertical/intro/outro/textos ligados são limpos
	// aqui, para nunca gerar arquivo -vertical/-editado nem
	// cartão de texto básico de novo. Música fica (Compilação).
	s.EditVertical = ""
	s.EditIntro = false
	s.EditOutro = false
	s.EditKillTexts = false
	s.EditProgressBar = false
	if len(s.EditTitle) > 80 {
		s.EditTitle = s.EditTitle[:80]
	}
	if s.EditCardSec <= 0 {
		s.EditCardSec = d.EditCardSec
	}
	if s.EditCardSec < 0.6 {
		s.EditCardSec = 0.6
	}
	if s.EditCardSec > 3 {
		s.EditCardSec = 3
	}
	if len(s.EditMusicPath) > 1024 {
		s.EditMusicPath = ""
	}
	if s.EditMusicVolume <= 0 {
		s.EditMusicVolume = d.EditMusicVolume
	}
	if s.EditMusicVolume > 100 {
		s.EditMusicVolume = 100
	}
	// Compilação 16:9: valor fora da lista vira o padrão.
	switch s.CompTransition {
	case "corte", "fade", "blur", "whip", "zoom":
	default:
		s.CompTransition = d.CompTransition
	}
	switch s.CompIntroStyle {
	case "classica", "minimalista", "impacto", "neon", "cinematografico", "tipografia":
	default:
		s.CompIntroStyle = d.CompIntroStyle
	}
	// Speed ramp removido na v0.33.0: força desligado mesmo em
	// settings antigos que o tinham ligado.
	s.CompSpeedRamp = "desligado"
	switch s.CompOrderMode {
	case "minha", "musica":
	default:
		s.CompOrderMode = d.CompOrderMode
	}
	switch s.CompKillFlash {
	case "desligado", "suave", "padrao", "forte":
	default:
		s.CompKillFlash = d.CompKillFlash
	}
	switch s.CompClipCards {
	case "ligado", "desligado":
	default:
		s.CompClipCards = d.CompClipCards
	}
	if s.CompTransitionSec <= 0 {
		s.CompTransitionSec = d.CompTransitionSec
	}
	if s.CompTransitionSec < 0.1 {
		s.CompTransitionSec = 0.1
	}
	if s.CompTransitionSec > 2 {
		s.CompTransitionSec = 2
	}
	// Texto/cartões básicos da compilação removidos na v0.27.0:
	// a única intro é a desenhada sobreposta (preset limpo/
	// fragmovie). Settings antigos são limpos na migração.
	s.CompTextPosition = "nenhum"
	s.CompIntro = false
	s.CompOutro = false
	if len(s.CompTitle) > 80 {
		s.CompTitle = s.CompTitle[:80]
	}
	switch s.CompPreset {
	case "desligado", "limpo", "fragmovie":
	case "":
		// Settings de antes da v0.27.0: o padrão era desligado e
		// a compilação saía com texto básico duplicado. Migra
		// para fragmovie (intro desenhada + sincronia).
		s.CompPreset = "fragmovie"
	default:
		s.CompPreset = "fragmovie"
	}
	if s.CompBeatBPM < 0 || s.CompBeatBPM > 300 {
		s.CompBeatBPM = 0
	}
	if s.CompBeatOffsetMs < -2000 {
		s.CompBeatOffsetMs = -2000
	}
	if s.CompBeatOffsetMs > 2000 {
		s.CompBeatOffsetMs = 2000
	}
	if len(s.YoutubeClientID) > 200 {
		s.YoutubeClientID = ""
	}
	if len(s.YoutubeClientSecret) > 200 {
		s.YoutubeClientSecret = ""
	}
	return s
}
