package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var errStore = errors.New("SecretSpec の keyring または配布物を確認できません")
var errMissing = errors.New("未登録")
var version = "dev"

func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errors.New("ホームディレクトリを確認できません")
	}
	return filepath.Join(home, ".config", "adr-intent"), nil
}
func valid(p string) bool { return p == "openai" || p == "gemini" }
func providerName(p string) (string, error) {
	if p == "" {
		dir, err := configDir()
		if err != nil {
			return "", err
		}
		b, err := os.ReadFile(filepath.Join(dir, "config.toml"))
		if errors.Is(err, os.ErrNotExist) {
			return "gemini", nil
		}
		if err != nil {
			return "", err
		}
		for _, name := range []string{"gemini", "openai"} {
			if strings.TrimSpace(string(b)) == strings.TrimSpace(configText(name)) {
				return name, nil
			}
		}
	}
	if !valid(p) {
		return "", errors.New("provider は gemini または openai を指定してください")
	}
	return p, nil
}
func configText(p string) string { return fmt.Sprintf("[decision]\nprovider = %q\n", p) }
func saveProvider(p string) error {
	if !valid(p) {
		return errors.New("提供者が不正です")
	}
	dir, err := configDir()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".provider-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(configText(p))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "config.toml"))
}
func prompt(label string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", errors.New("利用者の端末で実行してください")
	}
	defer tty.Close()
	fmt.Fprint(tty, label)
	line, e := bufio.NewReader(io.LimitReader(tty, 4096)).ReadString('\n')
	if e != nil {
		return "", errors.New("入力を中止しました")
	}
	return strings.TrimSpace(line), nil
}
func manage(args []string, out io.Writer) error {
	return manageWithStatus(args, out, func(provider string) error {
		_, err := credential(provider, "status")
		return err
	})
}

func manageWithStatus(args []string, out io.Writer, status func(string) error) error {
	switch strings.Join(args, " ") {
	case "version":
		fmt.Fprintln(out, version)
		return nil
	case "config show", "doctor", "auth status":
		p, err := providerName(os.Getenv("ADR_INTENT_PROVIDER"))
		if err != nil {
			return err
		}
		fmt.Fprint(out, configText(p))
		if args[0] == "config" {
			return nil
		}
		providers := []string{p}
		if args[0] == "auth" {
			providers = []string{"gemini", "openai"}
		}
		for _, name := range providers {
			err := status(name)
			if err != nil {
				fmt.Fprintln(out, name, err)
			} else {
				fmt.Fprintln(out, name, "登録済み")
			}
			if err != nil && (args[0] == "doctor" || !errors.Is(err, errMissing)) {
				return err
			}
		}
		return nil
	case "setup":
		p, err := prompt("提供者 [gemini/openai] (既定 gemini) > ")
		if err != nil {
			return err
		}
		if p == "" {
			p = "gemini"
		}
		if !valid(p) {
			return errStore
		}
		if err = status(p); errors.Is(err, errMissing) {
			err = register(p)
		}
		if err != nil {
			return err
		}
		return saveProvider(p)
	}
	if len(args) == 4 && args[0] == "config" && args[1] == "set" && args[2] == "provider" {
		return saveProvider(args[3])
	}
	if len(args) == 3 && args[0] == "auth" && valid(args[2]) {
		if args[1] == "set" {
			return register(args[2])
		}
		if args[1] == "remove" {
			answer, err := prompt(args[2] + " の共有キー（評価環境も使用）を削除する場合は remove > ")
			if err != nil || answer != "remove" {
				return errors.New("削除を中止しました")
			}
			_, err = credential(args[2], "remove")
			return err
		}
	}
	return errors.New("使用法: adr-intent setup | config show | config set provider <提供者> | auth status | auth set/remove <提供者> | doctor | version | evaluate")
}
func register(p string) error {
	if !valid(p) {
		return errors.New("提供者が不正です")
	}
	_, err := credential(p, "set")
	return err
}
