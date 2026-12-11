//go:build !windows

package main

import (
	"fmt"
	"image"
)

// Fora do Windows não há janela do app para fotografar (o app
// entregue é Windows); o modo captura avisa em vez de fingir.
func captureAppWindow() (image.Image, error) {
	return nil, fmt.Errorf("modo captura disponível no app Windows")
}
