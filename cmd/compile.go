package cmd

import (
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
	compileWritable bool
	compilePrune    int
	compilePort     int
	compileHost     string
	compileNoHist   bool
	compileQuiet    bool
)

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
platform's release of this version from GitHub, or uses --base.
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
		goos, goarch := runtime.GOOS, runtime.GOARCH
		if compileTarget != "" {
			p := strings.SplitN(compileTarget, "/", 2)
			if len(p) != 2 {
				return fmt.Errorf("--target is os/arch, e.g. linux/amd64")
			}
			goos, goarch = p[0], p[1]
		}
		base, err := baseBinary(goos, goarch)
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
		out, isMachO, err := bundle.Build(base, payload)
		if err != nil {
			return err
		}
		dst := compileOut
		if dst == "" {
			dst = strings.TrimSuffix(filepath.Base(set.Docs[0].Path), filepath.Ext(set.Docs[0].Path))
			if dst == "mockpit" {
				abs, _ := filepath.Abs(set.Dir)
				dst = filepath.Base(abs)
			}
			if dst == "" || dst == "." || dst == string(filepath.Separator) {
				dst = "mockpit-app"
			}
			if goos == "windows" {
				dst += ".exe"
			}
		}
		if err := os.WriteFile(dst, out, 0o755); err != nil {
			return err
		}
		if isMachO {
			if runtime.GOOS == "darwin" {
				if b, err := exec.Command("codesign", "-f", "-s", "-", dst).CombinedOutput(); err != nil {
					return fmt.Errorf("codesign: %v: %s", err, b)
				}
			} else {
				warn("%s is a macOS binary: sign it on a Mac before running it: codesign -f -s - %s", dst, dst)
			}
		}
		success("Built %s (%s/%s, %s) with %d file(s)", dst, goos, goarch, size(len(out)), len(files))
		if len(runArgs) > 0 {
			plain("   Baked flags  %s", utils.Colorize(utils.ColorGray, strings.Join(runArgs, " ")))
		}
		plain("   Run it       %s", utils.Colorize(utils.ColorCyan, "./"+filepath.Base(dst)))
		return nil
	},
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

func baseBinary(goos, goarch string) ([]byte, error) {
	if compileBase != "" {
		return os.ReadFile(compileBase)
	}
	if goos == runtime.GOOS && goarch == runtime.GOARCH {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		if len(EmbeddedPaths) > 0 {
			return nil, fmt.Errorf("this executable already holds a mock: compile with mockpit itself")
		}
		return os.ReadFile(exe)
	}
	if strings.Contains(Version, "dev") {
		return nil, fmt.Errorf("a development build can't download release binaries: pass --base <mockpit binary for %s/%s>", goos, goarch)
	}
	name := fmt.Sprintf("mockpit-%s-%s", goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	url := fmt.Sprintf("https://github.com/MayR-Labs/mockpit-go/releases/download/%s/%s", Version, name)
	info("Downloading %s", url)
	client := &http.Client{Timeout: 5 * time.Minute}
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s (pass --base to use a local binary)", url, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 256<<20))
}

func size(n int) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

func init() {
	compileCmd.Flags().StringVarP(&compileOut, "output", "o", "", "executable to write (default: named after the config file or folder)")
	compileCmd.Flags().StringVar(&compileTarget, "target", "", "os/arch to build for (default: this machine)")
	compileCmd.Flags().StringVar(&compileBase, "base", "", "mockpit binary to build from (default: this one, or a download for --target)")
	compileCmd.Flags().BoolVar(&compileWritable, "writable", false, "let the console change the bundled config (default: read-only)")
	compileCmd.Flags().IntVar(&compilePrune, "auto-prune", 0, "bake --auto-prune <days>")
	compileCmd.Flags().IntVarP(&compilePort, "port", "p", 0, "bake --port")
	compileCmd.Flags().StringVar(&compileHost, "host", "", "bake --host (e.g. 0.0.0.0 to answer other machines)")
	compileCmd.Flags().BoolVar(&compileNoHist, "no-history", false, "bake --no-history")
	compileCmd.Flags().BoolVarP(&compileQuiet, "quiet", "q", false, "bake --quiet")
	rootCmd.AddCommand(compileCmd)
}
