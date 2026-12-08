param([switch]$Integration)
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $unformatted = @(gofmt -l cmd internal api migrations web)
    if ($LASTEXITCODE -ne 0 -or $unformatted.Count -gt 0) { throw "Запустите gofmt: $unformatted" }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'go vet завершился с ошибкой' }
    go test -count=1 ./...
    if ($LASTEXITCODE -ne 0) { throw 'go test завершился с ошибкой' }
    go build ./...
    if ($LASTEXITCODE -ne 0) { throw 'go build завершился с ошибкой' }
    if ($Integration) {
        docker compose -f compose.test.yaml up --build --abort-on-container-exit --exit-code-from check
        if ($LASTEXITCODE -ne 0) { throw 'Интеграционные проверки завершились с ошибкой' }
    }
} finally { Pop-Location }
