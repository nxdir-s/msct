// Command winres writes msct.exe's Windows resources and checks them in the
// linked exe. It is msct's own: nothing downloaded is run to build the exe.
//
//	GOOS=darwin go run ./tools/winres -ico OUT.ico PNG|DIR...
//	GOOS=darwin go run ./tools/winres -icon ICO|PNG|DIR -manifest FILE -version X.Y.Z -o OUT.syso
//	GOOS=darwin go run ./tools/winres -check EXE
//
// -ico writes a multi-size .ico from square PNGs of at most 256 px (files, or
// folders whose *.png are all taken), one picture per size, each stored as
// its PNG (Windows Vista and later read PNG entries at every size). `task ico`
// renders packaging/icon/msct.ico this way.
//
// -o writes a COFF object for amd64 with one .rsrc section: the icon's
// pictures as RT_ICON 1..n, the RT_GROUP_ICON 1 that lists them, the
// RT_VERSION 1 (a VS_VERSIONINFO for -version) and the RT_MANIFEST 1, all in
// language 0x0409. Saved as cmd/msct/rsrc_windows_amd64.syso, the Go linker
// takes it into msct.exe (`task exe`).
//
// -check opens a linked exe with debug/pe, walks its resource directory and
// prints the icon's sizes, the version strings and the manifest's DPI
// awareness. It fails when any of the three is missing or malformed.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
)

const usage = `usage:
  winres -ico OUT.ico PNG|DIR...
  winres -icon ICO|PNG|DIR -manifest FILE -version X.Y.Z -o OUT.syso
  winres -check EXE`

func main() {
	ico := flag.String("ico", "", "write a .ico from the PNG files or folders given as arguments")
	icon := flag.String("icon", "", "the icon to put in the .syso: a .ico, a PNG, or a folder of PNGs")
	manifest := flag.String("manifest", "", "the application manifest to put in the .syso")
	ver := flag.String("version", "", "the version for the version resource, 1 to 4 numbers")
	out := flag.String("o", "", "the .syso to write")
	check := flag.String("check", "", "check the resources of a linked exe")
	flag.Parse()

	var err error

	switch {
	case len(*ico) > 0 && flag.NArg() > 0 && len(*out) == 0 && len(*check) == 0:
		err = writeICO(*ico, flag.Args())
	case len(*out) > 0 && len(*icon) > 0 && len(*manifest) > 0 && len(*ver) > 0 && len(*ico) == 0 && len(*check) == 0 && flag.NArg() == 0:
		err = writeSyso(*out, *icon, *manifest, *ver)
	case len(*check) > 0 && len(*ico) == 0 && len(*out) == 0 && flag.NArg() == 0:
		var rep *report

		rep, err = checkExe(*check)
		if err == nil {
			fmt.Print(rep.text(*check))
		}
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	if err != nil {
		warn(err)
		os.Exit(1)
	}
}

// warn reports err on standard error, as the tool reports every error.
func warn(err error) {
	fmt.Fprintln(os.Stderr, "winres: "+err.Error())
}

// writeICO writes the .ico of the PNGs at paths to out.
func writeICO(out string, paths []string) error {
	images, err := readPNGs(paths)
	if err != nil {
		return err
	}

	if err := os.WriteFile(out, encodeICO(images), 0o644); err != nil {
		return &ErrWrite{out, err}
	}

	return nil
}

// writeSyso writes the .syso for the icon at icon, the manifest at manifest
// and the version text ver to out.
func writeSyso(out, icon, manifest, ver string) error {
	v, err := parseVersion(ver)
	if err != nil {
		return err
	}

	images, err := loadIcon(icon)
	if err != nil {
		return err
	}

	man, err := os.ReadFile(manifest)
	if err != nil {
		return &ErrRead{manifest, err}
	}

	if _, err := readManifest(man); err != nil {
		return err
	}

	syso, err := buildSyso(images, v, man)
	if err != nil {
		return err
	}

	if err := os.WriteFile(out, syso, 0o644); err != nil {
		return &ErrWrite{out, err}
	}

	return nil
}

// loadIcon reads the icon's pictures from a .ico file, a PNG, or a folder of
// PNGs.
func loadIcon(path string) ([]iconImage, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, &ErrRead{path, err}
	}

	if info.IsDir() {
		return readPNGs([]string{path})
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &ErrRead{path, err}
	}

	if bytes.HasPrefix(data, []byte(pngMagic)) {
		return readPNGs([]string{path})
	}

	return decodeICO(path, data)
}
