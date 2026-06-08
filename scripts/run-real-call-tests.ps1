# Real audio/video call E2E (no unit tests). Requires openswitch on :8080 / :5060.
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $Root

$Bin = Join-Path $Root "bin"
$Report = Join-Path $Root "docs\REAL_CALL_TEST_REPORT.md"
$results = @()
# Ephemeral UDP port avoids Windows bind conflicts on fixed 5090.
$SipListen = "127.0.0.1:0"

function Log($msg) { Write-Host "[realtest] $msg" }

function Wait-Health {
    for ($i = 0; $i -lt 30; $i++) {
        try {
            $r = Invoke-WebRequest "http://127.0.0.1:8080/healthz" -UseBasicParsing -TimeoutSec 2
            if ($r.StatusCode -eq 200) { return }
        } catch {}
        Start-Sleep -Seconds 1
    }
    throw "openswitch not reachable on :8080"
}

function Get-ActiveSessions {
    $j = Invoke-RestMethod "http://127.0.0.1:8080/api/v1/sessions" -TimeoutSec 5
    return [int]$j.active
}

function Add-Result($name, $ok, $detail) {
    $script:results += [pscustomobject]@{ Test = $name; Pass = $ok; Detail = $detail }
}

Wait-Health
Log "openswitch healthy"

function Stop-TestClients {
    Get-Process -Name "sipcall","webrtccall" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    foreach ($port in 5090, 5091, 5092) {
        $lines = netstat -ano | Select-String ":$port\s"
        foreach ($line in $lines) {
            if ($line -match "\s+(\d+)\s*$") {
                Stop-Process -Id $Matches[1] -Force -ErrorAction SilentlyContinue
            }
        }
    }
    Start-Sleep -Seconds 2
}
Stop-TestClients

# --- 1. SIP audio: alice -> bob (bridge) ---
$bobPeer = Start-Process -FilePath "$Bin\sipcall.exe" -ArgumentList @(
    "peer", "-user", "bob", "-pass", "bob", "-listen", $SipListen, "-proxy", "127.0.0.1:5060", "-duration", "25s", "-expect-media"
) -PassThru -WindowStyle Hidden -RedirectStandardError "$Root\data\bob-peer.err" -RedirectStandardOutput "$Root\data\bob-peer.out"
for ($i = 0; $i -lt 20; $i++) {
    if (Test-Path "$Root\data\peer.port") { break }
    Start-Sleep -Milliseconds 500
}
Start-Sleep -Seconds 1

& "$Bin\sipcall.exe" dial -from alice -pass alice -to bob -proxy 127.0.0.1:5060 -duration 5s -tone
if ($LASTEXITCODE -eq 0) {
    $bobLog = (Get-Content "$Root\data\bob-peer.err" -Raw -ErrorAction SilentlyContinue) + (Get-Content "$Root\data\bob-peer.out" -Raw -ErrorAction SilentlyContinue)
    $mediaOk = $bobLog -match "media_rx.*ok=true"
    Add-Result "SIP audio bridge (alice->bob)" ($mediaOk) "dial exit 0, bob media_rx ok=$mediaOk"
} else {
    Add-Result "SIP audio bridge (alice->bob)" $false "sipcall exit $LASTEXITCODE"
}

Stop-Process -Id $bobPeer.Id -Force -ErrorAction SilentlyContinue
Start-Sleep -Seconds 1

# --- 2. WebRTC wait + SIP inbound (audio/video) ---
$wrtcLog = "$Root\data\webrtc-wait.log"
Remove-Item $wrtcLog, "$Root\data\webrtc-wait.err" -ErrorAction SilentlyContinue
$wrtc = Start-Process -FilePath "$Bin\webrtccall.exe" -ArgumentList @(
    "-mode", "wait", "-user", "alice", "-video", "-hold", "18s"
) -PassThru -WindowStyle Hidden -RedirectStandardOutput $wrtcLog -RedirectStandardError "$Root\data\webrtc-wait.err"
for ($i = 0; $i -lt 40; $i++) {
    if ((Test-Path $wrtcLog) -and ((Get-Content $wrtcLog -Raw -ErrorAction SilentlyContinue) -match "call_id=")) { break }
    Start-Sleep -Milliseconds 500
}

& "$Bin\sipcall.exe" dial -from bob -pass bob -to "webrtc:alice" -proxy 127.0.0.1:5060 -duration 10s -tone
$sipOk = ($LASTEXITCODE -eq 0)
$wrtc | Wait-Process -Timeout 25 -ErrorAction SilentlyContinue
$wlog = Get-Content $wrtcLog -Raw -ErrorAction SilentlyContinue
$iceOk = $wlog -match "ICE connected"
$vidOk = $wlog -match "video=true"
$mediaOk = $wlog -match "audio_pkts=([1-9]\d*)"
Add-Result "WebRTC wait + SIP (webrtc:alice)" ($sipOk -and $iceOk -and $vidOk -and $mediaOk) "sip=$sipOk ice=$iceOk video=$vidOk audio_pkts=$mediaOk"

# --- 3. WebRTC outbound call -> bob ---
$bobPeer2Err = "$Root\data\bob-peer2.err"
Remove-Item $bobPeer2Err -ErrorAction SilentlyContinue
$bobPeer2 = Start-Process -FilePath "$Bin\sipcall.exe" -ArgumentList @(
    "peer", "-user", "bob", "-pass", "bob", "-listen", $SipListen, "-proxy", "127.0.0.1:5060", "-duration", "25s", "-tone", "-expect-media"
) -PassThru -WindowStyle Hidden -RedirectStandardError $bobPeer2Err
for ($i = 0; $i -lt 20; $i++) {
    if ((Test-Path $bobPeer2Err) -and ((Get-Content $bobPeer2Err -Raw -ErrorAction SilentlyContinue) -match "registered user=bob")) { break }
    Start-Sleep -Milliseconds 500
}
# Outbound WebRTC->SIP: audio path (server waits for video only when offer includes H.264)
$wout = & "$Bin\webrtccall.exe" -mode call -to bob -video -hold 12s 2>&1
$hangOk = ($wout -join "`n") -match "hangup OK"
$hasCall = ($wout -join "`n") -match "call_id="
$mediaOk2 = ($wout -join "`n") -match "audio_pkts=([1-9]\d*)"
$wrtcExit = ($LASTEXITCODE -eq 0)
Add-Result "WebRTC call -> SIP bob" ($wrtcExit -and $hangOk -and $hasCall -and $mediaOk2) ($wout -join " ")

Stop-Process -Id $bobPeer2.Id -Force -ErrorAction SilentlyContinue

# --- Report ---
$pass = ($results | Where-Object { $_.Pass }).Count
$fail = ($results | Where-Object { -not $_.Pass }).Count
$md = New-Object System.Collections.Generic.List[string]
$md.Add("# 真实通话联调报告")
$md.Add("")
$md.Add("时间: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')")
$md.Add("")
$md.Add("工具: sipcall (SIP/diago), webrtccall (WebRTC/pion), not unit tests.")
$md.Add("")
$md.Add("| 场景 | 结果 | 说明 |")
$md.Add("|------|------|------|")
foreach ($r in $results) {
    $st = if ($r.Pass) { "PASS" } else { "FAIL" }
    $md.Add("| $($r.Test) | $st | $($r.Detail) |")
}
$md.Add("")
$md.Add("汇总: $pass passed, $fail failed.")
$md.Add("")
$md.Add("复现: powershell -File scripts/run-real-call-tests.ps1 (openswitch must be running)")
$utf8 = New-Object System.Text.UTF8Encoding $false
[System.IO.File]::WriteAllText($Report, ($md -join "`n"), $utf8)

Log "Report: $Report"
$results | Format-Table -AutoSize
if ($fail -gt 0) { exit 1 }
