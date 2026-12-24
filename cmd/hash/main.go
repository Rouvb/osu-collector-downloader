// Command hash is the standalone text digest utility from the original test.py.
package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
)

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 16<<20)
	for {
		fmt.Print("Enter text to hash: ")
		if !in.Scan() {
			break
		}
		fmt.Printf("%x\n", sha256.Sum256(in.Bytes()))
	}
	if err := in.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
