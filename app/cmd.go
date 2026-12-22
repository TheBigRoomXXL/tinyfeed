package tinyfeed

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"
)

// implement flag.Value
// Adapted from https://stackoverflow.com/a/28323276
type StringRepeatable []string

func (i *StringRepeatable) String() string {
	return fmt.Sprintf("%v", *i)
}

func (i *StringRepeatable) Set(value string) error {
	*i = append(*i, value)
	return nil
}

// flags
type Config struct {
	Urls             []string
	Limit            int
	LimitPerFeed     int
	Timeout          int
	RequestSemaphore int
	Name             string
	Description      string
	Quiet            bool
	Stylesheets      StringRepeatable
	Scripts          StringRepeatable
	TemplatePath     string
	Input            string
	Output           string
	Daemon           bool
	Interval         int64
	OrderBy          string
	Include          StringRepeatable
	Exclude          StringRepeatable
	// The field bellow are only used during testing to ensure a stable ouput
	Nonce     string
	UpdatedAt time.Time
}

var DefaultConfig = Config{
	Limit:            256,
	LimitPerFeed:     256,
	Timeout:          15,
	RequestSemaphore: 16,
	Name:             "Feed",
	Interval:         1440,
	OrderBy:          "publication-date",
}

func init() {
	log.SetOutput(os.Stderr)
	log.SetFlags(0)
}

func printHelp() {
	d := DefaultConfig
	log.Printf(`Aggregate a collection of feeds into static HTML page

Usage:
  tinyfeed [flags] [FEED_URL ...]

Examples:
  single feed      tinyfeed https://feed.lovergne.dev/releases.atom > index.html
  multiple feeds   cat feeds.txt | tinyfeed > index.html
  daemon mode      tinyfeed --daemon -i feeds.txt -o index.html

Flags:

  Main flags:
  -i, --input string         Path to a file with a list of feeds.
  -o, --output string        Path to a file to save the output to.
  -D, --daemon               Whether to execute the program in a daemon mode.
  
  Customization flags:
  -n, --name string          Title of the page. (default "%s")
  -d, --description string   Add a description after the name of your page
  -s, --stylesheet string    Link to an external CSS stylesheet
  -S, --script string        Link to an external JavaScript file
  -t, --template string      Path to a custom HTML+Go template file.

  Configuration flags:
  -I, --interval int         Duration in minutes between execution. Ignored if not in daemon mode. (default %d)
  -l, --limit int            How many articles to display in total (default %d)
  -L, --limit-per-feed int   Maximum number of articles to display per feed (default %d)
  -q, --quiet                Add this flag to silence warnings.
  -r, --requests int         How many simultaneous requests can be made (default %d)
  -T, --timeout int          Timeout to get feeds in seconds (default %d)
  -O, --order-by string      How to order the articles. Accept 'publication-date', 'update-date', 'feed-name','author'. (default %s)
      --include string       Include only articles matching a CSV-like filter of field:value pairs (repeatable).
  -E, --exclude string       Exclude articles matching a CSV-like filter of field:value pairs (repeatable).

  -h, --help                 help for tinyfeed

For the full tinyfeed manual, please visit: https://feed.lovergne.dev/`,
		d.Name, d.Interval, d.Limit, d.LimitPerFeed, d.RequestSemaphore, d.Timeout, d.OrderBy,
	)
	os.Exit(0)
}

func parseCmd(args []string, stdin io.Reader) (*Config, error) {
	config := DefaultConfig
	config.Scripts = make(StringRepeatable, 0)
	config.Stylesheets = make(StringRepeatable, 0)
	config.Include = make(StringRepeatable, 0)
	config.Exclude = make(StringRepeatable, 0)

	fs := flag.NewFlagSet("tinyfeed", flag.ContinueOnError)
	fs.Usage = func() {} // Disable default usage message

	fs.IntVar(&config.Limit, "limit", DefaultConfig.Limit, "How many articles to display in total")
	fs.IntVar(&config.Limit, "l", DefaultConfig.Limit, "How many articles to display in total")

	fs.IntVar(&config.LimitPerFeed, "limit-per-feed", DefaultConfig.LimitPerFeed, "Maximum number of articles to display per feed")
	fs.IntVar(&config.LimitPerFeed, "L", DefaultConfig.LimitPerFeed, "Maximum number of articles to display per feed")

	fs.IntVar(&config.RequestSemaphore, "requests", DefaultConfig.RequestSemaphore, "How many simulaneous requests can be made")
	fs.IntVar(&config.RequestSemaphore, "r", DefaultConfig.RequestSemaphore, "How many simulaneous requests can be made")

	fs.IntVar(&config.Timeout, "timeout", DefaultConfig.Timeout, "Timeout to get feeds in seconds")
	fs.IntVar(&config.Timeout, "T", DefaultConfig.Timeout, "Timeout to get feeds in seconds")

	fs.StringVar(&config.Name, "name", DefaultConfig.Name, "Title of the page")
	fs.StringVar(&config.Name, "n", DefaultConfig.Name, "Title of the page")

	fs.StringVar(&config.Description, "description", DefaultConfig.Description, "Add a description after the name of your page")
	fs.StringVar(&config.Description, "d", DefaultConfig.Description, "Add a description after the name of your page")

	fs.BoolVar(&config.Quiet, "quiet", DefaultConfig.Quiet, "Silence warnings")
	fs.BoolVar(&config.Quiet, "q", DefaultConfig.Quiet, "Silence warnings")

	fs.Var(&config.Stylesheets, "stylesheet", "Link to an external CSS stylesheet")
	fs.Var(&config.Stylesheets, "s", "Link to an external CSS stylesheet")

	fs.Var(&config.Scripts, "script", "Link to an external JavaScript file")
	fs.Var(&config.Scripts, "S", "Link to an external JavaScript file")

	fs.StringVar(&config.TemplatePath, "template", DefaultConfig.TemplatePath, "Path to a custom HTML+Go template file")
	fs.StringVar(&config.TemplatePath, "t", DefaultConfig.TemplatePath, "Path to a custom HTML+Go template file")

	fs.StringVar(&config.Input, "input", DefaultConfig.Input, "Path to a file with a list of feeds")
	fs.StringVar(&config.Input, "i", DefaultConfig.Input, "Path to a file with a list of feeds")

	fs.StringVar(&config.Output, "output", DefaultConfig.Output, "Path to a file to save the output to")
	fs.StringVar(&config.Output, "o", DefaultConfig.Output, "Path to a file to save the output to")

	fs.BoolVar(&config.Daemon, "daemon", DefaultConfig.Daemon, "Whether to execute the program in a daemon mode")
	fs.BoolVar(&config.Daemon, "D", DefaultConfig.Daemon, "Whether to execute the program in a daemon mode")

	fs.Int64Var(&config.Interval, "interval", DefaultConfig.Interval, "Duration in minutes between execution. Ignored if not in daemon mode")
	fs.Int64Var(&config.Interval, "I", DefaultConfig.Interval, "Duration in minutes between execution. Ignored if not in daemon mode")

	fs.StringVar(&config.OrderBy, "order-by", DefaultConfig.OrderBy, "How to order the articles (publication-date, update-date, feed-name, author)")
	fs.StringVar(&config.OrderBy, "O", DefaultConfig.OrderBy, "How to order the articles (publication-date, update-date, feed-name, author)")

	fs.Var(&config.Include, "include", "Include only articles matching a filter expression")

	fs.Var(&config.Exclude, "exclude", "Exclude articles matching a filter expression")
	fs.Var(&config.Exclude, "E", "Exclude articles matching a filter expression")

	urls, err := parseFlagsToTheEnd(fs, args)
	if err != nil {
		return nil, fmt.Errorf("failed to parse flags: %w", err)
	}

	// We get the inputs stdin at the start to that it can be reused by the daemon
	// stdin is nil when nothing is piped to the program.
	if stdin != nil {
		stdinArgs, err := readerToArgs(stdin)
		if err != nil {
			return nil, fmt.Errorf("failed to parse stdin: %w", err)
		}
		urls = append(urls, stdinArgs...)
	}
	config.Urls = urls

	err = validateOrderBy(config.OrderBy)
	if err != nil {
		return nil, err
	}

	_, err = compileItemFilter(config.Include, config.Exclude)
	if err != nil {
		return nil, err
	}

	return &config, nil
}

// This function allow to parse the flags that are passed after aguments in order to
// avoid breaking after the replacement of cobra by the std flag package.
// Basicly the following flag is parsed correclty using cobra
//
//	tinyfeed https://lovergne.dev/rss.xml -o index.html
//
// But not using the std flag package.
// Adapted from https://github.com/golang/go/issues/36744 by thinkerbot
func parseFlagsToTheEnd(fs *flag.FlagSet, args []string) ([]string, error) {
	err := fs.Parse(args)
	if err != nil {
		return nil, err
	}
	positionals := make([]string, 0)
	for i := len(args) - len(fs.Args()) + 1; i < len(args); {
		if i > 1 && args[i-2] == "--" {
			break
		}
		positionals = append(positionals, fs.Arg(0))
		err = fs.Parse(args[i:])
		if err != nil {
			return nil, err
		}
		i += 1 + len(args[i:]) - len(fs.Args())
	}
	return append(positionals, fs.Args()...), nil
}

// Return os.Stdin if something is piped to the program, nil otherwise
func pipedStdin() io.Reader {
	fi, err := os.Stdin.Stat()
	if err != nil || (fi.Mode()&os.ModeCharDevice) != 0 {
		return nil
	}
	return os.Stdin
}

func fileToArgs(filepath string) ([]string, error) {
	if filepath == "" {
		return []string{}, nil
	}
	file, err := os.Open(filepath)
	if err != nil {
		return nil, fmt.Errorf("error opening input file: %s", err)
	}
	return readerToArgs(file)
}

func readerToArgs(reader io.Reader) ([]string, error) {
	input, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("error reading input: %s", err)
	}
	lines := strings.Split(string(input), "\n")

	argsSet := make(map[string]struct{})
	for _, s := range lines {
		lineTrimmed := strings.TrimSpace(s)
		if strings.HasPrefix(lineTrimmed, "#") || lineTrimmed == "" {
			continue
		}
		for _, field := range strings.Fields(lineTrimmed) {
			argsSet[field] = struct{}{}
		}
	}

	i := 0
	args := make([]string, len(argsSet))
	for k := range argsSet {
		args[i] = k
		i++
	}
	return args, nil
}

func validateOrderBy(orderBy string) error {
	accepted := []string{"publication-date", "update-date", "feed-name", "author"}
	for _, accept := range accepted {
		if orderBy == accept {
			return nil
		}
	}
	return fmt.Errorf(
		"Invalid value '%s' for flag --order-by, accepted values are %s.",
		orderBy,
		strings.Join(accepted, ", "),
	)
}
