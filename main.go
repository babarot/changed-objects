package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/jessevdk/go-flags"

	"github.com/babarot/changed-objects/internal/objects"
	"github.com/babarot/changed-objects/internal/repo"
)

var (
	Version  = "unset"
	Revision = "unset"
)

type options struct {
	Base        string   `long:"base" value-name:"REV" description:"Compare with this commit. Without it, the merge base of origin/<base branch> and the head, or the head's first parent when the head is already on that branch"`
	MergeBase   bool     `long:"merge-base" description:"Compare with the merge base of --base and the head instead of --base itself. Needs --base"`
	Head        string   `long:"head" value-name:"REV" description:"The commit to compare (default: HEAD)"`
	BaseBranch  string   `long:"base-branch" value-name:"NAME" description:"The branch on origin to compare with when --base is not given (default: the branch origin/HEAD points at, or main)"`
	Types       []string `long:"type" value-name:"TYPE[,TYPE...]" description:"Keep the paths of these types of change: added, modified, deleted, renamed"`
	Excludes    []string `long:"exclude" value-name:"PATTERN" description:"Drop the paths that match the pattern, or are below a directory that does"`
	GroupBy     []string `long:"group-by" value-name:"PATTERN" description:"Group the paths into the shallowest directory above them that matches the pattern"`
	RootMarkers []string `long:"root-marker" value-name:"PATTERN" description:"Group the paths into the nearest directory above them that has a file matching the pattern (e.g. *.tf)"`
	Statuses    []string `long:"status" value-name:"STATUS[,STATUS...]" description:"Keep the directories with these statuses: added, modified, deleted"`
	Dir         string   `short:"C" value-name:"DIR" default:"." description:"Run on the repository that contains DIR"`
	Debug       bool     `long:"debug" description:"Print what is decided and the git commands run to standard error"`
	Version     bool     `short:"v" long:"version" description:"Show the version"`

	Args struct {
		Paths []string `positional-arg-name:"PATH" description:"Keep the paths that match the pattern, or are below a directory that does"`
	} `positional-args:"yes"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "changed-objects: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	var opt options
	p := flags.NewParser(&opt, flags.HelpFlag|flags.PassDoubleDash)
	p.Usage = "[OPTIONS]" // go-flags appends [PATH...]
	if _, err := p.ParseArgs(args); err != nil {
		var fe *flags.Error
		if errors.As(err, &fe) && fe.Type == flags.ErrHelp {
			fmt.Fprintln(stdout, fe.Message)
			return nil
		}
		return err
	}
	if opt.Version {
		fmt.Fprintf(stdout, "%s (%s)\n", Version, Revision)
		return nil
	}

	level := slog.LevelWarn
	if opt.Debug {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level})))
	slog.Debug("start", "version", Version, "revision", Revision, "args", args)

	if opt.MergeBase && opt.Base == "" {
		// It would change nothing, and "--merge-base origin/main", as v0.3
		// took it, would read origin/main as a path and print no changes
		return errors.New("--merge-base needs --base: pass the commit to take the merge base with, as --base <rev> --merge-base")
	}
	o, err := objectOptions(opt)
	if err != nil {
		return err
	}

	r, err := repo.Open(opt.Dir)
	if err != nil {
		return err
	}
	rg, err := r.ResolveRange(repo.RangeOptions{
		Base:       opt.Base,
		MergeBase:  opt.MergeBase,
		Head:       opt.Head,
		BaseBranch: opt.BaseBranch,
	})
	if err != nil {
		return err
	}
	changes, err := r.Diff(rg)
	if err != nil {
		return err
	}
	base, err := r.Tree(rg.Base)
	if err != nil {
		return err
	}
	head, err := r.Tree(rg.Head)
	if err != nil {
		return err
	}

	res := objects.Build(rg, changes, base, head, o)
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(res)
}

// objectOptions checks the flags that say what to keep and how to group, and
// turns them into objects.Options.
func objectOptions(opt options) (objects.Options, error) {
	o := objects.Options{
		Paths:       opt.Args.Paths,
		Excludes:    opt.Excludes,
		GroupBy:     opt.GroupBy,
		RootMarkers: opt.RootMarkers,
	}
	for _, s := range splitList(opt.Types) {
		t, err := repo.ParseType(s)
		if err != nil {
			return o, fmt.Errorf("--type: %w", err)
		}
		o.Types = append(o.Types, t)
	}
	for _, s := range splitList(opt.Statuses) {
		st, err := objects.ParseStatus(s)
		if err != nil {
			return o, fmt.Errorf("--status: %w", err)
		}
		o.Statuses = append(o.Statuses, st)
	}
	if err := o.Validate(); err != nil {
		return o, err
	}
	return o, nil
}

// splitList splits values given by repeating a flag, by commas or both.
func splitList(values []string) []string {
	var out []string
	for _, v := range values {
		for s := range strings.SplitSeq(v, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}
