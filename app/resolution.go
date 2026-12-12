package main

import "fmt"

// Resolução de gravação x resolução de saída (v0.25.0).
//
// Até a v0.24.0 havia UMA resolução (Settings.Width/Height): ela era
// ao mesmo tempo o -w/-h de abertura do CS2, o tamanho da gravação
// do HLAE e o tamanho do MP4 final, sem nenhuma escala no encode.
// Quem joga em 1280x960 (4:3) e configurava isso achando que era só
// "a resolução do jogo" recebia clips 1280x960 — e o YouTube
// classifica o vídeo pela ALTURA, então 960 vira no máximo 720p.
//
// Agora são duas coisas separadas:
//   - Width/Height: resolução de GRAVAÇÃO (como o CS2 abre para
//     gravar; pode ser a que o jogador usa, ex. 1280x960);
//   - OutputResolution: resolução de SAÍDA do vídeo final
//     ("mesma" | "1920x1080" | "2560x1440" | "3840x2160"), obtida
//     com upscale lanczos no encode da gravação (um encode só, sem
//     recomprimir depois);
//   - OutputFit: quando os aspectos diferem (4:3 -> 16:9), como
//     enquadrar: "barras" (barras laterais pretas, sem distorcer nem
//     cortar — padrão), "esticar" (preenche 16:9 distorcendo, estilo
//     stretched) ou "crop" (preenche cortando topo/base).

// outputSize devolve as dimensões do vídeo final. Valor vazio ou
// desconhecido (settings montado à mão/teste, sem normalize) cai
// para a própria resolução de gravação — nunca inventa upscale.
func outputSize(s Settings) (int, int) {
	switch s.OutputResolution {
	case "1920x1080":
		return 1920, 1080
	case "2560x1440":
		return 2560, 1440
	case "3840x2160":
		return 3840, 2160
	default: // "mesma" ou legado
		return s.Width, s.Height
	}
}

// outputScaleFilter é o filtro FFmpeg que leva o frame gravado
// (Width x Height) para a resolução de saída, ou "" quando já são
// iguais (encode idêntico ao de antes, sem custo extra).
func outputScaleFilter(s Settings) string {
	ow, oh := outputSize(s)
	if ow <= 0 || oh <= 0 || (ow == s.Width && oh == s.Height) {
		return ""
	}
	// Mesmo aspecto (ex.: 1280x720 -> 1920x1080): escala simples,
	// o enquadramento não muda nada.
	if s.Width*oh == s.Height*ow {
		return fmt.Sprintf("scale=%d:%d:flags=lanczos,setsar=1", ow, oh)
	}
	switch s.OutputFit {
	case "esticar":
		return fmt.Sprintf("scale=%d:%d:flags=lanczos,setsar=1", ow, oh)
	case "crop":
		return fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase:flags=lanczos,crop=%d:%d,setsar=1", ow, oh, ow, oh)
	default: // "barras"
		return fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black,setsar=1", ow, oh, ow, oh)
	}
}

// recordingEncoderPreset é o preset FFmpeg da GRAVAÇÃO (HLAE e
// fallback TGA): aplica a escala para a resolução de saída já no
// encode frame a frame, então o clip nasce no tamanho final com um
// encode só. O encoderPreset comum (concat/overlay, sobre clips já
// no tamanho final) continua sem escala.
func recordingEncoderPreset(s Settings) string {
	crf := map[string]int{"leve": 23, "equilibrada": 18, "alta": 16, "maxima": 14}[s.Quality]
	if crf == 0 {
		crf = 18
	}
	// Cor antes da escala: eq/colorbalance é por pixel, rodar no
	// frame menor da gravação é mais barato e o resultado é o mesmo.
	vf := "format=yuv420p," + colorParamsFilter
	if sc := outputScaleFilter(s); sc != "" {
		vf = sc + "," + vf
	}
	if g := colorGradeFilter(s); g != "" {
		vf = g + "," + vf
	}
	return "-vf " + vf + " " + encoderCodecArgs(s)
}
