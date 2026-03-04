package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/chzyer/readline"
	"github.com/google/shlex"
)

type BuiltinCompleter struct {
	builtins   []string
	lastPrefix string
}

var _ = fmt.Print
var historyFile string
var commandHistory []string
var lastSavedIndex int

func main() {

	historyFile = os.Getenv("HISTFILE")
	if historyFile == "" {
		historyFile = "/tmp/.myshell_history"
	}

	loadHistoryFromFile(historyFile)

	completer := &BuiltinCompleter{
		builtins: []string{"echo", "exit", "history"},
	}

	rl, err := readline.NewEx(&readline.Config{
		Prompt:          "$ ",
		AutoComplete:    completer,
		HistoryFile:     historyFile, // caminho temporário, evita erro de permissão
		HistoryLimit:    1000,
		InterruptPrompt: "^C",
	})

	if err != nil {
		fmt.Fprintln(os.Stderr, "Error initializing readline", err)
		os.Exit(1)
	}

	defer rl.Close()

	for {
		line, err := rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt || err == io.EOF {
				break
			}
			fmt.Println(os.Stderr, "Read error", err)
			continue
		}

		command := strings.TrimSpace(line)
		if command == "" {
			continue
		}

		commandHistory = append(commandHistory, command)
		rl.SaveHistory(command)

		if strings.Contains(command, "|") {
			handlePipeline(command)
			continue
		}

		parts, err := shlex.Split(command)
		cmd := parts[0]
		args := parts[1:]

		args, stdoutFile, stderrFile, err := handleRedirection(args)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}

		out := os.Stdout
		errOut := os.Stderr
		if stdoutFile != nil {
			out = stdoutFile
		}
		if stderrFile != nil {
			errOut = stderrFile
		}

		switch cmd {
		case "exit":
			saveHistoryToFile(historyFile)
			os.Exit(0)
		case "echo":
			fmt.Fprintln(out, strings.Join(args, " "))
		case "pwd":
			dir, err := os.Getwd()
			if err != nil {
				fmt.Fprintf(errOut, "Error getting current directory: %s\n", err)
			} else {
				fmt.Fprintln(out, dir)
			}
		case "type":
			if len(args) == 0 {
				fmt.Fprintln(out, "type: missing operand")
				continue
			}
			handleType(args[0], os.Stdout)
		case "cd":
			handleCd(args)
		case "history":

			if len(args) == 2 && args[0] == "-r" {
				loadHistoryFromFile(args[1])
				continue
			}
			if len(args) == 2 && args[0] == "-w" {
				saveHistoryToFile(args[1])
				continue
			}
			if len(args) == 2 && args[0] == "-a" {
				appendHistoryToFile(args[1])
				continue
			}
			limit := len(commandHistory)
			if len(args) == 1 {
				n, err := strconv.Atoi(args[0])
				if err == nil && n < limit {
					limit = n
				}
			}

			start := len(commandHistory) - limit

			if start < 0 {
				start = 0
			}

			for i := start; i < len(commandHistory); i++ {
				fmt.Fprintf(out, "    %d  %s\n", i+1, commandHistory[i])
			}
		default:
			execPath := findExecutable(cmd)
			if execPath == "" {
				fmt.Fprintln(out, command+": command not found")
				continue
			}
			runExternal(execPath, args, stdoutFile, stderrFile)
		}

	}
}

func loadHistoryFromFile(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}

	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			commandHistory = append(commandHistory, line)
		}
	}
}

func saveHistoryToFile(path string) {
	f, err := os.Create(path)
	if err != nil {
		return
	}

	defer f.Close()

	for _, entry := range commandHistory {
		fmt.Fprintln(f, entry)
	}
}
func appendHistoryToFile(path string) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "history -a: cannot open %s\n", path)
		return
	}
	defer f.Close()

	for i := lastSavedIndex; i < len(commandHistory); i++ {
		fmt.Fprintln(f, commandHistory[i])
	}

	lastSavedIndex = len(commandHistory)
}

func handleRedirection(args []string) ([]string, *os.File, *os.File, error) {
	var stdoutFile, stderrFile *os.File

	finalArgs := []string{}

	for i := 0; i < len(args); i++ {

		arg := args[i]
		switch arg {
		case ">", "1>":
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("missing file after >")
			}
			f, err := os.Create(args[i+1])
			if err != nil {
				return nil, nil, nil, err
			}
			stdoutFile = f
			i++
		case ">>", "1>>":
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("missing file after >>")
			}
			f, err := os.OpenFile(args[i+1], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err != nil {
				return nil, nil, nil, err
			}
			stdoutFile = f
			i++
		case "2>":
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("missing file after 2>")
			}
			f, err := os.Create(args[i+1])
			if err != nil {
				return nil, nil, nil, err
			}
			stderrFile = f
			i++

		case "2>>":
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("missing file after 2>>")
			}
			f, err := os.OpenFile(args[i+1], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err != nil {
				return nil, nil, nil, err
			}
			stderrFile = f
			i++
		default:
			finalArgs = append(finalArgs, arg)
		}
	}

	return finalArgs, stdoutFile, stderrFile, nil
}

func handleCd(args []string) {
	if len(args) == 0 {
		return
	}

	path := args[0]

	currentDir, _ := os.Getwd()
	if path == "~" {
		path = os.Getenv("HOME")
	}

	// print(currentDir)

	if err := os.Chdir(path); err != nil {
		fmt.Printf("cd: %s: No such file or directory\n", path)
		_ = os.Chdir(currentDir)
	}
}

func runExternal(path string, args []string, stdoutFile, stderrFile *os.File) {
	cmd := exec.Command(path, args...)
	cmd.Args = append([]string{filepath.Base(path)}, args...)

	if stdoutFile != nil {
		cmd.Stdout = stdoutFile
	} else {
		cmd.Stdout = os.Stdout
	}

	if stderrFile != nil {
		cmd.Stderr = stderrFile
	} else {
		cmd.Stderr = os.Stderr
	}

	cmd.Stdin = os.Stdin

	_ = cmd.Run()

	if stdoutFile != nil {
		stdoutFile.Close()
	}
	if stderrFile != nil && stderrFile != stdoutFile {
		stderrFile.Close()
	}
}

func findExecutable(cmd string) string {

	pathEnv := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(pathEnv) {
		fullPath := filepath.Join(dir, cmd)
		info, err := os.Stat(fullPath)
		if err != nil {
			continue
		}

		if !info.IsDir() && info.Mode()&0111 != 0 {
			return fullPath
		}
	}
	return ""
}

func handleType(cmd string, out io.Writer) {

	builtins := map[string]bool{
		"echo":    true,
		"exit":    true,
		"type":    true,
		"pwd":     true,
		"cd":      true,
		"history": true,
	}

	if builtins[cmd] {
		fmt.Fprintln(out, cmd+" is a shell builtin")
		return
	}

	execPath := findExecutable(cmd)
	if execPath != "" {
		fmt.Fprintf(out, "%s is %s \n", cmd, execPath)
		return
	}

	fmt.Fprintf(out, "%s: not found\n", cmd)

}

func handlePipeline(fullCommand string) {
	stages := strings.Split(fullCommand, "|")
	num := len(stages)
	if num < 2 {
		return
	}

	pipes := make([][2]*os.File, num-1)
	for i := 0; i < num-1; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			fmt.Fprintf(os.Stderr, "pipe error: %v\n", err)
			return
		}
		pipes[i][0] = r
		pipes[i][1] = w
	}

	cmds := make([]*exec.Cmd, num)

	for i := 0; i < num; i++ {
		segment := strings.TrimSpace(stages[i])
		parts, err := shlex.Split(segment)
		if err != nil || len(parts) == 0 {
			return
		}
		cmdName := parts[0]
		args := parts[1:]

		var stdin io.Reader = os.Stdin
		var stdout io.Writer = os.Stdout

		if i > 0 {
			stdin = pipes[i-1][0]
		}
		if i < num-1 {
			stdout = pipes[i][1]
		}

		if isBuiltin(cmdName) {
			runBuiltinInPipeline(cmdName, args, stdin, stdout)
			cmds[i] = nil
			continue
		}

		cmd := exec.Command(cmdName, args...)
		cmd.Stdin = stdin
		cmd.Stdout = stdout
		cmd.Stderr = os.Stderr
		cmds[i] = cmd
	}

	for _, cmd := range cmds {
		if cmd != nil {
			if err := cmd.Start(); err != nil {
				fmt.Fprintf(os.Stderr, "error starting %s: %v\n", cmd.Path, err)
				return
			}
		}
	}

	for i := 0; i < num-1; i++ {
		_ = pipes[i][0].Close()
		_ = pipes[i][1].Close()
	}

	for _, cmd := range cmds {
		if cmd != nil {
			_ = cmd.Wait()
		}
	}
}

func runBuiltinInPipeline(cmd string, args []string, stdin io.Reader, stdout io.Writer) {
	switch cmd {
	case "echo":
		fmt.Fprintln(stdout, strings.Join(args, " "))

	case "pwd":
		dir, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stdout, "Error getting current directory")
			return
		}
		fmt.Fprintln(stdout, dir)
	case "type":
		if len(args) == 0 {
			fmt.Fprintln(stdout, "type: missing operando")
			return
		}
		handleType(args[0], stdout)
	case "history":
		fmt.Fprintln(stdout, "history is a shell builtin")
	case "exit":
		os.Exit(0)
	default:
	}
}

func isBuiltin(cmd string) bool {
	switch cmd {
	case "echo", "pwd", "type", "exit", "cd", "history":
		return true
	default:
		return false
	}
}

func (b *BuiltinCompleter) Do(line []rune, pos int) ([][]rune, int) {
	input := string(line[:pos])

	lastSpace := strings.LastIndexAny(input, " \t")
	current := input
	if lastSpace != -1 {
		current = input[lastSpace+1:]
	}

	isCommand := !strings.Contains(input, " ")

	matches := []string{}

	if isCommand {

		for _, cmd := range b.builtins {
			if strings.HasPrefix(cmd, current) {
				matches = append(matches, cmd)
			}
		}

		pathEnv := os.Getenv("PATH")
		for _, dir := range filepath.SplitList(pathEnv) {
			files, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() {
					continue
				}
				name := f.Name()
				if strings.HasPrefix(name, current) {
					info, err := os.Stat(filepath.Join(dir, name))
					if err == nil && info.Mode()&0111 != 0 {
						matches = append(matches, name)
					}
				}
			}
		}
	} else {

		dirPart := "."
		prefix := current

		if idx := strings.LastIndex(current, "/"); idx != -1 {
			dirPart = current[:idx+1] // inclui a barra final
			prefix = current[idx+1:]  // parte após o diretório
		}

		files, err := os.ReadDir(dirPart)
		if err == nil {
			for _, f := range files {
				if strings.HasPrefix(f.Name(), prefix) {
					fullPath := filepath.Join(dirPart, f.Name())
					matches = append(matches, fullPath)
				}
			}
		}
	}

	uniq := make(map[string]bool)
	unique := []string{}
	for _, m := range matches {
		if !uniq[m] {
			uniq[m] = true
			unique = append(unique, m)
		}
	}

	if len(unique) == 0 {
		fmt.Print("\x07")
		return nil, 0
	}

	if len(unique) == 1 {
		item := unique[0]

		isDir := false
		info, err := os.Stat(item)
		if err == nil && info.IsDir() {
			isDir = true
		}

		var suffix string
		if isDir {
			suffix = item[len(current):] + "/"
		} else {
			suffix = item[len(current):] + " "
		}

		b.lastPrefix = ""
		return [][]rune{[]rune(suffix)}, 0
	}

	common := commonPrefix(unique)
	if len(common) > len(current) {
		suffix := common[len(current):]
		b.lastPrefix = ""
		return [][]rune{[]rune(suffix)}, 0
	}

	if b.lastPrefix != current {
		b.lastPrefix = current
		fmt.Print("\x07")
		return nil, 0
	}

	// segundo TAB → listar matches
	b.lastPrefix = ""
	sort.Strings(unique)

	fmt.Println()

	// marcar diretórios com '/'
	for i, m := range unique {
		info, err := os.Stat(m)
		if err == nil && info.IsDir() {
			unique[i] = m + "/"
		}
	}
	fmt.Println(strings.Join(unique, "  "))

	fmt.Printf("$ %s", input)

	return nil, 0

}

func commonPrefix(list []string) string {
	if len(list) == 0 {
		return ""
	}
	prefix := list[0]
	for _, s := range list[1:] {
		for !strings.HasPrefix(s, prefix) {
			if len(prefix) == 0 {
				return ""
			}
			prefix = prefix[:len(prefix)-1]
		}
	}
	return prefix
}
