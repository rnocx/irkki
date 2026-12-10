$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$managerType = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager, Windows.Media.Control, ContentType=WindowsRuntime]
$propertiesType = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties, Windows.Media.Control, ContentType=WindowsRuntime]
$convert = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.IsGenericMethodDefinition -and
    $_.GetParameters().Count -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
} | Select-Object -First 1
function Complete($operation, [Type]$resultType) {
    $task = $convert.MakeGenericMethod($resultType).Invoke($null, @($operation))
    if (-not $task.Wait(4000)) { throw 'Media query timed out' }
    return $task.Result
}
$manager = Complete ($managerType::RequestAsync()) $managerType
$current = $manager.GetCurrentSession()
$sessions = @()
if ($null -ne $current) { $sessions += $current }
foreach ($session in $manager.GetSessions()) {
    if ($null -eq $current -or $session.SourceAppUserModelId -ne $current.SourceAppUserModelId) {
        $sessions += $session
    }
}
$paused = $null
foreach ($session in $sessions) {
    try {
        $status = $session.GetPlaybackInfo().PlaybackStatus.ToString()
        if ($status -ne 'Playing' -and $status -ne 'Paused') { continue }
        $properties = Complete ($session.TryGetMediaPropertiesAsync()) $propertiesType
        if ([string]::IsNullOrWhiteSpace($properties.Title)) { continue }
        $track = @{title=$properties.Title; artist=$properties.Artist; album=$properties.AlbumTitle;
            player=$session.SourceAppUserModelId; playing=($status -eq 'Playing')}
        if ($track.playing) { $track | ConvertTo-Json -Compress; exit 0 }
        if ($null -eq $paused) { $paused = $track }
    } catch { continue }
}
if ($null -ne $paused) { $paused | ConvertTo-Json -Compress } else { 'null' }
