#Requires -Version 7.0
param(
    [Parameter(Mandatory)] [string]$NginxUI,
    [Parameter(Mandatory)] [string]$Keys
)

$ErrorActionPreference = 'Stop'
$NginxUI = (Resolve-Path -LiteralPath $NginxUI).Path
$Keys = (Resolve-Path -LiteralPath $Keys).Path
function Assert-ExitCode {
    if ($LASTEXITCODE -ne 0) { throw "Build failed with exit code $LASTEXITCODE" }
}
Push-Location $PSScriptRoot
try {
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') {
        throw 'Build on Windows with Go targeting windows/amd64.'
    }
    $manifest = Get-Content plugin.json -Raw | ConvertFrom-Json
    foreach ($shot in $manifest.screenshots) {
        if (!(Test-Path -LiteralPath $shot.path -PathType Leaf)) { throw "Missing screenshot $($shot.path)" }
    }
    $run = Join-Path $PSScriptRoot "build/$([guid]::NewGuid().ToString('N'))"
    $stage = Join-Path $run 'package'
    $verify = Join-Path $run 'verify'
    $archive = Join-Path $run "$($manifest.id)-$($manifest.version).tar.gz"
    New-Item -ItemType Directory -Path "$stage/dist/windows-amd64","$stage/webapp/dist","$stage/dist/linux-amd64",$verify -Force | Out-Null
    go test -count=1 ./...
    Assert-ExitCode
    go vet ./...
    Assert-ExitCode
    go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$stage/dist/windows-amd64/website-files.exe" .
    Assert-ExitCode
    $previousOS = $env:GOOS
    $previousCGO = $env:CGO_ENABLED
    try {
        $env:GOOS = "linux"
        $env:CGO_ENABLED = "0"
        go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$stage/dist/linux-amd64/website-files" .
        Assert-ExitCode
    } finally {
        $env:GOOS = $previousOS
        $env:CGO_ENABLED = $previousCGO
    }
    node --test tests/users.test.js
    Assert-ExitCode
    npm.cmd run build
    Assert-ExitCode
    Copy-Item dist/main.js,dist/style.css "$stage/webapp/dist"
    Copy-Item plugin.json,icon.svg,README.md,INSTALL.md,LICENSE,sites.example.json,sites.linux.example.json $stage
    & $NginxUI plugin lint $stage
    Assert-ExitCode
    & $NginxUI plugin pack --key "$Keys/signing.key" $stage "$run/packed.tar.gz"
    Assert-ExitCode
    go run ./tools/packmode plugin.json "$run/packed.tar.gz" $archive
    Assert-ExitCode

    # Inspect with an isolated database and the publisher's public key.
    $pub = (Get-Content "$Keys/primary.pub" | Where-Object { $_ -match '^RW' } | Select-Object -First 1)
    if (!$pub) { throw 'Missing primary public key' }
    Push-Location $verify
    try {
        $ini = (Join-Path $verify 'app.ini').Replace('\','/')
        @('[plugin]',"TrustedPublicKeys = $pub WebsiteFiles",'Enabled = true','AllowCommunityPlugins = true','DeveloperMode = false') |
            Set-Content -LiteralPath $ini -Encoding utf8NoBOM
        $info = & $NginxUI --config $ini plugin inspect $archive
        Assert-ExitCode
        $info
        if (!($info -match '^trust: community$')) { throw 'Signature verification failed' }
    } finally { Pop-Location }
    $hash = (Get-FileHash -LiteralPath $archive).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText("$archive.sha256", "$hash  $(Split-Path -Leaf $archive)" + [char]10, [Text.Encoding]::ASCII)
    Write-Output "Archive $archive"
    Write-Output "SHA256 $hash"
} finally { Pop-Location }
