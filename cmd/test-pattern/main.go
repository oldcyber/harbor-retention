// cmd/test-pattern/main.go
package main

import (
	"fmt"
	"os"
	"regexp"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: test-pattern '<pattern>' <tag1> [tag2] ...")
		os.Exit(1)
	}

	patternStr := os.Args[1]
	pattern, err := regexp.Compile(patternStr)
	if err != nil {
		fmt.Printf("Invalid pattern: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Pattern: %s\n", patternStr)
	fmt.Println("Results:")
	for _, tag := range os.Args[2:] {
		matches := pattern.MatchString(tag)
		status := "❌ NO"
		if matches {
			status = "✅ YES"
		}
		fmt.Printf("  %s %s\n", status, tag)
	}
}
