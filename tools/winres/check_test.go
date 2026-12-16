package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkTiny builds an empty main package for windows/amd64 in a new folder,
// with syso beside it when it is not nil, and returns the exe's path. It
// uses the local toolchain only: no module is downloaded.
func linkTiny(t *testing.T, syso []byte) string {
	t.Helper()

	if testing.Short() {
		t.Skip("links an exe; skipped with -short")
	}

	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go command to link with: " + err.Error())
	}

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module tiny\n\ngo 1.27\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600))

	if syso != nil {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "rsrc_windows_amd64.syso"), syso, 0o600))
	}

	exe := filepath.Join(dir, "tiny.exe")
	cmd := exec.Command(goBin, "build", "-trimpath", "-ldflags", "-H=windowsgui", "-o", exe, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0",
		"GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off",
	)

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	return exe
}

// TestCheckALinkedExe writes the .syso from the checked-in icon and manifest,
// links it into a tiny exe as `task exe` does, and reads it back with
// -check.
func TestCheckALinkedExe(t *testing.T) {
	images, err := loadIcon(filepath.Join("..", "..", "packaging", "icon", "msct.ico"))
	require.NoError(t, err)

	manifest, err := os.ReadFile(filepath.Join("..", "..", "packaging", "windows", "msct.exe.manifest"))
	require.NoError(t, err)

	v, err := parseVersion("1.2.3")
	require.NoError(t, err)

	syso, err := buildSyso(images, v, manifest)
	require.NoError(t, err)

	rep, err := checkExe(linkTiny(t, syso))
	require.NoError(t, err)

	assert.Equal(t, "amd64", rep.machine)
	assert.Equal(t, "windows GUI", rep.subsystem)
	assert.Equal(t, []int{16, 24, 32, 48, 64, 128, 256}, rep.icons)
	assert.Equal(t, "1.2.3.0", rep.fixedVersion)
	assert.Contains(t, rep.strings, [2]string{"FileVersion", "1.2.3"})
	assert.Contains(t, rep.strings, [2]string{"OriginalFilename", "msct.exe"})
	assert.Equal(t, "PerMonitorV2", rep.dpiAwareness)
	assert.Equal(t, len(manifest), rep.manifest)
}

func TestCheckRefusesAnExeWithoutResources(t *testing.T) {
	_, err := checkExe(linkTiny(t, nil))

	var bad *ErrCheck
	assert.ErrorAs(t, err, &bad)
}

func TestCheckRefusesBadResources(t *testing.T) {
	images := imagesOf(t, 16, 32)
	v, err := parseVersion("0.9.0")
	require.NoError(t, err)

	group := resources(images, nil, nil)[2].data
	short := encodeVersion(v)
	binary.LittleEndian.PutUint16(short[0:], uint16(len(short)+4))

	for _, tc := range []struct {
		name   string
		leaves map[leafKey][]byte
		check  func(map[leafKey][]byte, *report) error
	}{
		{"no group icon", map[leafKey][]byte{{3, 1}: images[0].data}, checkIcon},
		{"a picture missing", map[leafKey][]byte{{14, 1}: group, {3, 1}: images[0].data}, checkIcon},
		{"a picture of the wrong size", map[leafKey][]byte{{14, 1}: group, {3, 1}: images[0].data, {3, 2}: images[0].data}, checkIcon},
		{"no version", map[leafKey][]byte{}, checkVersion},
		{"a version longer than its data", map[leafKey][]byte{{16, 1}: short}, checkVersion},
		{"no manifest", map[leafKey][]byte{}, checkManifest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check(tc.leaves, &report{})

			var bad *ErrCheck
			assert.ErrorAs(t, err, &bad)
		})
	}

	// A manifest that is not XML fails as itself.
	err = checkManifest(map[leafKey][]byte{{24, 1}: []byte("<assembly>")}, &report{})

	var badManifest *ErrBadManifest
	assert.ErrorAs(t, err, &badManifest)
}

func TestReadManifest(t *testing.T) {
	info, err := readManifest([]byte(testManifest))
	require.NoError(t, err)
	assert.Equal(t, "PerMonitorV2", info.dpiAwareness)

	for _, bad := range []string{"", "<other/>", "<assembly>", "not xml"} {
		t.Run(bad, func(t *testing.T) {
			_, err := readManifest([]byte(bad))

			var e *ErrBadManifest
			assert.ErrorAs(t, err, &e)
		})
	}
}

func TestReadDirWantsAscendingIDs(t *testing.T) {
	tree := make([]byte, 16+16)
	binary.LittleEndian.PutUint16(tree[14:], 2)
	binary.LittleEndian.PutUint32(tree[16:], 24)
	binary.LittleEndian.PutUint32(tree[24:], 3)

	_, err := readDir(tree, 0)

	var bad *ErrCheck
	assert.ErrorAs(t, err, &bad)

	_, err = readDir(tree[:20], 0)
	assert.ErrorAs(t, err, &bad)
}
