// genicon gera o recurso Windows (.syso) com o ícone do app, o
// manifesto e as informações de versão, para o linker do Go embutir
// no executável. Sem isso o .exe sai sem ícone (barra de tarefas e
// Explorer mostram o ícone genérico), porque o build oficial usa
// `go build` direto em vez do `wails build`.
//
// Uso (a partir da raiz do projeto, via build.sh):
//
//	go run ./app/tools/genicon <versão> <icon.ico> <saída.syso>
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "genicon:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("uso: genicon <versão> <icon.ico> <saída.syso>")
	}
	ver, icoPath, outPath := args[0], args[1], args[2]

	parts := strings.Split(ver, ".")
	if len(parts) != 3 {
		return fmt.Errorf("versão inválida: %q", ver)
	}
	var v [4]uint16
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return fmt.Errorf("versão inválida: %q", ver)
		}
		v[i] = uint16(n)
	}

	f, err := os.Open(icoPath)
	if err != nil {
		return err
	}
	defer f.Close()
	icon, err := winres.LoadICO(f)
	if err != nil {
		return fmt.Errorf("carregar %s: %w", icoPath, err)
	}

	rs := &winres.ResourceSet{}
	if err := rs.SetIcon(winres.ID(1), icon); err != nil {
		return err
	}
	rs.SetManifest(winres.AppManifest{
		Identity: winres.AssemblyIdentity{
			Name:    "com.wails.cs2-clipei",
			Version: v,
		},
		Description:          "Clips locais a partir de demos do CS2",
		Compatibility:        winres.Win10AndAbove,
		DPIAwareness:         winres.DPIPerMonitorV2,
		UseCommonControlsV6:  true,
		LongPathAware:        true,
	})
	vi := version.Info{FileVersion: v, ProductVersion: v}
	vi.Set(0x0409, "CompanyName", "cs2-clipei")
	vi.Set(0x0409, "FileDescription", "cs2-clipei")
	vi.Set(0x0409, "LegalCopyright", "Copyright 2026 yanwend11")
	vi.Set(0x0409, "ProductName", "cs2-clipei")
	vi.Set(0x0409, "Comments", "Clips locais a partir de demos do CS2")
	vi.SetProductVersion(ver + ".0")
	vi.SetFileVersion(ver + ".0")
	rs.SetVersionInfo(vi)

	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer out.Close()
	if err := rs.WriteObject(out, winres.ArchAMD64); err != nil {
		return err
	}
	return out.Close()
}
