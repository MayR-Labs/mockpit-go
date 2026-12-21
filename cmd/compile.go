package cmd

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/bundle"
	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

// EmbeddedPaths are the config files bundled into this executable by
// `mockpit compile` (empty for a normal mockpit)
var EmbeddedPaths []string

// loadEmbedded finds a bundled mock. When there is one, running the
// executable with no command (or only flags) means `run` with the bundled
// files and flags; flags given on the command line come last, so they win.
func loadEmbedded() error {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	payload, err := bundle.Find(exe)
	if err != nil || payload == nil {
		return err
	}
	m, _, err := bundle.Extract(payload)
	if err != nil {
		return err
	}
	EmbeddedPaths = m.Files
	if len(os.Args) == 1 || strings.HasPrefix(os.Args[1], "-") && os.Args[1] != "--help" && os.Args[1] != "-h" && os.Args[1] != "--version" {
		os.Args = append(append([]string{os.Args[0], "run"}, m.Args...), os.Args[1:]...)
	}
	return nil
}

// embeddedDB is where a compiled mock keeps its database: .mockpit/ in the
// working directory (or $MOCKPIT_DATA_DIR)
func embeddedDB() string {
	dir := os.Getenv("MOCKPIT_DATA_DIR")
	if dir == "" {
		dir = ".mockpit"
	}
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, config.HistoryFile)
}

var (
	compileOut      string
	compileTarget   string
	compileBase     string
	compileBaseDir  string
	compileAll      bool
	compileWritable bool
	compilePrune    int
	compilePort     int
	compileHost     string
	compileNoHist   bool
	compileQuiet    bool
)

// releaseTargets are the platforms each release ships a binary for
var releaseTargets = [][2]string{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "amd64"}, {"darwin", "arm64"}, {"windows", "amd64"}}

var compileCmd = &cobra.Command{
	Use:   "compile [file...]",
	Short: "Build one executable that serves this mock, with nothing else installed",
	Long: `Bundles the config files, their includes and the data folder into a copy
of mockpit. Run the result with no arguments to serve the mock; flags such as
--port, --db or --tls-domain still work and override the baked ones.

The bundled mock is read-only by default (the console can't change it; use
--writable to allow edits, which are lost when the binary is replaced). Its
database goes to .mockpit/db.sqlite in the working directory, or
$MOCKPIT_DATA_DIR, or --db / $MOCKPIT_DATABASE_URL.

--target builds for another platform (linux/amd64, linux/arm64,
darwin/amd64, darwin/arm64, windows/amd64): mockpit downloads that
platform's release of this version from GitHub and checks it against the
release's checksums.txt, or uses --base.

--all builds for every one of those platforms and writes one zip holding the
executables (<name>-<os>-<arch>) and a SHA256SUMS file. --base-dir takes the
base binaries (mockpit-<os>-<arch>) from a folder instead of downloading them.

macOS binaries are signed again with codesign, so build them on a Mac (or
run "codesign -f -s - <file>" on one afterwards).

The bundle is not encrypted: anyone with the file can read the config.
Keep secrets in environment variables, not in the config.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		set, err := config.Load(args)
		if err != nil {
			return err
		}
		if _, err := mock.New(set); err != nil {
			return err
		}
		files, names, err := collect(set)
		if err != nil {
			return err
		}
		var runArgs []string
		if !compileWritable {
			runArgs = append(runArgs, "--read-only")
		}
		if compilePrune > 0 {
			runArgs = append(runArgs, "--auto-prune", strconv.Itoa(compilePrune))
		}
		if cmd.Flags().Changed("port") {
			runArgs = append(runArgs, "--port", strconv.Itoa(compilePort))
		}
		if compileHost != "" {
			runArgs = append(runArgs, "--host", compileHost)
		}
		if compileNoHist {
			runArgs = append(runArgs, "--no-history")
		}
		if compileQuiet {
			runArgs = append(runArgs, "--quiet")
		}
		payload, err := bundle.Zip(files, bundle.Manifest{Files: names, Args: runArgs})
		if err != nil {
			return err
		}
		name := appName(set)
		if compileAll {
			return compileEvery(name, payload, len(files), runArgs)
		}
		goos, goarch := runtime.GOOS, runtime.GOARCH
		if compileTarget != "" {
			p := strings.SplitN(compileTarget, "/", 2)
			if len(p) != 2 {
				return fmt.Errorf("--target is os/arch, e.g. linux/amd64")
			}
			goos, goarch = p[0], p[1]
		}
		out, err := buildFor(goos, goarch, payload)
		if err != nil {
			return err
		}
		dst := compileOut
		if dst == "" {
			dst = name
			if goos == "windows" {
				dst += ".exe"
			}
		}
		if err := os.WriteFile(dst, out, 0o755); err != nil {
			return err
		}
		success("Built %s (%s/%s, %s) with %d file(s)", dst, goos, goarch, size(len(out)), len(files))
		if len(runArgs) > 0 {
			plain("   Baked flags  %s", utils.Colorize(utils.ColorGray, strings.Join(runArgs, " ")))
		}
		plain("   Run it       %s", utils.Colorize(utils.ColorCyan, "./"+filepath.Base(dst)))
		return nil
	},
}

// appName names the executable after the config file, or after its folder
// when the file is plain mockpit.yaml
func appName(set *config.Set) string {
	name := strings.TrimSuffix(filepath.Base(set.Docs[0].Path), filepath.Ext(set.Docs[0].Path))
	if name == "mockpit" {
		abs, _ := filepath.Abs(set.Dir)
		name = filepath.Base(abs)
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "mockpit-app"
	}
	return name
}

// buildFor joins the payload to a platform's base binary. A macOS result
// is signed again when this machine can (codesign needs a Mac).
func buildFor(goos, goarch string, payload []byte) ([]byte, error) {
	base, err := baseBinary(goos, goarch)
	if err != nil {
		return nil, err
	}
	out, isMachO, err := bundle.Build(base, payload)
	if err != nil || !isMachO {
		return out, err
	}
	if runtime.GOOS != "darwin" {
		warn("the %s/%s build is a macOS binary: sign it on a Mac before running it: codesign -f -s - <file>", goos, goarch)
		return out, nil
	}
	tmp, err := os.CreateTemp("", "mockpit-sign-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(out)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if b, err := exec.Command("codesign", "-f", "-s", "-", tmp.Name()).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("codesign: %v: %s", err, b)
	}
	return os.ReadFile(tmp.Name())
}

// compileEvery builds the mock for every release platform and writes one
// zip: <name>-<os>-<arch>[.exe] for each, and SHA256SUMS
func compileEvery(name string, payload []byte, nFiles int, runArgs []string) error {
	if compileTarget != "" || compileBase != "" {
		return fmt.Errorf("--all builds every platform: use --base-dir rather than --target or --base")
	}
	dst := compileOut
	if dst == "" {
		dst = name + ".zip"
	}
	if !strings.HasSuffix(strings.ToLower(dst), ".zip") {
		return fmt.Errorf("with --all, -o names the zip to write, e.g. %s.zip", name)
	}
	type result struct {
		file string
		data []byte
		err  error
	}
	results := make([]result, len(releaseTargets))
	var wg sync.WaitGroup
	for i, t := range releaseTargets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			file := fmt.Sprintf("%s-%s-%s", name, t[0], t[1])
			if t[0] == "windows" {
				file += ".exe"
			}
			data, err := buildFor(t[0], t[1], payload)
			if err != nil {
				err = fmt.Errorf("%s/%s: %w", t[0], t[1], err)
			}
			results[i] = result{file, data, err}
		}()
	}
	wg.Wait()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(file string, mode os.FileMode, data []byte) error {
		h := &zip.FileHeader{Name: file, Method: zip.Deflate, Modified: time.Now()}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	var sums strings.Builder
	for _, r := range results {
		if r.err != nil {
			return r.err
		}
		if err := add(r.file, 0o755, r.data); err != nil {
			return err
		}
		sum := sha256.Sum256(r.data)
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(sum[:]), r.file)
	}
	if err := add("SHA256SUMS", 0o644, []byte(sums.String())); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := os.WriteFile(dst, buf.Bytes(), 0o644); err != nil {
		return err
	}
	success("Built %s (%s): %d platforms, %d file(s) each", dst, size(buf.Len()), len(results), nFiles)
	for _, r := range results {
		plain("   %8s  %s", size(len(r.data)), r.file)
	}
	plain("   %8s  SHA256SUMS", "")
	if len(runArgs) > 0 {
		plain("   Baked flags  %s", utils.Colorize(utils.ColorGray, strings.Join(runArgs, " ")))
	}
	plain("   Check them   %s", utils.Colorize(utils.ColorCyan, "unzip "+filepath.Base(dst)+" && shasum -a 256 -c SHA256SUMS"))
	return nil
}

// collect lists every file the mock needs, relative to the first file's folder
func collect(set *config.Set) (map[string]string, []string, error) {
	files := map[string]string{}
	var names []string
	root, _ := filepath.Abs(set.Dir)
	add := func(p string) error {
		abs, _ := filepath.Abs(p)
		rel, err := filepath.Rel(root, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("%s is outside %s: compile from a folder that holds every file", p, set.Dir)
		}
		files[abs] = filepath.ToSlash(rel)
		return nil
	}
	for _, d := range set.Docs {
		if err := add(d.Path); err != nil {
			return nil, nil, err
		}
		abs, _ := filepath.Abs(d.Path)
		names = append(names, files[abs])
	}
	// only the named files are passed to run; includes are found again from them
	names = names[:max(1, countTop(set))]
	data := set.DataDir()
	err := filepath.WalkDir(data, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		return add(p)
	})
	return files, names, err
}

// countTop is how many files were named (the rest came from include)
func countTop(set *config.Set) int {
	included := map[string]bool{}
	for _, d := range set.Docs {
		for _, inc := range d.File.Include {
			m, _ := filepath.Glob(filepath.Join(filepath.Dir(d.Path), inc))
			for _, x := range m {
				a, _ := filepath.Abs(x)
				included[a] = true
			}
		}
	}
	n := 0
	for _, d := range set.Docs {
		if a, _ := filepath.Abs(d.Path); !included[a] {
			n++
		}
	}
	return n
}

// baseBinary finds mockpit for a platform: --base, a file in --base-dir,
// this executable, or the release download (checked against its checksums)
func baseBinary(goos, goarch string) ([]byte, error) {
	if compileBase != "" {
		return os.ReadFile(compileBase)
	}
	name := fmt.Sprintf("mockpit-%s-%s", goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	own := goos == runtime.GOOS && goarch == runtime.GOARCH
	if compileBaseDir != "" {
		b, err := os.ReadFile(filepath.Join(compileBaseDir, name))
		if os.IsNotExist(err) && own {
			return ownBinary()
		}
		return b, err
	}
	if own {
		return ownBinary()
	}
	if strings.Contains(Version, "dev") {
		return nil, fmt.Errorf("a development build can't download release binaries: pass --base <mockpit binary for %s/%s>, or --base-dir", goos, goarch)
	}
	url := fmt.Sprintf("https://github.com/MayR-Labs/mockpit-go/releases/download/%s/", Version)
	info("Downloading %s", url+name)
	b, err := download(url + name)
	if err != nil {
		return nil, fmt.Errorf("%w (pass --base or --base-dir to use local binaries)", err)
	}
	sums, err := download(url + "checksums.txt")
	if err != nil {
		return nil, fmt.Errorf("can't check %s against the release: %w", name, err)
	}
	sum := sha256.Sum256(b)
	if !checksumListed(string(sums), name, hex.EncodeToString(sum[:])) {
		return nil, fmt.Errorf("%s doesn't match the release's checksums.txt: not using it", name)
	}
	return b, nil
}

func ownBinary() ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if len(EmbeddedPaths) > 0 {
		return nil, fmt.Errorf("this executable already holds a mock: compile with mockpit itself")
	}
	return os.ReadFile(exe)
}

// checksumListed says whether a sha256sum-style list gives file this hash
func checksumListed(list, file, hash string) bool {
	for _, line := range strings.Split(list, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == file {
			return strings.EqualFold(f[0], hash)
		}
	}
	return false
}

func download(url string) ([]byte, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 256<<20))
}

func size(n int) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

func init() {
	compileCmd.Flags().StringVarP(&compileOut, "output", "o", "", "executable to write, or with --all the zip (default: named after the config file or folder)")
	compileCmd.Flags().StringVar(&compileTarget, "target", "", "os/arch to build for (default: this machine)")
	compileCmd.Flags().StringVar(&compileBase, "base", "", "mockpit binary to build from (default: this one, or a download for --target)")
	compileCmd.Flags().BoolVar(&compileAll, "all", false, "build for every platform into one zip, with SHA256SUMS")
	compileCmd.Flags().StringVar(&compileBaseDir, "base-dir", "", "folder of mockpit-<os>-<arch> binaries to use instead of downloads")
	compileCmd.Flags().BoolVar(&compileWritable, "writable", false, "let the console change the bundled config (default: read-only)")
	compileCmd.Flags().IntVar(&compilePrune, "auto-prune", 0, "bake --auto-prune <days>")
	compileCmd.Flags().IntVarP(&compilePort, "port", "p", 0, "bake --port")
	compileCmd.Flags().StringVar(&compileHost, "host", "", "bake --host (e.g. 0.0.0.0 to answer other machines)")
	compileCmd.Flags().BoolVar(&compileNoHist, "no-history", false, "bake --no-history")
	compileCmd.Flags().BoolVarP(&compileQuiet, "quiet", "q", false, "bake --quiet")
	rootCmd.AddCommand(compileCmd)
}
