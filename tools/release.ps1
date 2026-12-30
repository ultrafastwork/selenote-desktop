# Builds the Windows app, signs its update and publishes it as a GitHub release, which installed copies update from.
# Raise the version in nsgo.yaml, write news\<version>.md and commit first.
#   .\tools\release.ps1 -NoPublish          build and check only
#   .\tools\release.ps1                     build, check and publish
# The secret key is read from ~\.selenote-release\selenote.secret, or the path in SELENOTE_RELEASE_KEY. It is never printed.
param([switch]$NoPublish)
$ErrorActionPreference = 'Stop'
$repo = 'ultrafastwork/selenote-desktop'
Push-Location (Split-Path $PSScriptRoot)
try {
  $version = (Select-String nsgo.yaml -Pattern '^version: (\S+)').Matches[0].Groups[1].Value
  $tag = "v$version"
  $Notes = "news\$version.md"
  if (-not (Test-Path $Notes)) { throw "Write what is new in $Notes first." }
  $key = $env:SELENOTE_RELEASE_KEY ? $env:SELENOTE_RELEASE_KEY : "$HOME\.selenote-release\selenote.secret"
  if (-not (Test-Path $key)) { throw "The release key is not at $key. See .agents/docs/releases.md." }
  if (-not $NoPublish) {
    if (git status --porcelain) { throw 'Commit everything first: a release is built from what is committed.' }
    git fetch --quiet origin main
    if ($LASTEXITCODE) { throw 'Could not reach GitHub.' }
    if ((git rev-parse HEAD) -ne (git rev-parse origin/main)) { throw 'Push main first.' }
    $released = gh release list --repo $repo --limit 1000 --json tagName --jq '.[].tagName'
    if ($LASTEXITCODE) { throw 'Could not list the releases.' }
    if ($released -contains $tag) { throw "$tag is released already: raise the version in nsgo.yaml." }
  }

  $out = "dist\$version"
  if (Test-Path $out) { Remove-Item $out -Recurse -Force -Confirm:$false }
  $build = @('build', '-target', 'windows_x64', '-channel', 'direct', '-output', $out)
  $build += '-release-notes', (Resolve-Path $Notes).Path
  $env:NSGO_UPDATES_KEY = [IO.File]::ReadAllText($key).Trim()
  try { nsgo @build } finally { Remove-Item Env:NSGO_UPDATES_KEY }
  if ($LASTEXITCODE) { throw 'The build failed.' }

  # The same check the installed app makes, with the public key in nsgo.yaml.
  nsgo publish preflight updates -target windows_x64 -channel direct -installers -output $out
  if ($LASTEXITCODE) { throw 'The signed update does not pass its check.' }
  $files = Get-ChildItem "$out\releases" -File | Where-Object Name -ne .version
  foreach ($need in 'nsgo-update.yaml', "selenote-$version-windows-x64-setup.exe") { if ($files.Name -notcontains $need) { throw "$need is missing from the release." } }
  $files | ForEach-Object { "$($_.Name)  $([math]::Round($_.Length / 1MB, 1)) MB" }
  if ($NoPublish) { "Not published. The files are in $out\releases."; return }

  gh release create $tag @($files.FullName) --repo $repo --title "Selenote $version" --target (git rev-parse HEAD) --notes-file $Notes
  if ($LASTEXITCODE) { throw 'The release was not published.' }
  $there = gh release view $tag --repo $repo --json assets --jq '.assets[].name'
  $files.Name | Where-Object { $_ -notin $there } | ForEach-Object { throw "$_ did not reach the release." }
}
finally { Pop-Location }
