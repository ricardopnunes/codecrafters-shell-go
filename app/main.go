package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

func main() {
	reader := bufio.NewReader(os.Stdin)

	for true {
		// TODO: Uncomment the code below to pass the first stage
		fmt.Print("$ ")

		command, err := reader.ReadString('\n')

		if err != nil {
			fmt.Fprintln(os.Stderr, "Error reading input:", err)
			os.Exit(1)
		}

		command = strings.TrimSpace(command)

		// if command == "" {
		// 	continue
		// }

		if command == "exit" {
			os.Exit(0)
		}

		if strings.HasPrefix(command, "echo ") {
			fmt.Println(command[5:])
			continue
		}
		if strings.HasPrefix(command, "type ") {
			arg := strings.TrimSpace(command[5:])
			handleType(arg)
			continue
		}

		fmt.Println(command + ": command not found")

	}
}

func handleType(cmd string) {

	builtins := map[string]bool{
		"echo": true,
		"exit": true,
		"type": true,
	}

	if builtins[cmd] {
		fmt.Println(cmd + " is a shell builtin")
		return
	}

	pathEnv := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(pathEnv) {
		fullPath := filepath.Join(dir, cmd)
		info, err := os.Stat(fullPath)
		if err != nil {
			continue
		}

		if !info.IsDir() && info.Mode()&0111 != 0 {
			fmt.Printf("%s is %s\n", cmd, fullPath)
			return
		}
	}
	fmt.Printf("%s: not found\n", cmd)
}
