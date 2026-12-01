[CmdletBinding(DefaultParameterSetName = 'Prepare')]
param(
    [Parameter(ParameterSetName = 'Resume')][switch]$Resume,
    [Parameter(ParameterSetName = 'AgentOnly')][switch]$AgentOnly
)

$ErrorActionPreference = 'Stop'

function Invoke-PilotStep {
    param([string]$Command, [string[]]$Arguments)

    & $Command @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw 'Шаг пилота завершился с ошибкой. Смотрите код выше.'
    }
}

function Invoke-TgCloud {
    Invoke-PilotStep 'npx.cmd' (@('--yes', '--package=@tgcloud/cli@0.2.0', 'tgcloud', '--no-pager') + $args)
}

$agentBefore = $env:XKEEN_PILOT_AGENT_TOKEN
$operatorBefore = $env:XKEEN_PILOT_OPERATOR_BOT_TOKEN
$serverlessBefore = $env:TGCLOUD_TOKEN
Push-Location -LiteralPath $PSScriptRoot
try {
    $env:XKEEN_PILOT_AGENT_TOKEN = Read-Host -MaskInput 'Bot API token тестового агента'
    if (-not $AgentOnly) {
        if ($Resume) {
            Invoke-PilotStep 'node' @('agent.js', '--check')
        } else {
            $env:XKEEN_PILOT_OPERATOR_BOT_TOKEN = Read-Host -MaskInput 'Bot API token тестового операторского бота'
        }
        $env:TGCLOUD_TOKEN = Read-Host -MaskInput 'Serverless access token того же операторского бота'

        if (-not $Resume) {
            Invoke-PilotStep 'node' @('agent.js', '--prepare')
        }
        Invoke-PilotStep 'node' @('configure.js')
        $config = Get-Content -Raw -LiteralPath './pilot.config.json' | ConvertFrom-Json
        if ($env:TGCLOUD_TOKEN -cnotmatch '^(app[1-9]\d*):\S+$' -or
            $config.appUrl -cne "https://$($Matches[1]).tgcloud.ai/") {
            throw 'Этот Serverless access token не совпадает с сохранённой привязкой пилота.'
        }
        $now = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
        $context = '{initData:{user:{id:' + $config.operatorUserId + '},auth_date:' + $now + '}}'
        $agentForRun = $env:XKEEN_PILOT_AGENT_TOKEN
        $env:XKEEN_PILOT_AGENT_TOKEN = $null
        $env:XKEEN_PILOT_OPERATOR_BOT_TOKEN = $null
        Invoke-TgCloud run endpoints/getRouter '{checkBinding:true}' --ctx $context
        Invoke-TgCloud push
        Invoke-TgCloud migrate --safe
        Invoke-TgCloud webhook sync
        $env:TGCLOUD_TOKEN = $null
        $env:XKEEN_PILOT_AGENT_TOKEN = $agentForRun
    }

    Invoke-PilotStep 'node' @('agent.js')
} finally {
    $env:XKEEN_PILOT_AGENT_TOKEN = $agentBefore
    $env:XKEEN_PILOT_OPERATOR_BOT_TOKEN = $operatorBefore
    $env:TGCLOUD_TOKEN = $serverlessBefore
    Pop-Location
}
