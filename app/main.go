package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/chzyer/readline"
	"github.com/google/shlex"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

func main() {
	builtins := []string{"echo", "exit"}

	rl, err := readline.NewEx(&readline.Config{
		Prompt: "$ ",
		AutoComplete: readline.NewPrefixCompleterFunc(func(line string) []string {
			for _, b := range builtins {
				if strings.HasPrefix(b, line) {
					return []string{b + " "}
				}
			}
			// Nenhum match → emite campainha
			fmt.Print("\x07")
			return nil
		}),
		HistoryLimit: -1,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error initializing readline:", err)
		os.Exit(1)
	}
	defer rl.Close()

	_ = os.Chdir("/app")

	for {
		line, err := rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt || err == io.EOF {
				break
			}
			fmt.Fprintln(os.Stderr, "Read error:", err)
			continue
		}

		command := strings.TrimSpace(line)
		if command == "" {
			continue
		}

		parts, err := shlex.Split(command)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Parse error:", err)
			continue
		}

		cmd := parts[0]
		args := parts[1:]

		switch cmd {
		case "exit":
			os.Exit(0)
		case "echo":
			fmt.Println(strings.Join(args, " "))
		default:
			fmt.Println(command + ": command not found")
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
