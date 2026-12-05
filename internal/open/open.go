// Package open launches external programs: the browser/system opener and
// the user's editor.
package open

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// External opens target (URL or file) with the system opener, detached.
func External(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Editor returns the editor command line from override, $VISUAL, $EDITOR or a
// fallback.
func Editor(override string) string {
	for _, e := range []string{override, os.Getenv("VISUAL"), os.Getenv("EDITOR")} {
		if strings.TrimSpace(e) != "" {
			return e
		}
	}
	for _, e := range []string{"nvim", "vim", "vi"} {
		if _, err := exec.LookPath(e); err == nil {
			return e
		}
	}
	return "vi"
}

// editors that accept "+N" to jump to a line.
var lineArg = map[string]bool{
	"vi": true, "vim": true, "nvim": true, "nano": true, "emacs": true, "micro": true,
	"hx": true, "helix": true, "kak": true, "mg": true, "joe": true, "ne": true,
}

// shellLine builds "editor [+line] 'path'" for sh -c.
func shellLine(editor, path string, line int) string {
	s := editor
	fields := strings.Fields(editor)
	if len(fields) > 0 && lineArg[filepath.Base(fields[0])] && line > 0 {
		s += " +" + strconv.Itoa(line)
	}
	return s + " " + quote(path)
}

// EditorCmd returns a command that edits path at 1-based line.
func EditorCmd(editor, path string, line int) *exec.Cmd {
	return exec.Command("sh", "-c", shellLine(editor, path, line))
}

// TmuxSplit opens the editor in a new tmux pane beside the current one.
func TmuxSplit(editor, path string, line int) error {
	if os.Getenv("TMUX") == "" {
		return errors.New("not inside tmux")
	}
	return exec.Command("tmux", "split-window", "-h", "-c", filepath.Dir(path), shellLine(editor, path, line)).Run()
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
