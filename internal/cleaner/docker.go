// Copyright 2026 Кислов Роман Сергеевич
// SPDX-License-Identifier: Apache-2.0

package cleaner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type DockerDisk struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	Logical     int64  `json:"logical"`
	fingerprint string
}
type DockerReport struct {
	Disks    []DockerDisk `json:"disks"`
	Warnings []string     `json:"warnings"`
	Running  bool         `json:"running"`
	Total    int64        `json:"total"`
}

func dockerIsRunning() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/bin/ps", "-axo", "comm=").Output()
	if err != nil {
		return true, fmt.Errorf("не удалось проверить процессы Docker: %w", err)
	}
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		base := filepath.Base(line)
		if strings.Contains(line, "/Docker.app/") || strings.HasPrefix(base, "com.docker.") || base == "vpnkit" {
			return true, nil
		}
	}
	return false, nil
}

func dockerFileClosed(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "--", path)
	checkErr := cmd.Run()
	if exit, ok := checkErr.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		return fmt.Errorf("не удалось подтвердить, что диск Docker закрыт")
	}
	return nil
}

func (e *Engine) ScanDocker() DockerReport {
	e.dockerSnapshot = make(map[string]DockerDisk)
	r := DockerReport{Disks: []DockerDisk{}, Warnings: []string{}}
	var err error
	r.Running, err = e.dockerBusy()
	if err != nil {
		r.Warnings = append(r.Warnings, err.Error())
	}
	if err := safePath(e.dockerRoot); err != nil {
		if !os.IsNotExist(err) {
			r.Warnings = append(r.Warnings, err.Error())
		}
		return r
	}
	err = filepath.WalkDir(e.dockerRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			r.Warnings = append(r.Warnings, walkErr.Error())
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Name() != "Docker.raw" && d.Name() != "Docker.qcow2" {
			return nil
		}
		if err := safePath(path); err != nil {
			r.Warnings = append(r.Warnings, err.Error())
			return nil
		}
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() {
			return nil
		}
		_, _, _, fingerprint, err := inspect(path)
		if err != nil {
			r.Warnings = append(r.Warnings, err.Error())
			return nil
		}
		stat, ok := st.Sys().(*syscall.Stat_t)
		if !ok || stat.Nlink != 1 {
			r.Warnings = append(r.Warnings, path+": неожиданные ссылки или метаданные")
			return nil
		}
		id := make([]byte, 16)
		if _, err := rand.Read(id); err != nil {
			return err
		}
		disk := DockerDisk{hex.EncodeToString(id), path, stat.Blocks * 512, st.Size(), fingerprint}
		e.dockerSnapshot[disk.ID] = disk
		r.Disks = append(r.Disks, disk)
		r.Total += disk.Bytes
		return nil
	})
	if err != nil {
		r.Warnings = append(r.Warnings, err.Error())
	}
	return r
}

func (e *Engine) CleanDocker(ids []string, confirmation string) Result {
	r := Result{Moved: []string{}, Failed: []Failure{}}
	if confirmation != "УДАЛИТЬ DOCKER" {
		r.Failed = append(r.Failed, Failure{"", "Для полного удаления данных введите УДАЛИТЬ DOCKER"})
		return r
	}
	if busy, err := e.dockerBusy(); busy || err != nil {
		r.Failed = append(r.Failed, Failure{"", "Закройте Docker Desktop перед очисткой; состояние процессов должно быть доступно"})
		return r
	}
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		disk, ok := e.dockerSnapshot[id]
		if !ok {
			r.Failed = append(r.Failed, Failure{id, "Диск отсутствует в текущем сканировании Docker"})
			continue
		}
		err := safePath(disk.Path)
		if err == nil {
			relative, relErr := filepath.Rel(e.dockerRoot, disk.Path)
			if relErr != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
				err = fmt.Errorf("диск вне разрешённой папки Docker")
			}
		}
		if err == nil {
			_, _, _, fingerprint, inspectErr := inspect(disk.Path)
			err = inspectErr
			if err == nil && fingerprint != disk.fingerprint {
				err = fmt.Errorf("диск Docker изменился; повторите сканирование")
			}
		}
		if err == nil {
			err = e.dockerClosed(disk.Path)
		}
		if err == nil {
			if busy, checkErr := e.dockerBusy(); busy || checkErr != nil {
				err = fmt.Errorf("Docker запущен во время проверки")
			}
		}
		if err == nil {
			if pathErr := safePath(disk.Path); pathErr != nil {
				err = pathErr
			} else {
				_, _, _, fingerprint, inspectErr := inspect(disk.Path)
				err = inspectErr
				if err == nil && fingerprint != disk.fingerprint {
					err = fmt.Errorf("диск изменился во время проверки")
				}
			}
		}
		if err == nil {
			err = os.Remove(disk.Path)
		}
		if err != nil {
			r.Failed = append(r.Failed, Failure{id, err.Error()})
			continue
		}
		r.Moved = append(r.Moved, id)
		r.Bytes += disk.Bytes
		delete(e.dockerSnapshot, id)
	}
	return r
}
