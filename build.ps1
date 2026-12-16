$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (Test-Path .tools/go/bin/go.exe) {
    $env:PATH = "$PWD\.tools\go\bin;$env:PATH"
    $env:GOPATH = "$PWD\.tools\gopath"
    $env:GOCACHE = "$PWD\.tools\cache"
}
function Assert-BuildSuccess {
    if ($LASTEXITCODE -ne 0) { throw "Command failed ($LASTEXITCODE)" }
}
New-Item -ItemType Directory -Force bin | Out-Null
Push-Location web
try {
    if (!(Test-Path node_modules)) { npm.cmd ci; Assert-BuildSuccess }
    npm.cmd run build; Assert-BuildSuccess
} finally { Pop-Location }
$env:CGO_ENABLED = "0"
$env:GOARCH = "amd64"
$env:GOOS = "windows"
go build -trimpath -ldflags "-H windowsgui -s -w" -o bin/limit-agent.exe ./agent
Assert-BuildSuccess
go test ./...
Assert-BuildSuccess
go vet ./...
Assert-BuildSuccess
go build -trimpath -ldflags "-s -w" -o bin/limit.exe .
Assert-BuildSuccess
$env:LIMIT_INTEGRATION = "1"
try {
    go test -count=1 -run TestBuiltServer ./agent
    Assert-BuildSuccess
} finally { Remove-Item Env:LIMIT_INTEGRATION }
$env:GOOS = "linux"
go build -trimpath -ldflags "-s -w" -o bin/limit .
Assert-BuildSuccess
$env:GOOS = "windows"
tar.exe -czf bin/romul.tar.gz 00-UPDATE-RU.md 00-DEPLOY-RU.md Dockerfile .dockerignore compose.yaml .env.example Caddyfile.example README.md bin/limit
Assert-BuildSuccess
