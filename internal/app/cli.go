package app

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Iliorn/tjek/todo"
)

// cli.go is the non-TUI surface: a small set of subcommands sharing the same
// SQLite store as the Bubble Tea app. Designed to be scriptable (--json on
// every list-shaped command, exit codes 0=ok, 1=runtime, 2=usage, 3=not
// claimed) without pulling in a CLI framework — the standard `flag` package
// is enough.
//
// Stream contract: stdout carries only a command's primary result (the thing
// a pipe or $(...) capture wants); side-effect notices — another timer being
// stopped, ancestor due dates bumped, recovery hints — go to stderr.

// cliCommands are the first args main routes to runCLI instead of launching
// the TUI.
var cliCommands = []string{
	"add", "list", "ls", "done", "reopen", "top",
	"show", "why", "edit", "delete", "rm", "undelete", "comment",
	"stats", "start", "stop", "log", "export", "import", "subtask",
	"search", "tags", "projects", "serve", "sync", "undo", "share",
	"claim", "release",
	"doctor", "update", "suggest", "completion", "man", "help", "-h", "--help", "--version",
	// Retired, but still routed so muscle memory gets an explanation
	// instead of the TUI opening on top of the typed command.
	"learnings",
}

// isCLICommand reports whether the first arg names a subcommand main should
// route to runCLI instead of launching the TUI.
func isCLICommand(arg string) bool {
	return slices.Contains(cliCommands, arg)
}

// unknownCommand answers a first arg that names no command. The TUI takes no
// arguments, so opening it would drop the typed word without a trace and
// leave a mistyped `tjek lsit` looking like a command that ran.
func unknownCommand(arg string) int {
	fmt.Fprintf(os.Stderr, "tjek: unknown command %q\n", arg)
	if near := nearestCommand(arg); near != "" {
		fmt.Fprintf(os.Stderr, "Did you mean: tjek %s\n", near)
	}
	fmt.Fprintln(os.Stderr, "Run 'tjek help' for the list, or 'tjek' alone to open the app.")
	return 2
}

// nearestCommand is the command within two edits of arg, or "" if none is.
func nearestCommand(arg string) string {
	best, bestD := "", 3
	for _, c := range cliCommands {
		if c == "learnings" || strings.HasPrefix(c, "-") {
			continue
		}
		if d := editDistance(arg, c); d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance between a and b, in runes.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(min(prev[j]+1, cur[j-1]+1), prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// runCLI runs one command. readOnly is --read-only or TJEK_READ_ONLY
// (takeReadOnly), already taken out of args.
func runCLI(args []string, readOnly bool) int {
	if wantsJSON(args) {
		return withJSONErrors(func() int { return runCLICommand(args, readOnly) })
	}
	return runCLICommand(args, readOnly)
}

func runCLICommand(args []string, readOnly bool) int {
	cmd := args[0]
	switch {
	case readOnly && !cliReads(cmd) && (!cliStoreFree(cmd) || cmd == "update"):
		// update leaves the store alone and replaces the binary instead.
		return refuseInReadOnly(cmd)
	case readOnly:
		storeMode = accessReadOnly
	case cliReads(cmd):
		storeMode = accessRead
	case !cliStoreFree(cmd):
		// Recover any timer a prior (possibly crashed) session left running,
		// before running the command, so the warning rides along with this
		// invocation. A command that only reads leaves that to the next one
		// that writes.
		reconcileStaleTimersCLI()
	}
	rc := dispatchCLI(args)
	// After a successful mutating command, push the change to the sync server so
	// a shell edit propagates even when the TUI isn't open. Fail-soft and gated
	// on sync being configured.
	if rc == 0 && cliMutates(args[0]) {
		maybeSharedSyncCLI()
		maybeAutoSyncCLI()
	}
	return rc
}

// cliMutates reports whether a subcommand changes stored tasks (and so should
// trigger an auto-sync afterward).
func cliMutates(cmd string) bool {
	switch cmd {
	case "add", "done", "reopen", "edit", "delete", "rm", "undelete", "comment", "start", "stop", "log", "subtask", "undo", "suggest", "import":
		return true
	}
	return false
}

func dispatchCLI(args []string) int {
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "add":
		return cliAdd(rest)
	case "list", "ls":
		return cliList(rest)
	case "done":
		return cliDone(rest)
	case "reopen":
		return cliReopen(rest)
	case "top":
		return cliTop(rest)
	case "show":
		return cliShow(rest)
	case "why":
		return cliWhy(rest)
	case "edit":
		return cliEdit(rest)
	case "delete", "rm":
		return cliDelete(rest)
	case "undelete":
		return cliUndelete(rest)
	case "comment":
		return cliComment(rest)
	case "stats":
		return cliStats(rest)
	case "start":
		return cliStart(rest)
	case "stop":
		return cliStop(rest)
	case "log":
		return cliLog(rest)
	case "undo":
		return cliUndo(rest)
	case "export":
		return cliExport(rest)
	case "import":
		return cliImport(rest)
	case "subtask":
		return cliSubtask(rest)
	case "search":
		return cliSearch(rest)
	case "tags":
		return cliTags(rest)
	case "projects":
		return cliProjects(rest)
	case "serve":
		return cliServe(rest)
	case "sync":
		return cliSync(rest)
	case "share":
		return cliShare(rest)
	case "claim":
		return cliClaim(rest)
	case "release":
		return cliRelease(rest)
	case "learnings":
		fmt.Fprintln(os.Stderr, "tjek learnings: removed; learnings were folded into each task's notes.")
		fmt.Fprintln(os.Stderr, "Search them with: tjek search \"Learnings\"  (notes are searched too), or open the task and press n.")
		return 2
	case "completion":
		return cliCompletion(rest)
	case "man":
		return cliMan(rest)
	case "update":
		return cliUpdate(rest)
	case "doctor":
		return cliDoctor(rest)
	case "suggest":
		return cliSuggest(rest)
	case "--version":
		fmt.Println(appVersion)
		return 0
	default: // help, -h, --help
		if len(rest) > 0 {
			return cliHelpTopic(rest[0])
		}
		return cliHelp()
	}
}

// ── help ─────────────────────────────────────────────────────────────────────

// cliHelp prints the command reference. It goes to stdout, not stderr:
// dispatchCLI only reaches it for an explicit `tjek help` / `-h` / `--help`
// (an unrecognised word never gets this far — main answers it with
// unknownCommand), and an explicitly requested document belongs on stdout so
// `tjek help | grep sync` and `tjek help | less` work.

// ── update ───────────────────────────────────────────────────────────────────

// cliUpdate is the shell-side door to the same self-update the Settings tab
// offers. The verdict comes from planUpdate, shared with the TUI so a binary cannot be
// told two different things about itself; only the sentences are local, since
// CLI output is deliberately English (see lang.go).
func cliUpdate(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	check := fs.Bool("check", false, "report the running and latest version, install nothing")
	yes := fs.Bool("y", false, "install without the confirmation prompt")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: tjek update [--check] [-y]   install the latest release (macOS and package-managed installs are told which tool to use instead)")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !noPositionals("update", fs.Args(), "") {
		return 2
	}

	latest, err := latestRelease()
	if err != nil {
		fmt.Fprintf(os.Stderr, "tjek update: %v\n", err)
		return 1
	}

	action, hint := planUpdate(appVersion, latest)
	switch action {
	case updateUpToDate:
		fmt.Printf("%s is the latest release\n", appVersion)
		return 0
	case updateLocalBuild:
		fmt.Printf("latest release %s (running %s, a local build, left alone)\n", latest, appVersion)
		return 0
	case updateManaged:
		fmt.Printf("update available: %s (running %s)\n", latest, appVersion)
		fmt.Fprintf(os.Stderr, "this install is package-managed; update it with `%s`\n", hint)
		return 1
	}

	fmt.Printf("update available: %s (running %s)\n", latest, appVersion)
	if *check {
		return 0
	}
	// A prompt nobody can answer is just a failure with extra steps, so a
	// non-interactive run says what flag would have carried it through rather
	// than reading EOF as "no".
	if !*yes {
		if !stdinIsTTY() {
			fmt.Fprintln(os.Stderr, "tjek update: not a terminal; rerun with -y to install without confirming")
			return 1
		}
		if !confirmStdin(fmt.Sprintf("install %s over the running binary?", latest)) {
			fmt.Fprintln(os.Stderr, "aborted: nothing installed")
			return 1
		}
	}
	if err := selfUpdate(); err != nil {
		fmt.Fprintf(os.Stderr, "tjek update: %v\n", err)
		return 1
	}
	// The running process keeps executing the old image either way (the file is
	// renamed out from under it on Unix, moved aside on Windows), so say so.
	fmt.Printf("installed %s; restart tjek to run it\n", latest)
	return 0
}

// helpBlock is one section of `tjek help`: a heading and its rows, each a
// usage line and what it does. The text is laid out by writeHelp rather than
// by hand, so every line fits an 80-column terminal however a description is
// edited (TestCliHelpFitsEightyColumns).
type helpBlock struct {
	title string
	rows  []helpRow
}

type helpRow struct{ use, desc string }

const (
	helpWidth   = 80
	helpDescCol = 32 // where descriptions start; a longer usage takes its own line
)

var cliHelpBlocks = []helpBlock{
	{"Usage:", []helpRow{
		{"tjek", "launch the TUI (no args)"},
	}},
	{"Tasks:", []helpRow{
		{`tjek add "title" [flags]`, "add a new task (--like <ref> clones, --depends <ref>|^ blocks on, --start tracks)"},
		{"tjek add -", "batch add: one task per stdin line (flags apply to all; --chain links each line as depending on the previous, a plan typed in execution order)"},
		{"tjek list [flags]", "list pending top-level tasks (ST: [ ] ready, [>] in progress, [!] overdue, [✓] done, or the board column's icon once columns have icons). Review filters: --stale=30d (untouched that long), --unblocked-since=14d (every blocker now done, the last one recently), --sort=seq|due|size|age|idle|pri, --wide (AGE + IDLE columns), --search-word / --search-re"},
		{`tjek search "term" [flags]`, "title/notes substring search (includes done by default; --word matches whole words only, --re treats the term as a regular expression)"},
		{"tjek top [-n=N] [--json] [--wide]", "show top-N by sequence score"},
		{"tjek show <ref> [--json]", "full detail (incl. score breakdown + subtask IDs)"},
		{"tjek why <ref> [--json]", "why it ranks where it does: each score factor with its cause, the margins to the tasks either side, and when the ranking moves on its own (deadline steps, momentum expiring)"},
		{"tjek edit <ref>... [flags]", "change fields on one or more tasks (incl. --note/--append-note/--clear-note, --stage to move it on the board, with stage names from settings.json; --title takes a single ref)"},
		{`tjek done <ref>... [-m "why"]`, "mark one or more tasks done, stopping any running timer on them (--cascade also closes pending subtasks; without it a parent with open subtasks prompts on a TTY, else warns and leaves them open; -m/--comment adds a closing comment to each)"},
		{`tjek reopen <ref>... [-m "why"]`, "move tasks back to pending (the counterpart to done; already-pending tasks are reported and skipped)"},
		{"tjek delete <ref> [-f]", "soft-delete a task (alias: rm; substring matches confirm first)"},
		{"tjek undo [--list]", "restore the most recent deletion (task + subtasks)"},
		{"tjek undelete <ref> | --list", "restore a specific deleted task by ref (browse with --list)"},
		{`tjek subtask <parent> "title"`, "create a subtask (--each for multiple titles)"},
	}},
	{"Agents (several working from one list; tjek help agents for a primer):", []helpRow{
		{"tjek claim <ref> [--as=NAME]", "reserve a task so other agents leave it alone, for --ttl (default 30m); claim it again to renew. NAME defaults to the agent running tjek and its chat (claude-2b91, codex-7f3a). Exit 3: someone else holds it"},
		{"tjek claim --next [--where=F]", "claim the highest-ranked ready task nobody holds, in one step, so two agents never both take it (exit 3: none free); --json prints it as show --json does"},
		{"tjek release <ref>... [-f]", "give a claim back (-f: whoever holds it). Closing or deleting a task releases it too, and an unrenewed claim runs out"},
		{"tjek --read-only <command>", "refuse anything but list, top, show, why, search, tags, projects, stats, export and doctor, and open the store read-only (also TJEK_READ_ONLY=1). Those commands never write to the store anyway"},
		{"", `A command run with --json that fails prints {"error": ..., "exit_code": N} on stdout as well as its message on stderr.`},
	}},
	{"Shell integration:", []helpRow{
		{"tjek completion bash|zsh|fish", "print a completion script (install paths in the man page)"},
		{"tjek man", "print the man page in roff (e.g. > ~/.local/share/man/man1/tjek.1)"},
	}},
	{"Discovery:", []helpRow{
		{"tjek tags [--json]", "pending tags with counts"},
		{"tjek projects [--json]", "pending projects with counts"},
		{"tjek suggest [--list]", "suggest dependency links from note refs + related titles (interactive)"},
	}},
	{"Tracking:", []helpRow{
		{"tjek start <ref>", "start the time tracker, stopping any other task's timer first (no-op if already tracking ref)"},
		{"tjek stop [<ref>]", "stop the tracker (no ref = whichever's running)"},
		{"tjek log <ref> <45m|10:00-11:30>", "backfill a time entry (duration ends now; range is the latest that has ended)"},
	}},
	{"Comments:", []helpRow{
		{`tjek comment <ref> "text"`, "append a comment"},
		{"tjek comment <ref> -", "read comment text from stdin (for long/heredoc input)"},
		{`tjek comment <ref> --edit=N "text"`, "edit comment N (1-based)"},
		{"tjek comment <ref> --delete=N", "delete comment N"},
	}},
	{"Diagnostics:", []helpRow{
		{"tjek doctor [--json]", "report this installation's health: version, where its files are, database integrity, schema version, settings, sync and editor (paste the output into a bug report; exits non-zero on a problem)"},
		{"tjek update [--check] [-y]", "install the latest release, verified against the release's SHA256SUMS (--check only reports; macOS and package-managed installs are pointed at brew/scoop/the distro instead of being overwritten)"},
	}},
	{"Reporting / backup:", []helpRow{
		{"tjek stats [--format=text|json|waybar]", "one-line health summary (default text). --tag/--project/--search scope the stats to matching tasks; --seq appends the sequence miss analysis: which score dimension buried the tasks you finished anyway, and a bias hint"},
		{"tjek export [file] [--include-done]", "JSON snapshot (versioned envelope) to the file, or stdout"},
		{"tjek import <file>|-", "merge an export file into the local store (- = stdin)"},
	}},
	{"Sync (cross-device):", []helpRow{
		{"tjek serve [--listen=ADDR] [--token=T] [--tls-cert=F --tls-key=F] [--web]", "run the sync server (self-hosted; binds 127.0.0.1:8765 by default); --tls-cert/--tls-key serve https with that PEM pair, re-read when the files are renewed; --web adds a page for a phone's browser"},
		{"tjek sync [--url=U] [--token=T] [--save]", `push/pull once against a sync server (--save stores config). Auto-sync runs on its own once configured (set "auto_sync":false in sync.json to disable); conflicts log to sync.log`},
		{"tjek sync --status", "print the last sync time/result (local only, no network)"},
		{"tjek sync --accept-stale", `rejoin after being offline past the deletion-memory window (~6 months; both auto-sync and a manual "tjek sync" refuse until then, so tasks deleted elsewhere can't resurrect)`},
		{"tjek sync --adopt-local", "first sync only: keep this device's tasks and push them to the fleet"},
		{"tjek sync --adopt-remote", "first sync only: back them up, clear them here, pull the fleet's list. A device that has never synced and holds tasks of its own refuses to sync until one of these is given, so its old tasks can't land on every device by surprise; the backup is a normal export, tjek import undoes it"},
		{"tjek sync --recover", "list dropped edits from sync.log (local only, no network)"},
		{"tjek sync --recover=<ref>", "reapply one dropped edit by id-prefix or title substring; stamps a fresh ModifiedAt so the fix propagates on the next sync"},
	}},
	{"Shared projects (through one file, e.g. in OneDrive):", []helpRow{
		{"tjek share", "list the projects this device shares, and where"},
		{"tjek share start <project> <folder>", "share a project with everyone who can reach the folder, in a new <project>.tjek file there; changes merge like sync. A shared project travels only through its file, not the sync server, so each of your machines joins it by itself"},
		{"tjek share join <file> [--merge]", "join the project a .tjek file holds (or a folder holding one); --merge when you already have tasks in a project of that name, which then become shared"},
		{"tjek share leave <project>", "leave a shared project: its tasks are removed from this device, the others keep theirs, and joining again brings them back"},
		{"tjek share sync", "sync every shared project now (the app does it on its own, and so does every command that changes tasks)"},
	}},
	{"Meta:", []helpRow{
		{"tjek --version", "print build version"},
		{"tjek help", "this message"},
		{"tjek help <command>", "one command's usage and flags"},
		{"tjek help agents", "how a coding agent works from the list, in a dozen lines"},
	}},
	{"", []helpRow{
		{"", refHelp},
	}},
	{"Flags (add):", []helpRow{
		{"--due=DATE", "today|tomorrow|+3d|-2d|dd-mm-yy|monday|..."},
		{"--p=h|m|l", "priority (default m, or copied from --like)"},
		{"--priority=h|m|l", "priority (alias for --p)"},
		{"--size=s|m|l", "task size (default m, or copied from --like)"},
		{"--project=NAME", "project"},
		{"--tag=t1,t2", "comma-separated tags"},
		{"--like=REF", "clone priority/size/project/tags from existing task (flags above override)"},
		{"--depends=REF", "block the new task on an existing task (^ = last-added); echoed on success"},
		{"--note=TEXT|-", "set the notes field (freeform body; '-' reads from stdin)"},
		{"--comment=TEXT", "add an initial timestamped comment"},
		{"--start", "start the time tracker on the new task (stops any other running timer first)"},
		{"--json", "emit the created task as JSON (includes its id)"},
		{"--quiet-id", "print only the new task's full id (for scripting)"},
		{"--request-id=ID", "run again with the same ID, answer with the task the first run made instead of adding another (for a retry after a timeout)"},
	}},
	{"Flags (list / search):", []helpRow{
		{"--json", "emit JSON"},
		{"--all", "include completed tasks (list only; search includes by default)"},
		{"--pending", "exclude completed (search only; inverts default)"},
		{"--focus", "only today + overdue (list only)"},
		{"--ready", "only actionable tasks, ST [ ] (no unfinished dependencies; list only)"},
		{"--blocked", "only tasks waiting on an unfinished dependency (these sort last; list only)"},
		{"--waiting", "only tasks hidden until their start date (list only; list and top leave them out)"},
		{"--claimed / --unclaimed", "only tasks someone holds a claim on / nobody does (list only; top takes --unclaimed)"},
		{"--where=FILTER", "only tasks matching a filter in the app's / grammar: '#work -@home or p:high' (list only)"},
		{"--tag=NAME", "only tasks carrying this tag"},
		{"--project=NAME", "only tasks in this project"},
		{"--search=TERM", "only tasks whose title contains TERM (list; redundant with 'search' verb)"},
		{"--limit=N", "cap rows"},
	}},
	{"Flags (top):", []helpRow{
		{"--n=N", "rows to show (default 10)"},
		{"--json", "emit JSON (includes tags, priority, due, and the claim of a claimed task)"},
		{"--wide", "table with priority, due, tags columns"},
		{"--unclaimed", "leave out the tasks someone holds a claim on"},
	}},
	{"Flags (edit):", []helpRow{
		{"--title=...", "new title"},
		{"--p=h|m|l", "new priority"},
		{"--priority=h|m|l", "new priority (alias for --p)"},
		{"--size=s|m|l", "new size"},
		{"--due=DATE / --clear-due", "set / drop the due date"},
		{"--start=DATE / --clear-start", "set / drop the start date; the task is hidden until then (DATE may be someday)"},
		{"--wait=DATE", "alias for --start, as Taskwarrior spells it"},
		{"--where=FILTER [-y]", "edit every task list --where shows, in place of refs; asks first when more than one (also on done)"},
		{"--recur=RULE / --clear-recur", "set the recurrence (restarting its series from the due date) / stop recurring"},
		{"--project=NAME / --clear-project", "set / drop the project"},
		{"--add-tag=t1,t2", "append tags"},
		{"--remove-tag=t1,t2", "remove tags"},
		{"--add-dep=REF", "add a dependency (refused if it would loop)"},
		{"--remove-dep=REF", "remove a dependency"},
	}},
	{"Notes:", []helpRow{
		{"", "- Data lives in tasks.db, shared with the TUI ('tjek doctor' prints where tjek keeps its files). Concurrent CLI + TUI usage is safe for reads; writes serialize via SQLite's busy-timeout. A running TUI live-reloads on external writes via a filesystem watcher, so CLI changes appear without restarting it."},
		{"", "- The sequencing weights (Deadline/Priority/Momentum) are loaded from settings.json, so 'top' and 'list' rank the same way as the TUI under the user's current bias settings."},
	}},
}

// writeHelp lays the blocks out: a row's usage at the indent, its description
// from helpDescCol wrapped to helpWidth, and on a line of its own below a
// usage too long to leave room beside it. A row with no usage is a paragraph
// at the indent.
func writeHelp(b *strings.Builder, blocks []helpBlock) {
	const indent = "  "
	pad := strings.Repeat(" ", helpDescCol)
	for i, blk := range blocks {
		if i > 0 {
			b.WriteString("\n")
		}
		if blk.title != "" {
			b.WriteString(blk.title + "\n")
		}
		for _, r := range blk.rows {
			if r.use == "" {
				for _, line := range helpWrap(r.desc, helpWidth-len(indent)) {
					b.WriteString(indent + line + "\n")
				}
				continue
			}
			lines := helpWrap(r.desc, helpWidth-helpDescCol)
			use := indent + r.use
			if n := len([]rune(use)); n <= helpDescCol-2 {
				b.WriteString(use + strings.Repeat(" ", helpDescCol-n) + lines[0] + "\n")
				lines = lines[1:]
			} else {
				b.WriteString(use + "\n")
			}
			for _, line := range lines {
				b.WriteString(pad + line + "\n")
			}
		}
	}
}

// helpWrap breaks s into lines of at most w runes at word boundaries. Unlike
// wrapText it never cuts inside a word that fits a line, which in help text
// is a flag like --sort=seq|due|size split where no one would look for it.
func helpWrap(s string, w int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		switch {
		case line == "":
			line = word
		case len([]rune(line))+1+len([]rune(word)) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	return append(lines, line)
}

func cliHelp() int {
	var b strings.Builder
	b.WriteString("tjek: keyboard-driven task manager\n\n")
	writeHelp(&b, cliHelpBlocks)
	fmt.Print(b.String())
	return 0
}

// cliHelpTopic is `tjek help <topic>`: the agents primer, or one command's
// rows and flags out of the full reference. An agent asking how one command
// works reads that, not all of the help at a few thousand tokens.
func cliHelpTopic(topic string) int {
	var b strings.Builder
	if topic == "agents" {
		writeHelp(&b, agentHelpBlocks())
		fmt.Print(b.String())
		return 0
	}
	blocks := commandHelpBlocks(topic)
	if blocks == nil {
		fmt.Fprintf(os.Stderr, "tjek help: no command %q\n", topic)
		if near := nearestCommand(topic); near != "" {
			fmt.Fprintf(os.Stderr, "Did you mean: tjek help %s\n", near)
		}
		fmt.Fprintln(os.Stderr, "Run 'tjek help' for every command, or 'tjek help agents' for working from an agent.")
		return 2
	}
	writeHelp(&b, blocks)
	fmt.Print(b.String())
	return 0
}

// commandHelpBlocks is the part of cliHelpBlocks about cmd: the rows whose
// usage is the command, the flag blocks naming it, and the note on refs when
// one of its rows takes a ref. It is nil when no row is about cmd.
func commandHelpBlocks(cmd string) []helpBlock {
	switch cmd {
	case "ls":
		cmd = "list"
	case "rm":
		cmd = "delete"
	}
	var out []helpBlock
	takesRef := false
	for _, blk := range cliHelpBlocks {
		var rows []helpRow
		if inner, ok := strings.CutPrefix(blk.title, "Flags ("); ok {
			if slices.Contains(strings.Split(strings.TrimSuffix(inner, "):"), " / "), cmd) {
				rows = blk.rows
			}
		} else {
			for _, r := range blk.rows {
				if r.use == "tjek "+cmd || strings.HasPrefix(r.use, "tjek "+cmd+" ") {
					rows = append(rows, r)
					takesRef = takesRef || strings.Contains(r.use, "<ref>")
				}
			}
		}
		if len(rows) > 0 {
			out = append(out, helpBlock{blk.title, rows})
		}
	}
	if out == nil {
		return nil
	}
	if takesRef {
		out = append(out, helpBlock{"", []helpRow{{"", refHelp}}})
	}
	return out
}

// refHelp is how a command finds the task a ref names.
const refHelp = "Task references can be a UUID prefix (`347e`) OR a case-insensitive substring of the title (`milk`). ID-prefix wins on hex-shaped queries so scripts stay deterministic. Ambiguous refs fail with exit code 2 and list each match with its short ID."

// agentHelpBlocks is `tjek help agents`: what a coding agent needs to work
// from the list, short enough to read on every start, or to paste into an
// AGENTS.md or CLAUDE.md. It names the agent reading it when tjek knows it.
func agentHelpBlocks() []helpBlock {
	name := "claude-2b91"
	if n, chat := agentName(); chat {
		name = n
	}
	return []helpBlock{
		{"tjek for coding agents: take a task, work on it, close it", []helpRow{
			{"tjek claim --next --json", "take the highest-ranked ready task nobody holds (exit 3: none free; --where '#work' narrows it)"},
			{"tjek show <id> --json", "read it: notes, comments, dependencies, subtasks"},
			{`tjek comment <id> "text"`, "say what you found or did (- reads it from stdin)"},
			{`tjek done <id> -m "why"`, "close it, which gives the claim back"},
			{"tjek release <id>", "or give it back unfinished"},
			{`tjek add "title" --json`, "add a task; with --request-id=ID a rerun after a timeout adds no second one"},
		}},
		{"", []helpRow{
			{"", "- Your claims and edits carry the name " + name + ", from your chat; nothing to set up. A claim lasts 30m (--ttl=2h for longer). Any change you make to the task renews it, as does claiming it again."},
			{"", "- Name tasks by ID or its first 8 characters: any other word is matched against the titles."},
			{"", "- Keep a title under 80 characters, or lists cut it off, and put the details in --note. Set --p=h for what must be done soon and --p=l for what can wait: tasks that are all medium cannot be ranked."},
			{"", "- What only the person can do (a decision, a password, something away from the computer) gets --tag=me and a comment saying what you need. claim --next passes it over."},
			{"", "- Exit codes: 0 ok, 1 error, 2 usage or an ambiguous ref, 3 not claimed (someone else holds it, or none is free)."},
			{"", `- With --json a failure prints {"error": ..., "exit_code": N} on stdout. JSON comes on one line when an agent runs tjek.`},
			{"", "- --read-only (or TJEK_READ_ONLY=1) refuses every command that would change anything."},
			{"", "- tjek help <command> shows one command; tjek help shows them all."},
		}},
	}
}

// ── shared helpers ───────────────────────────────────────────────────────────

// splitFlagsAndPositionals separates a CLI subcommand's argv into a flag-only
// slice (safe to pass to flag.Parse) and a positional-only slice (the title,
// etc). Go's stdlib flag package stops at the first non-flag token, so without
// this helper users would have to write `tjek add --p=h "Buy milk"` instead
// of the more natural `tjek add "Buy milk" --p=h`.
//
// Which flags consume the next arg when written without an embedded `=`
// (e.g. `--due tomorrow`) is derived from fs itself: every registered flag
// whose Value does not implement the stdlib's boolFlag interface takes a
// value, so there is no separate list to drift from the FlagSet. Callers must therefore define all flags on fs BEFORE calling this.
func splitFlagsAndPositionals(fs *flag.FlagSet, args []string) (flags, positionals []string) {
	valueFlags := make(map[string]bool)
	fs.VisitAll(func(f *flag.Flag) {
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !bf.IsBoolFlag() {
			valueFlags[f.Name] = true
		}
	})
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			// POSIX end-of-flags marker — everything after is positional.
			positionals = append(positionals, args[i+1:]...)
			return
		case a == "-":
			// Bare single dash is conventional stdin / "this position", not a
			// flag. Without this, `tjek comment <ref> -` would route the dash
			// into flag parsing and lose it before reaching the stdin reader.
			positionals = append(positionals, a)
		case strings.HasPrefix(a, "-"):
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") {
				continue // self-contained --key=value
			}
			if valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		default:
			positionals = append(positionals, a)
		}
	}
	return
}

// parsePriorityFlag is --p on add: a word it does not know is Medium, the
// default a new task would have had anyway.
func parsePriorityFlag(s string) todo.Priority {
	if p, ok := priorityFlagValue(s); ok {
		return p
	}
	return todo.PriorityMedium
}

// priorityFlagValue reads a --p value, reporting whether it knew the word.
func priorityFlagValue(s string) (todo.Priority, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "h", "high":
		return todo.PriorityHigh, true
	case "m", "med", "medium":
		return todo.PriorityMedium, true
	case "l", "low":
		return todo.PriorityLow, true
	}
	return todo.PriorityMedium, false
}

// parseSizeFlag is --size on add, lenient as parsePriorityFlag is.
func parseSizeFlag(s string) todo.Size {
	if z, ok := sizeFlagValue(s); ok {
		return z
	}
	return todo.SizeMedium
}

// sizeFlagValue reads a --size value, reporting whether it knew the word.
func sizeFlagValue(s string) (todo.Size, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "s", "small":
		return todo.SizeSmall, true
	case "m", "med", "medium":
		return todo.SizeMedium, true
	case "l", "large":
		return todo.SizeLarge, true
	}
	return todo.SizeMedium, false
}

// noPositionals refuses the words a verb that takes none was given, with hint
// (if any) saying what was probably meant. Ignoring them made `tjek list
// kitchen` list everything and `tjek tags --json` after a stray word print a
// table, with nothing said.
func noPositionals(verb string, words []string, hint string) bool {
	if len(words) == 0 {
		return true
	}
	fmt.Fprintf(os.Stderr, "tjek %s: unexpected argument %q", verb, words[0])
	if hint != "" {
		fmt.Fprintf(os.Stderr, "; %s", hint)
	}
	fmt.Fprintln(os.Stderr)
	return false
}

// emitJSON prints v as a command's --json result: indented for a person to
// read, and on one line for a coding agent (agentName), which reads every
// byte of it and pays for the indentation in tokens, a fifth of a task list.
func emitJSON(v any) int {
	enc := json.NewEncoder(os.Stdout)
	if n, _ := agentName(); n == "" {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func priorityLetter(p todo.Priority) string {
	switch p {
	case todo.PriorityHigh:
		return "H"
	case todo.PriorityLow:
		return "L"
	default:
		return "M"
	}
}

// printTaskTable renders rows as a fixed-column table. blocked marks the tasks
// waiting on an unfinished dependency: they sort last, and carry a ↧ before the
// title saying why they are down there.
func printTaskTable(rows []todo.Todo, blocked map[string]bool) {
	printTaskTableWide(rows, blocked, false, nil)
}

// printTaskTableWide is printTaskTable with the two time columns --wide adds:
// AGE (days since the task was created) and IDLE (days since it last changed).
// They are opt-in rather than always shown because they are review columns, not
// working ones — a daily `tjek list` doesn't need them, and every column costs
// width the title would otherwise have. A task in claims carries its holder
// before the title (claimedTitle).
func printTaskTableWide(rows []todo.Todo, blocked map[string]bool, wide bool, claims map[string]claim) {
	if len(rows) == 0 {
		fmt.Println("(no tasks)")
		return
	}
	now := time.Now()
	// Whole days, floored: "how long has this been sitting" is a question
	// about days, and rounding up would report a task edited an hour ago as
	// one day idle.
	days := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		d := int(now.Sub(t).Hours() / 24)
		if d < 0 {
			d = 0
		}
		return strconv.Itoa(d) + "d"
	}
	// Adaptive PROJ column: shown only when at least one row has a project,
	// width hugging the widest entry (capped at 15 so a long project name
	// can't crowd out the title). Omitted entirely when nothing has a
	// project, so the layout matches the pre-2026-06-18 output for
	// projectless boards.
	projW := 0
	for _, t := range rows {
		if w := len(t.Project); w > projW {
			projW = w
		}
	}
	if projW > 15 {
		projW = 15
	}
	if projW > 0 && projW < len("PROJ") {
		projW = len("PROJ")
	}
	// The time columns sit between DUE and PROJ: the row then reads
	// identifier, state, then everything time-shaped, then the labels.
	timeHdr, timeFmt := "", ""
	if wide {
		timeHdr = fmt.Sprintf("%-5s  %-5s  ", "AGE", "IDLE")
		timeFmt = "%-5s  %-5s  "
	}
	if projW > 0 {
		fmt.Printf("%-8s  %-3s  %-4s  %-3s  %-10s  %s%-*s  %s\n",
			"ID", "ST", "SIZE", "PRI", "DUE", timeHdr, projW, "PROJ", "TITLE")
	} else {
		fmt.Printf("%-8s  %-3s  %-4s  %-3s  %-10s  %s%s\n", "ID", "ST", "SIZE", "PRI", "DUE", timeHdr, "TITLE")
	}
	board := storedBoard()
	for _, t := range rows {
		// The TUI's status box, from the same function: one fact about where
		// the task stands. Blocked is not among them; these rows are already
		// sorted last.
		st := board.statusBox(&t)
		due := ""
		if !t.DueDate.IsZero() {
			due = t.DueDate.Format("02-01-06")
		}
		// Lowercase the size letter to match the TUI list column — uppercase
		// "M" looked like a hotkey hint.
		sz := strings.ToLower(t.Size.Letter())
		// Before the title, as in the TUI: it answers "can I pick this up?",
		// which is asked before the title has been read.
		title := claimedTitle(t.Title, claims, &t, now)
		if blocked[t.ID] {
			title = "↧ " + title
		}
		times := ""
		if wide {
			times = fmt.Sprintf(timeFmt, days(t.CreatedAt), days(t.ModifiedAt))
		}
		if projW > 0 {
			fmt.Printf("%-8s  %-3s  %-4s  %-3s  %-10s  %s%-*s  %s\n",
				t.ID[:8], st, sz, priorityLetter(t.Priority), due, times, projW, truncate(t.Project, projW), title)
		} else {
			fmt.Printf("%-8s  %-3s  %-4s  %-3s  %-10s  %s%s\n",
				t.ID[:8], st, sz, priorityLetter(t.Priority), due, times, title)
		}
	}
}

// claimedTitle is title with the holder of t's claim before it ("⚑ codex-1 ·
// "), as the tables print it: who is on a task is read before what it is.
func claimedTitle(title string, claims map[string]claim, t *todo.Todo, now time.Time) string {
	if c, ok := claimFor(claims, t, now); ok {
		return claimMark + " " + c.Holder + " · " + title
	}
	return title
}

// noteFlagText resolves a --note/--append-note flag value: the "-" sentinel
// reads the whole of r (piped or heredoc input for long notes), anything else
// is taken literally. Trailing newlines are trimmed like comment stdin input.
func noteFlagText(v string, r io.Reader) (string, error) {
	if v != "-" {
		return v, nil
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(normalizeNewlines(string(b)), "\n"), nil
}
