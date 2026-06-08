# Configure open-switch for real SIP/WebRTC E2E via openswitch CLI.
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $Root
$Os = Join-Path $Root "bin\openswitch.exe"
$Cfg = "--config", "configs\config.yaml"

function Invoke-OS {
    param([string[]]$CmdArgs)
    & $Os @CmdArgs @Cfg
    if ($LASTEXITCODE -ne 0) {
        throw ("openswitch failed: " + ($CmdArgs -join " ") + " exit=" + $LASTEXITCODE)
    }
}

Write-Host "setup: check config"
Invoke-OS @("check", "config")

Write-Host "setup: system KV"
Invoke-OS @("config", "set", "sip.external_ip", "127.0.0.1")
Invoke-OS @("config", "set", "ivr.prompt_dir", "data/prompts")

Write-Host "setup: agent sales"
$agents = (& $Os agent list @Cfg 2>&1) -join "`n"
if ($agents -notmatch "sales") {
    Invoke-OS @("agent", "create", "sales", "--name", "demo")
}

Write-Host "setup: extensions"
$list = (& $Os extension list @Cfg 2>&1) -join "`n"
if ($list -notmatch "alice") {
    Invoke-OS @("extension", "add", "alice", "--password", "alice", "--agent", "sales", "--display", "alice")
} else {
    Invoke-OS @("extension", "set-password", "alice", "--password", "alice")
    Invoke-OS @("extension", "enable", "alice")
}
if ($list -notmatch "bob") {
    Invoke-OS @("extension", "add", "bob", "--password", "bob", "--agent", "sales", "--display", "bob")
} else {
    Invoke-OS @("extension", "set-password", "bob", "--password", "bob")
    Invoke-OS @("extension", "enable", "bob")
}

Write-Host "setup: dialplan"
$rules = (& $Os dialplan rule list @Cfg 2>&1) -join "`n"
if ($rules -notmatch "webrtc:") {
    Invoke-OS @("dialplan", "rule", "add", "--priority", "10", "--to-prefix", "webrtc:", "--action", "webrtc")
}
if ($rules -notmatch "action=bridge") {
    Invoke-OS @("dialplan", "rule", "add", "--priority", "100", "--action", "bridge")
}

Write-Host "setup: admin reload"
& $Os admin reload @Cfg
if ($LASTEXITCODE -ne 0) { Write-Warning "admin reload failed - start openswitch run first" }

Write-Host "setup: summary"
Invoke-OS @("extension", "list")
Invoke-OS @("dialplan", "rule", "list")
Invoke-OS @("config", "get", "sip.external_ip")
