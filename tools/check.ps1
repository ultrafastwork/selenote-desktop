# Runs every windowless check side by side, in about a minute. Pass part names to run only those: .\tools\check.ps1 vet,app
param([string[]]$Only)
$root = Split-Path $PSScriptRoot
$parts = [ordered]@{
  vet   = 'gofmt -l (git ls-files -co --exclude-standard "*.go"); go vet ./...'
  app1  = 'go test -run "^Test[A-L]" .'
  app2  = 'go test -skip "^Test[A-L]" .'
  inner = 'go test ./internal/...'
  dark  = 'nsgo test -target web -run "TestLookDark$" .'
  light = 'nsgo test -target web -run "TestLookLight$" .'
  darknotes  = 'nsgo test -target web -run TestLookDarkNotes .'
  lightnotes = 'nsgo test -target web -run TestLookLightNotes .'
  darkmenus  = 'nsgo test -target web -run TestLookDarkMenus .'
  lightmenus = 'nsgo test -target web -run TestLookLightMenus .'
  darksidebar  = 'nsgo test -target web -run TestLookDarkSidebar .'
  lightsidebar = 'nsgo test -target web -run TestLookLightSidebar .'
  darkshare  = 'nsgo test -target web -run TestLookDarkShare .'
  lightshare = 'nsgo test -target web -run TestLookLightShare .'
  darkid  = 'nsgo test -target web -run TestLookDarkIndonesian .'
  lightid = 'nsgo test -target web -run TestLookLightIndonesian .'
  darkextras  = 'nsgo test -target web -run TestLookDarkExtras .'
  lightextras = 'nsgo test -target web -run TestLookLightExtras .'
}
$jobs = foreach ($name in $parts.Keys) {
  if ($Only -and $name -notin $Only) { continue }
  $script = "Set-Location '$root'; & { $($parts[$name]) } 2>&1 | Out-String; `"exit `$LASTEXITCODE`""
  Start-ThreadJob -Name $name -ThrottleLimit 12 -ScriptBlock ([scriptblock]::Create($script))
}
$bad = @()
foreach ($job in $jobs) {
  "== $($job.Name)"
  $said = (Receive-Job $job -Wait) -join "`n" -split "`n"
  $said | Select-Object -Last 60
  if ($said[-1] -ne "exit 0" -or $said -match '^\S+\.go$') { $bad += $job.Name } # gofmt only names files
}
if ($bad) { "FAILED: $($bad -join ', ')"; exit 1 }
"ALL $(@($jobs).Count) PASSED"