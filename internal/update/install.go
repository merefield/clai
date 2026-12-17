package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/merefield/clai"
)

func updateEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		return strings.HasPrefix(name, "CLAI_") || strings.HasPrefix(name, "OPENAI_") || strings.HasPrefix(name, "ANTHROPIC_") ||
			strings.HasSuffix(name, "_API_KEY") || name == "GH_TOKEN" || name == "GITHUB_TOKEN" ||
			name == "TAR_OPTIONS" || name == "BASH_ENV" || name == "ENV"
	})
}

func installUpdate(ctx context.Context, path string, target os.FileInfo, tag string, stdout, stderr io.Writer) error {
	dir := filepath.Dir(path)
	if runtime.GOOS != "windows" {
		// The Unix installer already stages beside the destination and handles
		// sudo for protected directories such as /usr/local/bin.
		script, err := clai.ReleaseInstallers.ReadFile("install-release.sh")
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		digest := sha256.New()
		if _, err := io.Copy(digest, file); err != nil {
			return err
		}
		if err := verifyTarget(path, target); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "/bin/sh", "-s", "--", "--version", tag, "--bin-dir", dir)
		cmd.Stdin = bytes.NewReader(script)
		cmd.Env = append(updateEnvironment(), "CLAI_BIN_NAME="+filepath.Base(path), fmt.Sprintf("CLAI_UPDATE_SHA256=%x", digest.Sum(nil)))
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("release installer failed: %w", err)
		}
		return nil
	}

	// Windows needs a verified candidate before we replace
	// the running executable. Stage on the same filesystem as the target.
	stage, err := os.MkdirTemp(dir, ".clai-update-*")
	if err != nil {
		return fmt.Errorf("cannot stage update next to %q; check directory permissions: %w", path, err)
	}
	defer os.Remove(stage)
	candidate := filepath.Join(stage, "clai.exe")
	defer os.Remove(candidate)
	windowsInstaller, err := clai.ReleaseInstallers.ReadFile("install-release.ps1")
	if err != nil {
		return err
	}
	script := filepath.Join(stage, "install-release.ps1")
	defer os.Remove(script)
	if err := os.WriteFile(script, windowsInstaller, 0600); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", script, "-Version", tag, "-BinDir", stage)
	cmd.Env = updateEnvironment()
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("PowerShell release installer failed: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := verifyTarget(path, target); err != nil {
		return err
	}
	return replaceExecutable(path, candidate, stderr)
}

func verifyTarget(path string, target os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(current, target) || current.Size() != target.Size() || !current.ModTime().Equal(target.ModTime()) {
		return fmt.Errorf("installation changed while updating; check %q before retrying", path)
	}
	return nil
}

func replaceExecutable(path, candidate string, stderr io.Writer) error {
	if runtime.GOOS != "windows" {
		return os.Rename(candidate, path)
	}
	// A running Windows image can be renamed even when it cannot be
	// overwritten. The private stage doubles as a rollback directory.
	backup := filepath.Join(filepath.Dir(candidate), "previous.exe")
	if err := os.Rename(path, backup); err != nil {
		return fmt.Errorf("cannot move the running executable; close other sessions and retry: %w", err)
	}
	if err := os.Rename(candidate, path); err != nil {
		if restore := os.Rename(backup, path); restore != nil {
			return fmt.Errorf("install failed (%w); restore %q to %q: %v", err, backup, path, restore)
		}
		return err
	}
	if err := os.Remove(backup); err != nil {
		// Windows may keep the old image locked until this process exits.
		// Another session may also be using it, so retry for a bounded period.
		// Delete only that one file and its now-empty private directory.
		cleanup := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
			Wait-Process -Id $env:UpdaterPID -Timeout 30 -ErrorAction SilentlyContinue
			$deadline = [DateTime]::UtcNow.AddHours(1)
			do {
				try {
					[IO.File]::Delete($env:UpdaterBackup)
					[IO.Directory]::Delete([IO.Path]::GetDirectoryName($env:UpdaterBackup))
					exit 0
				} catch {
					if ([DateTime]::UtcNow -ge $deadline) { exit 1 }
					Start-Sleep -Milliseconds 250
				}
			} while ($true)`)
		cleanup.Env = append(updateEnvironment(), "UpdaterPID="+strconv.Itoa(os.Getpid()), "UpdaterBackup="+backup)
		if err := cleanup.Start(); err != nil {
			fmt.Fprintf(stderr, "After this command exits you can remove %q.\n", backup)
		} else {
			_ = cleanup.Process.Release()
		}
	}
	return nil
}
