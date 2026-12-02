[CmdletBinding()]
param(
    [string]$ExePath = "",
    [int]$ProcessId = 0,
    [string]$Title = "Agent Todo",
    [Parameter(Mandatory = $true)]
    [string]$OutPath,
    [string]$DbPath = "",
    [string]$ProjectPath = "",
    [int]$WaitMs = 2500,
    [int]$TimeoutSec = 20,
    [switch]$KillAfter
)

$ErrorActionPreference = "Stop"

Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName System.Windows.Forms

if (-not ("Win32Capture" -as [type])) {
    Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;

public static class Win32Capture {
    [StructLayout(LayoutKind.Sequential)]
    public struct RECT {
        public int Left;
        public int Top;
        public int Right;
        public int Bottom;
    }

    public const int DWMWA_EXTENDED_FRAME_BOUNDS = 9;
    public const uint PW_RENDERFULLCONTENT = 0x00000002;
    public const int SW_RESTORE = 9;

    public delegate bool EnumWindowsProc(IntPtr hWnd, IntPtr lParam);

    [DllImport("user32.dll")]
    public static extern bool EnumWindows(EnumWindowsProc lpEnumFunc, IntPtr lParam);

    [DllImport("user32.dll")]
    public static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint pid);

    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    public static extern int GetClassName(IntPtr hWnd, System.Text.StringBuilder sb, int max);

    [DllImport("user32.dll")]
    public static extern bool SetProcessDpiAwarenessContext(IntPtr value);

    [DllImport("user32.dll")]
    public static extern bool IsWindowVisible(IntPtr hWnd);

    [DllImport("user32.dll")]
    public static extern bool IsIconic(IntPtr hWnd);

    [DllImport("user32.dll")]
    public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);

    [DllImport("user32.dll")]
    public static extern bool SetForegroundWindow(IntPtr hWnd);

    [DllImport("user32.dll")]
    public static extern bool GetWindowRect(IntPtr hWnd, out RECT lpRect);

    [DllImport("user32.dll")]
    public static extern bool PrintWindow(IntPtr hwnd, IntPtr hdcBlt, uint nFlags);

    [DllImport("dwmapi.dll")]
    public static extern int DwmGetWindowAttribute(IntPtr hwnd, int dwAttribute, out RECT pvAttribute, int cbAttribute);
}
"@
}

# Enable Per-Monitor v2 DPI awareness before capturing coordinates.
try {
    [void][Win32Capture]::SetProcessDpiAwarenessContext([IntPtr](-4))
} catch {
    try { [void][Win32Capture]::SetProcessDpiAwarenessContext([IntPtr](-3)) } catch {}
}

function Test-BitmapVariance {
    param([System.Drawing.Bitmap]$Bitmap)
    if ($null -eq $Bitmap -or $Bitmap.Width -lt 20 -or $Bitmap.Height -lt 20) {
        return $false
    }
    $stepX = [Math]::Max(1, [int]($Bitmap.Width / 24))
    $stepY = [Math]::Max(1, [int]($Bitmap.Height / 24))
    $distinct = New-Object 'System.Collections.Generic.HashSet[int]'
    for ($x = 0; $x -lt $Bitmap.Width; $x += $stepX) {
        for ($y = 0; $y -lt $Bitmap.Height; $y += $stepY) {
            $c = $Bitmap.GetPixel($x, $y)
            [void]$distinct.Add($c.ToArgb())
            if ($distinct.Count -ge 12) {
                return $true
            }
        }
    }
    return ($distinct.Count -ge 4)
}

$launchedProc = $null
try {
    $targetProc = $null
    if (-not [string]::IsNullOrWhiteSpace($ExePath)) {
        if (-not (Test-Path $ExePath)) {
            throw "Executable not found: $ExePath"
        }
        $argList = @()
        if (-not [string]::IsNullOrWhiteSpace($DbPath)) {
            $argList += @("--db", $DbPath)
        }
        if (-not [string]::IsNullOrWhiteSpace($ProjectPath)) {
            $argList += @("--project", $ProjectPath)
        }
        $launchedProc = Start-Process -FilePath $ExePath -ArgumentList $argList -PassThru
        $targetProc = $launchedProc
    } elseif ($ProcessId -gt 0) {
        $targetProc = Get-Process -Id $ProcessId -ErrorAction Stop
    } else {
        $targetProc = Get-Process | Where-Object {
            $_.MainWindowHandle -ne [IntPtr]::Zero -and $_.MainWindowTitle -like "*$Title*"
        } | Select-Object -First 1
        if ($null -eq $targetProc) {
            throw "No window found matching title '$Title'. Provide -ExePath or -ProcessId."
        }
    }

    $deadline = (Get-Date).AddSeconds($TimeoutSec)
    $hwnd = [IntPtr]::Zero
    while ((Get-Date) -lt $deadline) {
        if ($targetProc.HasExited) {
            throw "Target process exited prematurely with code $($targetProc.ExitCode)."
        }
        $targetProc.Refresh()
        $candidateHwnd = [IntPtr]::Zero
        $tPid = [uint32]$targetProc.Id
        [void][Win32Capture]::EnumWindows({
            param($h, $l)
            [uint32]$wpid = 0
            [void][Win32Capture]::GetWindowThreadProcessId($h, [ref]$wpid)
            if ($wpid -eq $tPid -and [Win32Capture]::IsWindowVisible($h)) {
                $cls = New-Object System.Text.StringBuilder 128
                [void][Win32Capture]::GetClassName($h, $cls, 128)
                if ($cls.ToString() -eq 'wailsWindow') {
                    $script:candidateHwnd = $h
                    return $false
                }
            }
            return $true
        }, [IntPtr]::Zero)
        if ($candidateHwnd -eq [IntPtr]::Zero) {
            $candidateHwnd = $targetProc.MainWindowHandle
        }
        if ($candidateHwnd -ne [IntPtr]::Zero -and [Win32Capture]::IsWindowVisible($candidateHwnd)) {
            $probeRect = New-Object Win32Capture+RECT
            $probeHr = [Win32Capture]::DwmGetWindowAttribute(
                $candidateHwnd,
                [Win32Capture]::DWMWA_EXTENDED_FRAME_BOUNDS,
                [ref]$probeRect,
                [System.Runtime.InteropServices.Marshal]::SizeOf($probeRect)
            )
            if ($probeHr -ne 0) {
                [void][Win32Capture]::GetWindowRect($candidateHwnd, [ref]$probeRect)
            }
            $probeW = $probeRect.Right - $probeRect.Left
            $probeH = $probeRect.Bottom - $probeRect.Top
            if ($probeW -ge 200 -and $probeH -ge 200) {
                $hwnd = $candidateHwnd
                break
            }
        }
        Start-Sleep -Milliseconds 150
    }

    if ($hwnd -eq [IntPtr]::Zero) {
        throw "Timed out waiting for visible main window handle for PID $($targetProc.Id)."
    }

    if ([Win32Capture]::IsIconic($hwnd)) {
        [void][Win32Capture]::ShowWindow($hwnd, [Win32Capture]::SW_RESTORE)
    }
    [void][Win32Capture]::SetForegroundWindow($hwnd)
    Start-Sleep -Milliseconds $WaitMs

    $rect = New-Object Win32Capture+RECT
    $hr = [Win32Capture]::DwmGetWindowAttribute(
        $hwnd,
        [Win32Capture]::DWMWA_EXTENDED_FRAME_BOUNDS,
        [ref]$rect,
        [System.Runtime.InteropServices.Marshal]::SizeOf($rect)
    )
    if ($hr -ne 0) {
        [void][Win32Capture]::GetWindowRect($hwnd, [ref]$rect)
    }

    $width = $rect.Right - $rect.Left
    $height = $rect.Bottom - $rect.Top
    if ($width -le 0 -or $height -le 0) {
        throw "Invalid window dimensions: ${width}x${height}"
    }

    $outDir = Split-Path -Parent ([System.IO.Path]::GetFullPath($OutPath))
    if ($outDir) {
        New-Item -ItemType Directory -Force -Path $outDir | Out-Null
    }

    $bmp = $null
    $hasContent = $false
    try {
        for ($attempt = 1; $attempt -le 6; $attempt++) {
            $candidate = New-Object System.Drawing.Bitmap($width, $height, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
            $g = [System.Drawing.Graphics]::FromImage($candidate)
            $captured = $false
            try {
                $hdc = $g.GetHdc()
                try {
                    $captured = [Win32Capture]::PrintWindow($hwnd, $hdc, [Win32Capture]::PW_RENDERFULLCONTENT)
                } finally {
                    $g.ReleaseHdc($hdc)
                }
            } finally {
                $g.Dispose()
            }

            if ($captured -and (Test-BitmapVariance -Bitmap $candidate)) {
                $bmp = $candidate
                $hasContent = $true
                break
            }
            $candidate.Dispose()
            Start-Sleep -Milliseconds 600
        }

        if (-not $hasContent) {
            $fallback = New-Object System.Drawing.Bitmap($width, $height, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
            $g = [System.Drawing.Graphics]::FromImage($fallback)
            try {
                $g.CopyFromScreen($rect.Left, $rect.Top, 0, 0, (New-Object System.Drawing.Size($width, $height)))
            } catch {
                $g.Dispose()
                $fallback.Dispose()
                throw "PrintWindow captured blank content after retries and CopyFromScreen fallback failed: $($_.Exception.Message)"
            }
            $g.Dispose()
            if (Test-BitmapVariance -Bitmap $fallback) {
                $bmp = $fallback
                $hasContent = $true
            } else {
                $fallback.Dispose()
            }
        }

        if (-not $hasContent -or $null -eq $bmp -or -not (Test-BitmapVariance -Bitmap $bmp)) {
            throw "Captured window image is blank/uniform (${width}x${height})."
        }

        $bmp.Save($OutPath, [System.Drawing.Imaging.ImageFormat]::Png)
        Write-Host ("Captured real window ({0}x{1}) -> {2}" -f $width, $height, $OutPath)
    } finally {
        if ($null -ne $bmp) {
            $bmp.Dispose()
        }
    }
} finally {
    if ($KillAfter -and $null -ne $launchedProc -and -not $launchedProc.HasExited) {
        Stop-Process -Id $launchedProc.Id -Force -ErrorAction SilentlyContinue
        $launchedProc.WaitForExit(3000) | Out-Null
    }
}
