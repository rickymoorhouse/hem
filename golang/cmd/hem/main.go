// Command hem is the HTTP Endpoint Monitor - keeping the loose ends tied
// up. It is a Go reimplementation of the Python hemApp CLI.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	hem "github.com/rickymoorhouse/hem/golang/hem"
)

// version is set at build time via:
//
//	go build -ldflags "-X main.version=1.2.3" ./cmd/hem
var version = "dev"

const usage = `Usage: hem [OPTIONS]

Options:
  --version          Show the version and exit.
  -v, --verbose      Verbose mode, multiple -v options increase verbosity.
  -t, --threads      Accepted for compatibility; tests always run concurrently.
  -c, --config PATH  Specifies an alternative config file
  --help             Show this message and exit.
`

// cliOptions holds the parsed command line options.
type cliOptions struct {
	verbose     int
	threads     int
	configPath  string
	showVersion bool
	showHelp    bool
}

// parseArgs parses the command line in the same way as the click based
// Python CLI.
func parseArgs(args []string) (cliOptions, error) {
	var opts cliOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--version":
			opts.showVersion = true
		case arg == "-h" || arg == "--help":
			opts.showHelp = true
		case arg == "--verbose":
			opts.verbose++
		case strings.HasPrefix(arg, "--verbose="):
			n, err := strconv.Atoi(strings.TrimPrefix(arg, "--verbose="))
			if err != nil {
				return opts, fmt.Errorf("Invalid value for '--verbose': %q is not a valid integer", strings.TrimPrefix(arg, "--verbose="))
			}
			opts.verbose = n
		case arg == "-t" || arg == "--threads":
			opts.threads++
		case strings.HasPrefix(arg, "--threads="):
			n, err := strconv.Atoi(strings.TrimPrefix(arg, "--threads="))
			if err != nil {
				return opts, fmt.Errorf("Invalid value for '--threads': %q is not a valid integer", strings.TrimPrefix(arg, "--threads="))
			}
			opts.threads = n
		case arg == "-c" || arg == "--config":
			if i+1 >= len(args) {
				return opts, errors.New("Option '-c/--config' requires an argument")
			}
			i++
			opts.configPath = args[i]
		case strings.HasPrefix(arg, "--config="):
			opts.configPath = strings.TrimPrefix(arg, "--config=")
		case len(arg) > 1 && arg[0] == '-' && arg[1] != '-' && strings.Trim(arg[1:], "v") == "":
			// -v, -vv, -vvv, ... increase verbosity
			opts.verbose += len(arg) - 1
		default:
			return opts, fmt.Errorf("No such option: %s", arg)
		}
	}
	return opts, nil
}

func main() {
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n\n%s", err, usage)
		os.Exit(2)
	}
	if opts.showHelp {
		fmt.Print(usage)
		return
	}
	if opts.showVersion {
		fmt.Printf("hem, version %s\n", version)
		return
	}

	// Exit with status 1 on interrupt, like the Python CLI does when
	// interrupted while sleeping between runs.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigs
		os.Exit(1)
	}()

	// -v maps to INFO, -vv (or more) to DEBUG, otherwise WARNING.
	level := hem.LevelWarn
	if opts.verbose == 1 {
		level = hem.LevelInfo
	} else if opts.verbose > 1 {
		level = hem.LevelDebug
	}
	logger := hem.NewLogger(level)
	hem.Version = version

	cfg, err := hem.LoadConfig(opts.configPath)
	if err != nil {
		if errors.Is(err, hem.ErrNoConfig) {
			fmt.Println("No config found in " + strings.Join(hem.ConfigSearchPaths(opts.configPath), ", "))
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "Error: "+err.Error())
		os.Exit(1)
	}

	metrics := hem.InitialiseMetrics(cfg.Metrics, logger)

	frequency := cfg.Frequency()
	logger.Info("Frequency is %v", frequency)
	logger.Info("%+v", *cfg)

	storage := hem.NewHemStore()
	for {
		duration := hem.RunTests(cfg, metrics, storage, logger)
		logger.Error("Duration: %v", duration)
		if rest := int(frequency - duration); rest > 0 {
			time.Sleep(time.Duration(rest) * time.Second)
		}
	}
}
