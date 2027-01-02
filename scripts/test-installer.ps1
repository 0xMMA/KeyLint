# Runs the real installer on a real Windows, with nobody there to click.
#
# CI only (build-linux.yml, job test-installer): it installs to Program Files,
# ends a running KeyLint and uninstalls again. Don't run it on a machine where
# KeyLint is in use.
param(
    [Parameter(Mandatory)] [string] $Setup,
    # Where pictures of the screen go: the progress window, and whatever an
    # installer that does not finish is waiting for.
    [string] $Screenshots = '.'
)
$ErrorActionPreference = 'Stop'

$Setup = (Resolve-Path $Setup).Path
New-Item -ItemType Directory -Force $Screenshots | Out-Null
$defaultDir = Join-Path $env:ProgramFiles 'KeyLint\KeyLint'
$customDir = 'C:\Tools\KeyLint'

function Save-Screen([string] $Name) {
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    $area = [System.Windows.Forms.SystemInformation]::VirtualScreen
    $picture = New-Object System.Drawing.Bitmap $area.Width, $area.Height
    [System.Drawing.Graphics]::FromImage($picture).CopyFromScreen($area.Location, [System.Drawing.Point]::Empty, $area.Size)
    $picture.Save((Join-Path (Resolve-Path $Screenshots) "$Name.png"))
}

# Starts the installer as the app does, by its path alone, and only waits.
#
# $Quits is a KeyLint that updates itself: it goes on running while the installer
# starts and quits about two seconds later (SetQuitFunc in main.go).
function Invoke-Setup([string] $Step, [string] $Arguments, [Diagnostics.Process] $Quits) {
    Write-Host "--- $Step"
    $clock = [Diagnostics.Stopwatch]::StartNew()
    $start = @{ FilePath = $Setup; PassThru = $true }
    if ($Arguments) { $start.ArgumentList = $Arguments }
    $setupProcess = Start-Process @start
    $null = $setupProcess.Handle # without it ExitCode stays empty
    if (-not $setupProcess.WaitForExit(1500)) { Save-Screen "$Step-running" }
    if ($Quits) {
        Start-Sleep -Seconds 1
        if ($Quits.HasExited) { throw "${Step}: the installer ended KeyLint before it could quit by itself" }
        Stop-Process -Id $Quits.Id -Force
    }
    # Long enough for the WebView2 bootstrapper, which a bare machine needs.
    if (-not $setupProcess.WaitForExit(120000)) {
        Save-Screen "$Step-stuck"
        $setupProcess.Kill()
        throw "${Step}: the installer is still open after two minutes. It waits for a click."
    }
    if ($setupProcess.ExitCode -ne 0) { throw "${Step}: the installer ended with $($setupProcess.ExitCode)" }
    Write-Host "    done after $([math]::Round($clock.Elapsed.TotalSeconds, 1)) s"
}

# KeyLint has to come up by itself, from the folder it was installed to, and stay:
# one that finds another KeyLint running hands over to it and exits.
function Wait-KeyLint([string] $Step, [string] $Dir) {
    $exe = Join-Path $Dir 'KeyLint.exe'
    foreach ($try in 1..60) {
        $running = @(Get-Process KeyLint -ErrorAction SilentlyContinue | Where-Object Path -eq $exe)
        if ($running) {
            Start-Sleep -Seconds 5
            if ($running[0].HasExited) { throw "${Step}: KeyLint started and was gone again after five seconds" }
            return $running[0]
        }
        Start-Sleep -Milliseconds 500
    }
    Save-Screen "$Step-not-started"
    throw "${Step}: KeyLint did not start from $Dir"
}

# Starts a KeyLint that an update will find running.
function Start-KeyLint([string] $File) {
    $process = Start-Process $File -PassThru
    Start-Sleep -Seconds 5
    if ($process.HasExited) { throw "$File ended before the update began, so the update would prove nothing" }
    return $process
}

# Ends every KeyLint, a portable one included, and waits until Windows lets go of
# the installed file. It keeps it busy for a moment after the process has ended.
function Stop-KeyLint([string] $Dir) {
    Get-Process KeyLint* -ErrorAction SilentlyContinue | Stop-Process -Force -PassThru | Wait-Process -Timeout 20
    $exe = Join-Path $Dir 'KeyLint.exe'
    foreach ($try in 1..40) {
        try { [IO.File]::Open($exe, 'Open', 'ReadWrite', 'None').Close(); return } catch { Start-Sleep -Milliseconds 500 }
    }
    throw "$exe is still in use 20 s after KeyLint was ended"
}

function Uninstall-KeyLint([string] $Dir) {
    Stop-KeyLint $Dir
    # _?= keeps the uninstaller from moving to the temp folder and returning early.
    $uninstall = Start-Process (Join-Path $Dir 'uninstall.exe') "/S _?=$Dir" -PassThru -Wait
    if ($uninstall.ExitCode -ne 0) { throw "the uninstaller ended with $($uninstall.ExitCode)" }
    if (Test-Path (Join-Path $Dir 'KeyLint.exe')) { throw "KeyLint is still in $Dir after uninstalling" }
}

# 1. A first install.
Invoke-Setup 'first-install'
$null = Wait-KeyLint 'first-install' $defaultDir

# 2. An update from inside the app. The installed exe gets a byte more first, to
#    tell afterwards whether it was really replaced.
$exe = Join-Path $defaultDir 'KeyLint.exe'
$shipped = (Get-FileHash $exe).Hash
function Assert-Updated([string] $Step, [Diagnostics.Process] $Old) {
    $null = Wait-KeyLint $Step $defaultDir
    if (-not $Old.HasExited) { throw "${Step}: the old KeyLint is still running" }
    if ((Get-FileHash $exe).Hash -ne $shipped) { throw "${Step}: the old KeyLint.exe is still there" }
}
Stop-KeyLint $defaultDir
[IO.File]::AppendAllText($exe, 'x')
$old = Start-KeyLint $exe
Invoke-Setup 'update' -Quits $old
Assert-Updated 'update' $old

# 3. The file opened by hand while KeyLint sits in the tray. Nothing quits it.
Stop-KeyLint $defaultDir
[IO.File]::AppendAllText($exe, 'x')
$old = Start-KeyLint $exe
Invoke-Setup 'update-by-hand'
Assert-Updated 'update-by-hand' $old

# 4. The same two with the portable KeyLint, which is another file with another name.
$portable = 'C:\Portable\KeyLint-portable.exe'
New-Item -ItemType Directory -Force (Split-Path $portable) | Out-Null
Copy-Item $exe $portable
Stop-KeyLint $defaultDir
$old = Start-KeyLint $portable
Invoke-Setup 'portable' -Quits $old
Assert-Updated 'portable' $old
Stop-KeyLint $defaultDir
$old = Start-KeyLint $portable
Invoke-Setup 'portable-by-hand'
Assert-Updated 'portable-by-hand' $old

# 5. An update goes to the folder KeyLint is in, not to the usual one.
Uninstall-KeyLint $defaultDir
Invoke-Setup 'custom-folder' "/D=$customDir"
$null = Wait-KeyLint 'custom-folder' $customDir
Invoke-Setup 'custom-folder-update'
$null = Wait-KeyLint 'custom-folder-update' $customDir
if (Test-Path $exe) { throw "custom-folder-update: a second KeyLint was installed to $defaultDir" }

# 6. /S is for scripts: nothing opens, KeyLint included.
Uninstall-KeyLint $customDir
Invoke-Setup 'silent' '/S'
Start-Sleep -Seconds 5
if (-not (Test-Path $exe)) { throw 'silent: KeyLint was not installed' }
if (Get-Process KeyLint -ErrorAction SilentlyContinue) { throw 'silent: KeyLint was started' }
Uninstall-KeyLint $defaultDir

Write-Host 'The installer needs nobody.'
