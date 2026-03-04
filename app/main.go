package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/chzyer/readline"
	"github.com/google/shlex"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

type BuiltinCompleter struct {
	builtins   []string
	lastPrefix string
}

func (b *BuiltinCompleter) Do(line []rune, pos int) ([][]rune, int) {
	input := string(line[:pos])

	// 1️⃣ Captura o "token" atual (última palavra ou argumento)
	// (não confia apenas em strings.Fields, pois isso quebra em aspas)
	lastSpace := strings.LastIndexAny(input, " \t")
	current := input
	if lastSpace != -1 {
		current = input[lastSpace+1:]
	}

	// 2️⃣ Verifica se é o primeiro token → comando
	isCommand := !strings.Contains(input, " ")

	// 3️⃣ Coleta correspondências
	matches := []string{}

	if isCommand {
		// builtins
		for _, cmd := range b.builtins {
			if strings.HasPrefix(cmd, current) {
				matches = append(matches, cmd)
			}
		}

		// executáveis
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
		// ---- 2️⃣ Filename completion (com suporte a subdiretórios) ----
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

	// 4️⃣ remove duplicatas
	uniq := make(map[string]bool)
	unique := []string{}
	for _, m := range matches {
		if !uniq[m] {
			uniq[m] = true
			unique = append(unique, m)
		}
	}

	// 5️⃣ nenhum match → bell
	if len(unique) == 0 {
		fmt.Print("\x07")
		return nil, 0
	}

	// 6️⃣ único match → completa + espaço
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

	// 7️⃣ múltiplos matches → partial completion
	common := commonPrefix(unique)
	if len(common) > len(current) {
		suffix := common[len(current):]
		b.lastPrefix = ""
		return [][]rune{[]rune(suffix)}, 0
	}

	// ---- 8️⃣ Múltiplos sem prefixo comum → comportamento duplo TAB ----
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

	// exibir separados por dois espaços
	fmt.Println(strings.Join(unique, "  "))

	// reimprimir o prompt e o input original
	fmt.Printf("$ %s", input)

	return nil, 0

}

// Prefixo comum entre strings (usado para partial completion)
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

func main() {

	completer := &BuiltinCompleter{
		builtins: []string{"echo", "exit"},
	}

	rl, err := readline.NewEx(&readline.Config{
		Prompt:       "$ ",
		AutoComplete: completer,
		HistoryLimit: -1,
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
			handleType(args[0])
		case "cd":
			handleCd(args)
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

func handleType(cmd string) {

	builtins := map[string]bool{
		"echo": true,
		"exit": true,
		"type": true,
		"pwd":  true,
		"cd":   true,
	}

	if builtins[cmd] {
		fmt.Println(cmd + " is a shell builtin")
		return
	}

	execPath := findExecutable(cmd)
	if execPath != "" {
		fmt.Printf("%s is %s \n", cmd, execPath)
		return
	}

	fmt.Printf("%s: not found\n", cmd)

}
