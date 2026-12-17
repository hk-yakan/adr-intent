package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"unicode/utf8"

	"github.com/hk-yakan/adr-intent/internal/adrintent"
)

func readTranscript(in io.Reader) ([]byte, error) {
	// Avoid waiting for interactive input when no history was piped.
	if file, ok := in.(*os.File); ok {
		info, err := file.Stat()
		if err != nil {
			return nil, errors.New("標準入力を確認できません")
		}
		if info.Mode()&os.ModeCharDevice != 0 {
			return nil, errors.New("会話履歴が渡されていません")
		}
	}
	data, err := io.ReadAll(io.LimitReader(in, maxInputFileBytes+1))
	if err != nil {
		return nil, errors.New("標準入力から会話履歴を読み取れません")
	}
	return data, nil
}

func decodeTranscript(data []byte) (adrintent.History, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return adrintent.History{}, errors.New("会話履歴が渡されていません")
	}
	if len(data) > maxInputFileBytes {
		return adrintent.History{}, errors.New("会話履歴が 256 KiB を超えています")
	}
	if !utf8.Valid(data) {
		return adrintent.History{}, errors.New("会話履歴は UTF-8 で指定してください")
	}
	history, err := adrintent.DecodeLive(bytes.NewReader(data))
	if err != nil {
		return adrintent.History{}, errors.New("会話履歴の構造または境界を確認できません")
	}
	return history, nil
}
