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
function Invoke-Setup([string] $Step, [string] $Arguments) {
    Write-Host "--- $Step"
    $start = @{ FilePath = $Setup; PassThru = $true }
    if ($Arguments) { $start.ArgumentList = $Arguments }
    $setupProcess = Start-Process @start
    $null = $setupProcess.Handle # without it ExitCode stays empty
    if (-not $setupProcess.WaitForExit(1500)) { Save-Screen "$Step-running" }
    # Long enough for the WebView2 bootstrapper, which a bare machine needs.
    if (-not $setupProcess.WaitForExit(120000)) {
        Save-Screen "$Step-stuck"
        $setupProcess.Kill()
        throw "${Step}: the installer is still open after two minutes. It waits for a click."
    }
    if ($setupProcess.ExitCode -ne 0) { throw "${Step}: the installer ended with $($setupProcess.ExitCode)" }
}

# KeyLint has to come up by itself, from the folder it was installed to.
function Wait-KeyLint([string] $Step, [string] $Dir) {
    $exe = Join-Path $Dir 'KeyLint.exe'
    foreach ($try in 1..60) {
        $running = @(Get-Process KeyLint -ErrorAction SilentlyContinue | Where-Object Path -eq $exe)
        if ($running) { return $running[0] }
        Start-Sleep -Milliseconds 500
    }
    Save-Screen "$Step-not-started"
    throw "${Step}: KeyLint did not start from $Dir"
}

function Stop-KeyLint {
    Get-Process KeyLint -ErrorAction SilentlyContinue | Stop-Process -Force -PassThru | Wait-Process -Timeout 20
}

# Makes the installed exe differ from the one in the installer. Windows keeps the
# file busy for a moment after KeyLint has ended, hence the tries.
function Add-Byte([string] $File) {
    foreach ($try in 1..40) {
        try { [IO.File]::AppendAllText($File, 'x'); return } catch { Start-Sleep -Milliseconds 500 }
    }
    throw "$File is still in use 20 s after KeyLint was ended"
}

function Uninstall-KeyLint([string] $Dir) {
    Stop-KeyLint
    # _?= keeps the uninstaller from moving to the temp folder and returning early.
    $uninstall = Start-Process (Join-Path $Dir 'uninstall.exe') "/S _?=$Dir" -PassThru -Wait
    if ($uninstall.ExitCode -ne 0) { throw "the uninstaller ended with $($uninstall.ExitCode)" }
    if (Test-Path (Join-Path $Dir 'KeyLint.exe')) { throw "KeyLint is still in $Dir after uninstalling" }
}

# 1. A first install.
Invoke-Setup 'first-install'
$null = Wait-KeyLint 'first-install' $defaultDir

# 2. An update while KeyLint runs. The installed exe gets a byte more first, to
#    tell afterwards whether it was really replaced.
$exe = Join-Path $defaultDir 'KeyLint.exe'
$shipped = (Get-FileHash $exe).Hash
Stop-KeyLint
Add-Byte $exe
$old = Start-Process $exe -PassThru
Start-Sleep -Seconds 5
if ($old.HasExited) { throw 'update: KeyLint ended before the update began, so this would prove nothing' }
Invoke-Setup 'update'
$new = Wait-KeyLint 'update' $defaultDir
if ($new.Id -eq $old.Id) { throw 'update: the old KeyLint is still running' }
if ((Get-FileHash $exe).Hash -ne $shipped) { throw 'update: the old KeyLint.exe is still there' }

# 3. An update goes to the folder KeyLint is in, not to the usual one.
Uninstall-KeyLint $defaultDir
Invoke-Setup 'custom-folder' "/D=$customDir"
$null = Wait-KeyLint 'custom-folder' $customDir
Invoke-Setup 'custom-folder-update'
$null = Wait-KeyLint 'custom-folder-update' $customDir
if (Test-Path $exe) { throw "custom-folder-update: a second KeyLint was installed to $defaultDir" }

# 4. /S is for scripts: nothing opens, KeyLint included.
Uninstall-KeyLint $customDir
Invoke-Setup 'silent' '/S'
Start-Sleep -Seconds 5
if (-not (Test-Path $exe)) { throw 'silent: KeyLint was not installed' }
if (Get-Process KeyLint -ErrorAction SilentlyContinue) { throw 'silent: KeyLint was started' }
Uninstall-KeyLint $defaultDir

Write-Host 'The installer needs nobody.'
