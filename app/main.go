package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/shlex"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

func main() {
	reader := bufio.NewReader(os.Stdin)

	_ = os.Chdir("/app")
	for true {
		// TODO: Uncomment the code below to pass the first stage
		fmt.Print("$ ")

		command, err := reader.ReadString('\n')

		if err != nil {
			fmt.Fprintln(os.Stderr, "Error reading input:", err)
			os.Exit(1)
		}

		command = strings.TrimSpace(command)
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

		// cria helpers para escrever respeitando redirecionamento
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
				fmt.Fprintf(errOut, "Error getting current directory: %s", err)
			} else {
				fmt.Fprintln(out, dir)
			}
		case "type":
			if len(args) == 0 {
				fmt.Println("type: missing operand")
				continue
			}
			handleType(args[0])

		case "cd":
			handleCd(args)
		default:
			args, stdoutFile, stderrFile, err := handleRedirection(args)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}

			execPath := findExecutable(cmd)
			if execPath == "" {
				fmt.Println(command + ": command not found")
				continue
			}

			runExternal(execPath, args, stdoutFile, stderrFile)

		}
		if stdoutFile != nil {
			stdoutFile.Close()
		}
		if stderrFile != nil && stderrFile != stdoutFile {
			stderrFile.Close()
		}
	}
}

func handleRedirection(args []string) ([]string, *os.File, *os.File, error) {
	var stdoutFile, stderrFile *os.File

	finalArgs := []string{}

	for i := 0; i < len(args); i++ {

		arg := args[i]
		switch arg {
		case ">":
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("missing file after >")
			}
			f, err := os.Create(args[i+1])
			if err != nil {
				return nil, nil, nil, err
			}
			stdoutFile = f
			i++
		case ">>":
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

	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running %s: %v\n", path, err)
	}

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
