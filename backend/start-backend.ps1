$ErrorActionPreference = 'Stop'

$backendDirectory = $PSScriptRoot
$rootDirectory = Split-Path -Parent $backendDirectory
$environmentFile = Join-Path $rootDirectory '.env'
$goModuleFile = Join-Path $backendDirectory 'go.mod'
$goSumFile = Join-Path $backendDirectory 'go.sum'

$goCommand = Get-Command go.exe -ErrorAction SilentlyContinue
if (-not $goCommand) {
    throw 'Go is not installed or is not available on PATH. Install Go 1.25 or newer, then reopen PowerShell.'
}

Write-Host "Go: $(& $goCommand.Source version)"
if ($LASTEXITCODE -ne 0) {
    throw 'Unable to read the Go version.'
}

if (-not (Test-Path -LiteralPath $goModuleFile -PathType Leaf) -or
    -not (Test-Path -LiteralPath $goSumFile -PathType Leaf)) {
    throw 'backend/go.mod or backend/go.sum is missing.'
}
if (-not (Test-Path -LiteralPath $environmentFile -PathType Leaf)) {
    throw 'The root .env file is missing. Create it from .env.example and configure the local runtime settings.'
}

$backendEnvironmentKeys = @(
    'DATABASE_URL',
    'SERVER_PORT',
    'GIN_MODE',
    'AUTH_USERNAME',
    'AUTH_PASSWORD',
    'AUTH_SECRET',
    'AUTH_COOKIE_SECURE',
    'DATABASE_CONNECT_TIMEOUT',
    'REQUEST_TIMEOUT',
    'LOCATION_RATE_LIMIT_MAX',
    'LOCATION_RATE_LIMIT_WINDOW',
    'POSTGRES_APP_PASSWORD',
    'POSTGRES_ADMIN_USER',
    'POSTGRES_DB'
)
$environmentValues = @{}
$seenKeys = @{}
foreach ($line in [System.IO.File]::ReadAllLines($environmentFile)) {
    if ($line -notmatch '^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$') {
        continue
    }

    $key = $Matches[1]
    if ($backendEnvironmentKeys -notcontains $key) {
        continue
    }
    if ($seenKeys.ContainsKey($key)) {
        throw "The root .env contains more than one $key setting. Resolve the duplicate without changing unrelated settings."
    }
    $seenKeys[$key] = $true

    $value = $Matches[2]
    if ($value.Length -ge 2 -and $value.StartsWith('"') -and $value.EndsWith('"')) {
        try {
            $value = ConvertFrom-Json -InputObject $value -ErrorAction Stop
        }
        catch {
            throw "The root .env contains an invalid quoted value for $key."
        }
    }
    elseif ($value.Length -ge 2 -and $value.StartsWith("'") -and $value.EndsWith("'")) {
        $value = $value.Substring(1, $value.Length - 2).Replace("\'", "'")
    }
    else {
        $value = ($value -replace '\s+#.*$', '').TrimEnd()
    }

    $environmentValues[$key] = [string]$value
}

foreach ($requiredKey in @('DATABASE_URL', 'AUTH_USERNAME', 'AUTH_PASSWORD', 'AUTH_SECRET')) {
    if (-not $environmentValues.ContainsKey($requiredKey) -or
        [string]::IsNullOrWhiteSpace($environmentValues[$requiredKey])) {
        throw "The root .env is missing the required $requiredKey setting."
    }
}

if ($environmentValues['DATABASE_URL'] -match '\$\{POSTGRES_APP_PASSWORD\}') {
    if (-not $environmentValues.ContainsKey('POSTGRES_APP_PASSWORD') -or
        [string]::IsNullOrWhiteSpace($environmentValues['POSTGRES_APP_PASSWORD'])) {
        throw 'DATABASE_URL references POSTGRES_APP_PASSWORD, but the root .env does not define it.'
    }

    $encodedPassword = [System.Uri]::EscapeDataString($environmentValues['POSTGRES_APP_PASSWORD'])
    $environmentValues['DATABASE_URL'] = $environmentValues['DATABASE_URL'].Replace(
        '${POSTGRES_APP_PASSWORD}',
        $encodedPassword
    )
}

foreach ($key in $environmentValues.Keys) {
    if ($key -ne 'POSTGRES_APP_PASSWORD' -and
        $key -ne 'POSTGRES_ADMIN_USER' -and
        $key -ne 'POSTGRES_DB') {
        [Environment]::SetEnvironmentVariable($key, $environmentValues[$key], 'Process')
    }
}

$postgresAdminUser = if ([string]::IsNullOrWhiteSpace($environmentValues['POSTGRES_ADMIN_USER'])) { 'mapup' } else { $environmentValues['POSTGRES_ADMIN_USER'] }
$postgresDatabase = if ([string]::IsNullOrWhiteSpace($environmentValues['POSTGRES_DB'])) { 'geofencing' } else { $environmentValues['POSTGRES_DB'] }

$env:SERVER_HOST = '127.0.0.1'
$port = if ([string]::IsNullOrWhiteSpace($env:SERVER_PORT)) { '8080' } else { $env:SERVER_PORT }
if ($port -notmatch '^\d{1,5}$' -or [int]$port -lt 1 -or [int]$port -gt 65535) {
    throw 'SERVER_PORT must be a valid TCP port.'
}

$dockerCommand = Get-Command docker.exe -ErrorAction SilentlyContinue
if (-not $dockerCommand) {
    throw 'Docker Compose is required to start PostgreSQL. Install Docker Desktop, then reopen PowerShell.'
}

Write-Host 'Starting PostgreSQL/PostGIS and synchronizing the application password...'
Push-Location $rootDirectory
try {
    & $dockerCommand.Source compose up -d postgres app-password-sync vehicle-status-migration
    if ($LASTEXITCODE -ne 0) {
        throw 'Unable to start the Compose database services. Check that Docker Desktop is running and the root .env is configured.'
    }

    Write-Host 'Checking authentication-session schema...'
    $sessionTableExists = (& $dockerCommand.Source compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -qAt -U $postgresAdminUser -d $postgresDatabase -c "SELECT to_regclass('public.auth_sessions') IS NOT NULL").Trim()
    if ($LASTEXITCODE -ne 0) {
        throw 'Unable to check the database schema using the Compose administrator connection.'
    }

    if ($sessionTableExists -eq 'f') {
        Write-Host 'Applying missing authentication-session migration...'
        & $dockerCommand.Source compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U $postgresAdminUser -d $postgresDatabase -f /docker-entrypoint-initdb.d/004_auth_sessions.sql
        if ($LASTEXITCODE -ne 0) {
            throw 'Unable to apply backend/migrations/004_auth_sessions.sql.'
        }
    }
    elseif ($sessionTableExists -ne 't') {
        throw 'The database returned an unexpected result while checking authentication-session schema.'
    }
}
finally {
    Pop-Location
}

Push-Location $backendDirectory
try {
    Write-Host 'Resolving Go module dependencies...'
    & $goCommand.Source mod download
    if ($LASTEXITCODE -ne 0) {
        throw 'go mod download failed. Check network access and the Go module files.'
    }

    Write-Host 'Verifying Go module integrity...'
    & $goCommand.Source mod verify
    if ($LASTEXITCODE -ne 0) {
        throw 'go mod verify found a dependency integrity problem. Review the Go output before continuing.'
    }

    Write-Host 'Checking database connectivity and readiness (read-only)...'
    $probeFile = Join-Path ([System.IO.Path]::GetTempPath()) ("mapup-db-ready-" + [guid]::NewGuid().ToString('N') + '.go')
    $probeSource = @'
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "Database connection could not be configured.")
		os.Exit(1)
	}
	defer pool.Close()

	for {
		if err := pool.Ping(ctx); err == nil {
			fmt.Println("Database connectivity and readiness: PASS")
			return
		}
		if ctx.Err() != nil {
			fmt.Fprintln(os.Stderr, "Database is not reachable and ready. Check Docker Desktop, the Compose database services, and DATABASE_URL in .env.")
			os.Exit(1)
		}
		time.Sleep(time.Second)
	}
}
'@
    try {
        [System.IO.File]::WriteAllText(
            $probeFile,
            $probeSource,
            (New-Object System.Text.UTF8Encoding($false))
        )
        & $goCommand.Source run -mod=readonly $probeFile
        if ($LASTEXITCODE -ne 0) {
            throw 'Database readiness check failed after starting the Compose database services.'
        }
    }
    finally {
        if (Test-Path -LiteralPath $probeFile) {
            Remove-Item -LiteralPath $probeFile -Force
        }
    }

    Write-Host "Starting backend at http://${env:SERVER_HOST}:$port"
    Write-Host "Health: http://${env:SERVER_HOST}:$port/health"
    Write-Host "Readiness: http://${env:SERVER_HOST}:$port/ready"
    Write-Host 'Press Ctrl+C to stop the backend.'
    & $goCommand.Source run ./cmd/server
    if ($LASTEXITCODE -ne 0) {
        throw 'The backend server exited with an error.'
    }
}
finally {
    Pop-Location
}
