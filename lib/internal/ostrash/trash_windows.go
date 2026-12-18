// SPDX-License-Identifier: Apache-2.0

package ostrash

import (
	"context"
	"fmt"
	"os/exec"
)

// move sends the folder to the Recycle Bin through the shell's own call (the one Explorer's Delete uses), reached from
// PowerShell. The path goes in an environment variable, not into the command, so that no name can be taken for code.
func move(path string) error {
	const script = `Add-Type -AssemblyName Microsoft.VisualBasic; ` +
		`$p = $env:FLOWI_TRASH_PATH; ` +
		`if (Test-Path -LiteralPath $p -PathType Container) { [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteDirectory($p, 'OnlyErrorDialogs', 'SendToRecycleBin') } ` +
		`else { [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile($p, 'OnlyErrorDialogs', 'SendToRecycleBin') }`
	cmd := exec.CommandContext(context.Background(), "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(cmd.Environ(), "FLOWI_TRASH_PATH="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %w: %s", ErrUnavailable, err, out)
	}
	return nil
}
