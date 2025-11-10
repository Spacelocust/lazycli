package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
)

func main() {
	// Check if data is being piped to stdin
	stat, _ := os.Stdin.Stat()
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		// Data is being piped
		fmt.Println("=== Reading from pipe ===")
		// readFromPipe()
		readFromPipeByLine()
	} else {
		// No piped data
		fmt.Println("No piped input detected.")
		fmt.Println("Usage: docker ps | ./my-app")
		fmt.Println("   or: docker ps > output.txt && ./my-app < output.txt")
	}
}

// readFromPipe reads all data from stdin
func readFromPipe() {
	// Method 1: Read all at once
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatalf("Error reading from stdin: %v", err)
	}

	values := strings.Split(string(data), " ")

	for _, value := range values {
		println(value)
	}
}

func readFromPipeByLine() {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("Enter text (press Ctrl+D to finish):")

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			break // Exit loop on error, typically EOF (Ctrl+D)
		}
		fmt.Printf("You entered: %s", line)
	}

	fmt.Println("Finished reading.")
}
