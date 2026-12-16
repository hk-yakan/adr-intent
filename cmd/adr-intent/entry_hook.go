//go:build adrhook

package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		_ = warnHook(os.Stdout, "Hook の引数を確認できません。")
		return
	}
	if err := hook(os.Args[1], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
