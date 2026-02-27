package main

import (
	"bufio"
	"fmt"
	"os"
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
			if arg == "echo" || arg == "exit" || arg == "type" {
				fmt.Println(arg + " is a shell builtin")
			} else {
				fmt.Println(arg + " not found\n")
			}
			continue
		}

		fmt.Println(command + ": command not found")

	}
}
