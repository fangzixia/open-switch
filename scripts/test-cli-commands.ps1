# Validates cli.md commands against a running or partial environment.
$ErrorActionPreference = "Continue"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $Root
$Bin = Join-Path $Root "bin\openswitch.exe"
$Cfg = "configs\config.yaml"
$results = @()

function Test-Cmd {
    param([string]$Name, [string[]]$Args, [bool]$ExpectFail = $false)
    $out = & $Bin @($Args + "--config", $Cfg) 2>&1 | Out-String
    $code = $LASTEXITCODE
    $ok = if ($ExpectFail) { $code -ne 0 } else { $code -eq 0 }
    $script:results += [pscustomobject]@{
        Test = $Name
        Pass = $ok
        Exit = $code
        Detail = ($out.Trim() -replace "`r`n", " " | ForEach-Object { $_.Substring(0, [Math]::Min(120, $_.Length)) })
    }
    if (-not $ok) { Write-Host "FAIL $Name exit=$code" -ForegroundColor Red; Write-Host $out }
    else { Write-Host "PASS $Name" -ForegroundColor Green }
}

if (-not (Test-Path $Bin)) {
    go build -o $Bin ./cmd/openswitch
}

Write-Host "=== Help / version (no DB) ===" -ForegroundColor Cyan
Test-Cmd "help" @("--help")
Test-Cmd "version" @("version")

Write-Host "`n=== check / config keys (no DB for keys only) ===" -ForegroundColor Cyan
Test-Cmd "config keys" @("config", "keys")

Write-Host "`n=== DB-backed commands ===" -ForegroundColor Cyan
Test-Cmd "check config" @("check", "config")

Test-Cmd "config list" @("config", "list")
Test-Cmd "config set test.cli" @("config", "set", "test.cli", "ok")
Test-Cmd "config get test.cli" @("config", "get", "test.cli")
Test-Cmd "config unset test.cli" @("config", "unset", "test.cli")

$agentCode = "cli_test_ag"
Test-Cmd "agent create" @("agent", "create", $agentCode, "--name", "CLI Test")
Test-Cmd "agent list" @("agent", "list")
Test-Cmd "agent update" @("agent", "update", $agentCode, "--name", "CLI Test2")
Test-Cmd "agent disable" @("agent", "disable", $agentCode)
Test-Cmd "agent enable" @("agent", "enable", $agentCode)

$extUser = "cli_test_ext"
Test-Cmd "extension add" @("extension", "add", $extUser, "--password", "p1", "--agent", $agentCode, "--display", "T")
Test-Cmd "extension list" @("extension", "list")
Test-Cmd "extension set-display" @("extension", "set-display", $extUser, "--display", "T2")
Test-Cmd "extension set-password" @("extension", "set-password", $extUser, "--password", "p2")
Test-Cmd "extension disable" @("extension", "disable", $extUser)
Test-Cmd "extension enable" @("extension", "enable", $extUser)
Test-Cmd "agent bind" @("agent", "bind", $agentCode, $extUser)
Test-Cmd "agent unbind" @("agent", "unbind", $extUser)

Test-Cmd "dialplan rule list" @("dialplan", "rule", "list")
$addOut = & $Bin dialplan rule add --priority 199 --to-prefix "cli_test:" --action hangup --cause TEST --config $Cfg 2>&1 | Out-String
if ($addOut -match "id=(\d+)") {
    $ruleId = $Matches[1]
    Test-Cmd "dialplan rule disable" @("dialplan", "rule", "disable", "--id", $ruleId)
    Test-Cmd "dialplan rule enable" @("dialplan", "rule", "enable", "--id", $ruleId)
    Test-Cmd "dialplan rule update" @("dialplan", "rule", "update", "--id", $ruleId, "--priority", "198")
    Test-Cmd "dialplan rule rm" @("dialplan", "rule", "rm", "--id", $ruleId)
} else {
    $results += [pscustomobject]@{ Test = "dialplan rule add"; Pass = $false; Exit = 1; Detail = $addOut }
    Write-Host "FAIL dialplan rule add" -ForegroundColor Red
}

$flowName = "cli_test_flow"
Test-Cmd "ivr flow create" @("ivr", "flow", "create", $flowName)
Test-Cmd "ivr flow list" @("ivr", "flow", "list")
$nodeOut = & $Bin ivr node add --flow $flowName --type menu --prompt t.wav --config $Cfg 2>&1 | Out-String
if ($nodeOut -match "id=(\d+)") {
    $nodeId = $Matches[1]
    Test-Cmd "ivr flow set-entry" @("ivr", "flow", "set-entry", $nodeId, "--flow", $flowName)
    Test-Cmd "ivr flow show" @("ivr", "flow", "show", $flowName)
    Test-Cmd "ivr flow disable" @("ivr", "flow", "disable", $flowName)
    Test-Cmd "ivr flow enable" @("ivr", "flow", "enable", $flowName)
}
Test-Cmd "ivr flow delete" @("ivr", "flow", "delete", $flowName)

Test-Cmd "extension rm" @("extension", "rm", $extUser)
Test-Cmd "agent delete" @("agent", "delete", $agentCode)

Write-Host "`n=== HTTP (needs server on :8080) ===" -ForegroundColor Cyan
try {
    $null = Invoke-WebRequest "http://127.0.0.1:8080/healthz" -UseBasicParsing -TimeoutSec 2
    $serverUp = $true
} catch { $serverUp = $false }

if ($serverUp) {
    Test-Cmd "check runtime" @("check", "runtime")
    Test-Cmd "admin ready" @("admin", "ready")
    Test-Cmd "status sessions" @("status", "sessions")
    Test-Cmd "admin reload" @("admin", "reload")
    Test-Cmd "cdr list" @("cdr", "list", "--limit", "3")
    # drain may 501 if cluster disabled - document as expected
    & $Bin admin drain --enable true --config $Cfg 2>&1 | Out-Null
    $drainCode = $LASTEXITCODE
    $drainOk = ($drainCode -eq 0)
    $results += [pscustomobject]@{
        Test = "admin drain"
        Pass = $drainOk
        Exit = $drainCode
        Detail = if ($drainOk) { "ok" } else { "cluster disabled => 501 expected" }
    }
    Write-Host $(if ($drainOk) { "PASS" } else { "SKIP/WARN" }) "admin drain exit=$drainCode"
} else {
    foreach ($n in @("check runtime", "admin ready", "status sessions", "admin reload", "cdr list")) {
        $results += [pscustomobject]@{ Test = $n; Pass = $false; Exit = -1; Detail = "server not on :8080" }
        Write-Host "SKIP $n (no server)" -ForegroundColor Yellow
    }
}

Write-Host "`n=== Summary ===" -ForegroundColor Cyan
$passed = ($results | Where-Object Pass).Count
$failed = ($results | Where-Object { -not $Pass }).Count
$results | Format-Table -AutoSize
Write-Host "Passed: $passed  Failed/Skipped: $failed  Total: $($results.Count)"
if ($failed -gt 0) { exit 1 }
