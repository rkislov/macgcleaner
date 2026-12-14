// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

package cleaner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

var ErrAuthorizationCancelled = errors.New("системная авторизация отменена; дальнейшая очистка остановлена")

// The native helper invokes system authorization for a bounded OS move command.
// This Go process never receives a password or runs with elevated privileges.
func moveToTrashAuthorized(path string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	helper := filepath.Join(filepath.Dir(executable), "trash-helper")
	var response, stderr bytes.Buffer
	command := exec.Command(helper, path)
	command.Stdout = &response
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("не удалось выполнить системный перенос в Корзину: %w", err)
	}
	return decodeTrashResponse(response.Bytes())
}

func decodeTrashResponse(data []byte) error {
	var response struct {
		Moved     bool   `json:"moved"`
		Error     string `json:"error"`
		Cancelled bool   `json:"cancelled"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return fmt.Errorf("не удалось прочитать ответ системного переноса: %w", err)
	}
	if response.Cancelled {
		return ErrAuthorizationCancelled
	}
	if !response.Moved {
		if response.Error == "" {
			response.Error = "Системный перенос не подтвердил перемещение файла в Корзину"
		}
		return fmt.Errorf("Корзина: %s", response.Error)
	}
	return nil
}
