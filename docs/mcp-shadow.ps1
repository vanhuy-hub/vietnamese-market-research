param(
    [string]$LegacyBase = 'http://localhost:8080',
    [string]$McpBase = 'http://localhost:8081',
    [ValidateRange(1,100)][int]$MaxCases = 8,
    [switch]$RunPair,
    [string]$Output = (Join-Path $env:TEMP 'market-chat-shadow.csv')
)
$ErrorActionPreference = 'Stop'
if (-not $RunPair) { throw 'Use -RunPair explicitly; this creates test chat history and consumes provider quota on both instances.' }
foreach ($target in @($LegacyBase,$McpBase)) {
    $uri=[Uri]$target
    if (-not $uri.IsLoopback -or $uri.Scheme -notin @('http','https') -or $uri.UserInfo) {
        throw 'This harness only accepts two local HTTP services.'
    }
}
if ($LegacyBase.TrimEnd('/') -eq $McpBase.TrimEnd('/')) { throw 'Configure two separate instances for a valid comparison.' }
if (-not $env:LEGACY_CHAT_TEST_TOKEN -or -not $env:MCP_CHAT_TEST_TOKEN) {
    throw 'Set LEGACY_CHAT_TEST_TOKEN and MCP_CHAT_TEST_TOKEN for disposable test accounts; never pass tokens on the command line.'
}
$fixture=Join-Path $PSScriptRoot '..\backend\internal\mcpbridge\testdata\investment_questions.tsv'
$cases=Get-Content -Encoding UTF8 -LiteralPath $fixture | Where-Object { $_ -and [int]($_.Split("`t",2)[0]) -notin @(91,99) } | Select-Object -First $MaxCases
$targets=@(
    @{name='legacy'; base=$LegacyBase.TrimEnd('/'); token=$env:LEGACY_CHAT_TEST_TOKEN},
    @{name='mcp'; base=$McpBase.TrimEnd('/'); token=$env:MCP_CHAT_TEST_TOKEN}
)
$follow=@{}
$results=foreach($case in $cases) {
    $idText,$question=$case.Split("`t",2)
    $caseID=[int]$idText
    foreach($target in $targets) {
        $name=$target.name
        $endpoint=$target.base+'/api/v1/chat/conversations'
        $headers=@{Authorization='Bearer '+$target.token}
        $watch=[Diagnostics.Stopwatch]::StartNew()
        try {
            $conversation=if($caseID -gt 51 -and $caseID -le 60){ $follow[$name] }else{ $null }
            if(-not $conversation){
                $new=Invoke-RestMethod $endpoint -Method Post -Headers $headers -TimeoutSec 15 -ContentType 'application/json' -Body '{}'
                $conversation=$new.data.id
                if($caseID -ge 51 -and $caseID -le 60) { $follow[$name]=$conversation }
            }
            $body=@{content=$question;client_message_id=[guid]::NewGuid().ToString()} | ConvertTo-Json -Compress
            $result=Invoke-RestMethod "$endpoint/$conversation/messages" -Method Post -Headers $headers -TimeoutSec 68 -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes($body))
            $out=$result.data
            [pscustomobject]@{Case=$caseID;Engine=$name;HTTP=200;Status=$out.status;Intent=$out.intent;Claims=@($out.claims | Where-Object {$_}).Count;Evidence=@($out.evidence | Where-Object {$_}).Count;RunID=$out.mcp_run_id;TimeMS=$watch.ElapsedMilliseconds}
        } catch {
            $status=if($_.Exception.Response){[int]$_.Exception.Response.StatusCode}else{0}
            [pscustomobject]@{Case=$caseID;Engine=$name;HTTP=$status;Status='transport_error';Intent='';Claims=0;Evidence=0;RunID='';TimeMS=$watch.ElapsedMilliseconds}
        }
        Start-Sleep -Milliseconds 500
    }
}
$results | Export-Csv -Encoding UTF8 -NoTypeInformation -LiteralPath $Output
$results | Group-Object Engine,Status | Select-Object Name,Count
Write-Output "Metrics: $Output (check answer quality separately; HTTP 200 is not a pass)."
