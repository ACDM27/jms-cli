$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
$env:CGO_ENABLED='0'
go mod verify
if ($LASTEXITCODE) {throw 'module verification'}
go vet ./...
if ($LASTEXITCODE) {throw 'vet'}
go test -count=1 ./...
if ($LASTEXITCODE) {throw 'test'}
foreach ($platform in 'windows-amd64','linux-amd64','linux-arm64','darwin-amd64','darwin-arm64'){
 $env:GOOS,$env:GOARCH=$platform.Split('-')
 $name=if($env:GOOS -eq 'windows'){'jms.exe'}else{"jms-$platform"}
 go build -mod=readonly -trimpath -buildvcs=false -ldflags '-s -w' -o $name .
 if ($LASTEXITCODE) {throw "build $platform"}
 Write-Output "built $name"
}
