// Command hash-password prints the argon2id hash of a password read from
// standard input, for ADMIN_PASSWORD_HASH:
//
//	go run ./cmd/hash-password
//
// The password is read from stdin rather than taken as an argument, so it does
// not end up in the shell history or the process list.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/alexedwards/argon2id"
)

// minPasswordLength keeps the one admin password out of easy guessing range.
const minPasswordLength = 12

func main() {
	fmt.Fprint(os.Stderr, "password: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(os.Stderr, "cannot read password:", err)
		os.Exit(1)
	}
	password := strings.TrimRight(line, "\r\n")
	if len(password) < minPasswordLength {
		fmt.Fprintf(os.Stderr, "password must be at least %d characters\n", minPasswordLength)
		os.Exit(1)
	}

	hash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot hash password:", err)
		os.Exit(1)
	}
	fmt.Println(hash)
}
