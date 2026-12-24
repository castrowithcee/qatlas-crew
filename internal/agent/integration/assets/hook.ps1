# installed by qcrew
# managed by qcrew; updating the integration overwrites this file.
# QCREW_INTEGRATION_ID=@AGENT@
# QCREW_INTEGRATION_VERSION=1
# Adapted from herdr (Apache-2.0).

if ([string]::IsNullOrWhiteSpace($env:QCREW_PANE_ID) -or [string]::IsNullOrWhiteSpace($env:QCREW_SESSION)) { exit 0 }
try {
    $bin = $env:QCREW_BIN_PATH
    if ([string]::IsNullOrWhiteSpace($bin) -or -not (Test-Path -LiteralPath $bin -PathType Leaf)) { $bin = "qcrew" }
    $start = New-Object System.Diagnostics.ProcessStartInfo
    $start.FileName = $bin
    $start.Arguments = "pane report-agent --hook @AGENT@"
    $start.UseShellExecute = $false
    $start.RedirectStandardInput = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $process = [System.Diagnostics.Process]::Start($start)
    # Raw bytes, so that the console code page cannot change the input.
    [Console]::OpenStandardInput().CopyTo($process.StandardInput.BaseStream)
    $process.StandardInput.Close()
    $null = $process.StandardOutput.ReadToEnd()
    $null = $process.StandardError.ReadToEnd()
    $process.WaitForExit()
} catch {
}
exit 0
